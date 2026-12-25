package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// steady is a shop day that goes on while something else breaks parts of the stack: the same number of buyers in each
// second, however long the answers take. They try again as people do, with the same request. Each payment that was
// confirmed is noted, and must be one order in the end.
type steady struct {
	entrance string
	all      *crowd

	mu     sync.Mutex
	now    map[string]*tally
	paid   map[string][]payment // by workspace
	gaveUp int
}

// payment is one that was confirmed to the buyer.
type payment struct {
	key string
	at  time.Time
}

// tally is a second of one kind of request.
type tally struct {
	OK     int     `json:"ok"`
	Failed int     `json:"failed"`
	Slow   float64 `json:"slowMs"` // the slowest
	Why    string  `json:"why,omitempty"`
}

const (
	visitsPerOrder = 10
	// answerIn is how long somebody waits before they press the button again.
	answerIn  = 10 * time.Second
	tryAgain  = 2 * time.Second
	patience  = 4 * time.Minute
	wholeWait = 3 * time.Minute
	// readsPage is the longest that somebody looks at the page of the payment.
	readsPage = 20 * time.Second
)

func (s *steady) note(kind string, started time.Time, status int, err error, body []byte) bool {
	ok := err == nil && status == http.StatusOK
	s.mu.Lock()
	defer s.mu.Unlock()
	one := s.now[kind]
	if one == nil {
		one = &tally{}
		s.now[kind] = one
	}
	one.Slow = max(one.Slow, float64(time.Since(started).Milliseconds()))
	if ok {
		one.OK++
		return true
	}
	one.Failed++
	if err != nil {
		one.Why = err.Error()
	} else {
		one.Why = fmt.Sprintf("%d %s", status, short(body))
	}
	return false
}

func (s *steady) once(
	ctx context.Context, kind string, ask func(context.Context) (int, []byte, error),
) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(ctx, answerIn)
	defer cancel()
	started := time.Now()
	status, body, err := ask(ctx)
	if status == http.StatusSeeOther {
		status = http.StatusOK
	}
	return body, s.note(kind, started, status, err, body)
}

// until asks again and again.
func (s *steady) until(
	ctx context.Context, kind string, ask func(context.Context) (int, []byte, error),
) ([]byte, bool) {
	for ends := time.Now().Add(patience); time.Now().Before(ends) && ctx.Err() == nil; time.Sleep(tryAgain) {
		if body, ok := s.once(ctx, kind, ask); ok {
			return body, true
		}
	}
	return nil, false
}

func (s *steady) buyer(ctx context.Context, workspace string, at guest) {
	as := &shop{host: at.host}
	order := checkoutOf(at)
	var made struct {
		Data struct{ Key, PaymentURL string }
	}
	body, ok := s.until(ctx, "order", func(ctx context.Context) (int, []byte, error) {
		return send(ctx, "POST", s.entrance+"/public/checkouts", as, order)
	})
	if ok {
		ok = json.Unmarshal(body, &made) == nil && made.Data.Key != ""
	}
	if ok {
		time.Sleep(rand.N(readsPage)) //nolint:gosec // No secret.
		_, ok = s.until(ctx, "pay", func(ctx context.Context) (int, []byte, error) {
			return send(ctx, "POST", s.entrance+made.Data.PaymentURL, as, url.Values{"decision": {"pay"}})
		})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !ok {
		s.gaveUp++
		return
	}
	s.paid[workspace] = append(s.paid[workspace], payment{made.Data.Key, time.Now()})
}

// run prints a line for each second until until ends, and one with the outcome.
func (s *steady) run(until context.Context, watch *watch, buyersPerSecond int) error {
	s.now, s.paid = map[string]*tally{}, map[string][]payment{}
	// What is under way when the asking ends goes on.
	ctx := context.WithoutCancel(until)
	lines := json.NewEncoder(os.Stdout)
	byHost := map[string]*shop{}
	for _, one := range s.all.workspaces {
		byHost[one.Address+".localhost"] = one
	}
	next := s.all.visitor()
	var buyers, others sync.WaitGroup
	tick := time.NewTicker(time.Second / time.Duration(buyersPerSecond))
	defer tick.Stop()
	second := time.NewTicker(time.Second)
	defer second.Stop()
	for until.Err() == nil {
		select {
		case <-until.Done():
		case <-second.C:
			s.mu.Lock()
			err := lines.Encode(map[string]any{"at": time.Now().Unix(), "asked": s.now})
			s.now = map[string]*tally{}
			s.mu.Unlock()
			if err != nil {
				return err
			}
		case <-tick.C:
			// All shops have the same number of orders, so that no workspace is left out.
			at := s.all.shops[rand.IntN(len(s.all.shops))] //nolint:gosec // No secret.
			team := byHost[at.host]
			buyers.Go(func() { s.buyer(ctx, team.Tenant, at) })
			for range visitsPerOrder {
				to := next()
				others.Go(func() {
					s.once(ctx, "visit", func(ctx context.Context) (int, []byte, error) { return visit(ctx, s.entrance, to) })
				})
			}
			others.Go(func() {
				as := *team
				as.host = at.host
				s.once(ctx, "list", func(ctx context.Context) (int, []byte, error) {
					return send(ctx, "GET", s.entrance+"/api/pod.orders?limit=20", &as, nil)
				})
			})
		}
	}
	buyers.Wait()
	others.Wait()
	return s.outcome(ctx, watch, lines)
}

type outcome struct {
	Paid   int `json:"paid"`
	GaveUp int `json:"gaveUp"`
	// Lost has no order, and Twice has several. Stuck waits for a person.
	Lost  []string `json:"lost"`
	Twice []string `json:"twice"`
	// Orders has when each was paid, and how many seconds later the order was there.
	Orders [][2]float64 `json:"orders"`
	// NoHistory is how many orders miss their first entry.
	NoHistory int `json:"noHistory"`
}

// outcome looks for the orders until all are there, or for some minutes.
func (s *steady) outcome(ctx context.Context, watch *watch, lines *json.Encoder) error {
	for started := time.Now(); ; time.Sleep(time.Second) {
		out := outcome{GaveUp: s.gaveUp, Lost: []string{}, Twice: []string{}, Orders: [][2]float64{}}
		for _, one := range s.all.workspaces {
			if err := out.add(ctx, watch, one, s.paid[one.Tenant]); err != nil {
				return err
			}
		}
		if len(out.Lost)+out.NoHistory > 0 && time.Since(started) < wholeWait {
			continue
		}
		if err := lines.Encode(map[string]any{"outcome": out}); err != nil {
			return err
		}
		if len(out.Lost)+len(out.Twice)+out.GaveUp+out.NoHistory > 0 {
			return errors.New("an order or its history was lost, one is there twice, or a buyer gave up")
		}
		return nil
	}
}

func (o *outcome) add(ctx context.Context, watch *watch, of *shop, paid []payment) error {
	if len(paid) == 0 {
		return nil
	}
	o.Paid += len(paid)
	keys := make([]string, len(paid))
	for i, one := range paid {
		keys[i] = one.key
	}
	conn, err := watch.open(ctx, of)
	if err != nil {
		return err
	}
	defer conn.Close(ctx) //nolint:errcheck // Only read from it.
	rows, err := conn.Query(ctx, `SELECT count(o.id), min(o.created_at), count(o.id) FILTER (WHERE NOT EXISTS (
			SELECT FROM meta_audit_trail_entries e WHERE e.record_id = o.id AND e.entity = 'pod.orders'))
		FROM unnest($1::text[]) WITH ORDINALITY AS asked (key, place)
		LEFT JOIN pod.pod_orders o ON o."shareKey" = asked.key GROUP BY place ORDER BY place`, keys)
	if err != nil {
		return err
	}
	var (
		n, orders, silent int
		made              *time.Time
	)
	_, err = pgx.ForEachRow(rows, []any{&orders, &made, &silent}, func() error {
		one := paid[n]
		n++
		o.NoHistory += silent
		switch orders {
		case 0:
			o.Lost = append(o.Lost, one.key)
			return nil
		case 1:
		default:
			o.Twice = append(o.Twice, one.key)
		}
		o.Orders = append(o.Orders, [2]float64{float64(one.at.Unix()), max(0, made.Sub(one.at).Seconds())})
		return nil
	})
	return err
}

func checkoutOf(at guest) map[string]any {
	return map[string]any{
		"shop": at.address, "requestId": uuid.NewString(), "total": "27.00", "customerName": "Alex Doe",
		"email": "buyer@example.com", "addressLine1": "1 Main St", "city": "Austin", "region": "TX", "postalCode": "78701",
		"country": "US", "lines": []map[string]any{{"variantId": at.variant, "quantity": 1}},
	}
}
