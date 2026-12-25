package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// warmUp opens the connections before the measuring starts.
const warmUp = time.Second

type loadCase struct {
	name string
	// to is who gets the requests, or podzone.
	to func(*stack) []string
	// ask makes the requests of one caller. turn is another one for each request, and for callers next to each other.
	ask func(all *crowd) request
	// sudden callers come all at once, when the measuring starts. Only a few are there before.
	sudden bool
	// opened is for a day on which each shop had a visit before, as after a start all are new.
	opened bool
}

type request func(ctx context.Context, to string, turn int) (status int, body []byte, err error)

// quiet is one in how many callers comes before the sudden ones.
const quiet = 8

// team asks as somebody who is signed in, for one workspace after the other.
func team(ask func(ctx context.Context, pod string, as *shop) (int, []byte, error)) func(*crowd) request {
	return func(all *crowd) request {
		return func(ctx context.Context, pod string, turn int) (int, []byte, error) {
			return ask(ctx, pod, all.workspaces[turn%len(all.workspaces)])
		}
	}
}

func toEntrance(on *stack) []string { return on.entrances }

var cases = []loadCase{
	{name: "read", ask: team(func(ctx context.Context, pod string, as *shop) (int, []byte, error) {
		return send(ctx, "GET", pod+"/api/pod.orders/"+as.Order, as, nil)
	})},
	{name: "list", ask: team(func(ctx context.Context, pod string, as *shop) (int, []byte, error) {
		return send(ctx, "GET", pod+"/api/pod.orders?limit=20", as, nil)
	})},
	// The same in the workspace with the most orders.
	{name: "large", ask: func(all *crowd) request {
		return func(ctx context.Context, pod string, _ int) (int, []byte, error) {
			return send(ctx, "GET", pod+"/api/pod.orders?limit=20", all.workspaces[0], nil)
		}
	}},
	{name: "place", ask: team(func(ctx context.Context, pod string, as *shop) (int, []byte, error) {
		return send(ctx, "POST", pod+"/api/pod.orders/actions/place", as, newOrder(as))
	})},
	// What the storefront asks when it has no page.
	{name: "page", ask: team(func(ctx context.Context, pod string, as *shop) (int, []byte, error) {
		return send(ctx, "GET", pod+"/public/shops/"+as.Address, &shop{Tenant: as.Tenant}, nil)
	})},
	{name: "buyer", to: func(on *stack) []string { return on.storefronts }, ask: team(
		func(ctx context.Context, pod string, as *shop) (int, []byte, error) {
			return send(ctx, "GET", pod+"/public/shops/"+as.Address, &shop{host: as.Address + ".localhost"}, nil)
		},
	)},
	// What the editor asks to choose a blank product.
	{name: "blanks", to: func(on *stack) []string { return on.catalogs }, ask: team(
		func(ctx context.Context, pod string, _ *shop) (int, []byte, error) {
			return send(ctx, "GET", pod+"/public/product-templates", nil, nil)
		},
	)},
	// The cases below come through the entrance, to all shops.
	{name: "visits", to: toEntrance, opened: true, ask: func(all *crowd) request {
		next := all.visitor()
		return func(ctx context.Context, entrance string, _ int) (int, []byte, error) {
			return visit(ctx, entrance, next())
		}
	}},
	{name: "day", to: toEntrance, opened: true, ask: func(all *crowd) request {
		next := all.visitor()
		return func(ctx context.Context, entrance string, turn int) (int, []byte, error) {
			return day(ctx, entrance, next(), all.workspaces[turn%len(all.workspaces)])
		}
	}},
	{name: "peak", to: toEntrance, sudden: true, ask: func(all *crowd) request {
		return func(ctx context.Context, entrance string, _ int) (int, []byte, error) {
			return peak(ctx, entrance, all.star)
		}
	}},
	// One is an order with its payment. The worker places the orders later.
	{name: "checkout", to: func(on *stack) []string { return on.checkouts }, ask: func(all *crowd) request {
		return func(ctx context.Context, checkout string, turn int) (int, []byte, error) {
			return buy(ctx, checkout, all.shops[turn%len(all.shops)])
		}
	}},
}

type result struct {
	Case          string
	PerSecond     float64
	P50, P95, P99 float64 // milliseconds
	Failed        int
	Failure       string
	// Statements is SQL through PgBouncer for each request, also what it causes a moment later.
	Statements float64
	// Wait is how long a request waited in podzone for a connection, in milliseconds.
	Wait float64
	// Connections is the most that databases of workspaces had.
	Connections int
}

func measure(
	ctx context.Context, c loadCase, on *stack, watch *watch, all *crowd, s settings,
) (result, error) {
	pods := on.pods
	if c.to != nil {
		pods = c.to(on)
	}
	if c.opened {
		if err := all.open(ctx, pods); err != nil {
			return result{}, err
		}
	}
	begin := time.Now().Add(warmUp)
	end := begin.Add(time.Duration(s.Seconds) * time.Second)
	var (
		group sync.WaitGroup
		mu    sync.Mutex
		times []time.Duration
		got   = result{Case: c.name}
	)
	for caller := range s.Callers {
		group.Go(func() {
			var mine []time.Duration
			failed, failure := 0, ""
			ask := c.ask(all)
			if c.sudden && caller%quiet != 0 {
				time.Sleep(time.Until(begin))
			}
			for turn := caller; ctx.Err() == nil; turn++ {
				started := time.Now()
				if !started.Before(end) {
					break
				}
				status, body, err := ask(ctx, pods[turn%len(pods)], turn)
				switch {
				case err != nil:
					failed, failure = failed+1, err.Error()
				case status >= http.StatusMultipleChoices:
					failed, failure = failed+1, fmt.Sprintf("%d %s", status, short(body))
				case !started.Before(begin):
					mine = append(mine, time.Since(started))
				}
			}
			mu.Lock()
			defer mu.Unlock()
			times = append(times, mine...)
			got.Failed += failed
			if failure != "" {
				got.Failure = failure
			}
		})
	}
	time.Sleep(time.Until(begin))
	before, err := watch.look(ctx)
	if err != nil {
		return got, err
	}
	for time.Until(end) > 0 && ctx.Err() == nil {
		// Postgres may be the one that gives up under the load, and then the failed requests say so.
		if count, err := watch.connections(ctx); err == nil {
			got.Connections = max(got.Connections, count)
		}
		time.Sleep(min(500*time.Millisecond, time.Until(end)))
	}
	group.Wait()
	after, err := watch.look(ctx)
	if err != nil {
		return got, err
	}

	slices.Sort(times)
	got.PerSecond = float64(len(times)) / float64(s.Seconds)
	got.P50, got.P95, got.P99 = percentile(times, 50), percentile(times, 95), percentile(times, 99)
	if len(times) > 0 {
		got.Statements = (after.statements - before.statements) / float64(len(times))
		got.Wait = (after.waited - before.waited) * 1000 / float64(len(times))
	}
	return got, ctx.Err()
}

// percentile of sorted times, in milliseconds.
func percentile(times []time.Duration, percent int) float64 {
	if len(times) == 0 {
		return 0
	}
	return float64(times[(len(times)-1)*percent/100].Microseconds()) / 1000
}

// watch reads what the databases and podzone say about themselves.
type watch struct {
	// queue is the database of podzone itself.
	postgres, bouncer, queue *pgx.Conn
	pods                     []string
}

type sight struct {
	statements float64
	waited     float64 // seconds
}

func newWatch(ctx context.Context, postgres, bouncer string, pods []string) (*watch, error) {
	w := &watch{pods: pods}
	config, err := pgx.ParseConfig(bouncer)
	if err != nil {
		return nil, err
	}
	// The console of PgBouncer knows nothing else.
	config.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	if w.bouncer, err = pgx.ConnectConfig(ctx, config); err != nil {
		return nil, err
	}
	if w.postgres, err = pgx.Connect(ctx, postgres); err != nil {
		return nil, err
	}
	config = w.postgres.Config()
	config.Database = "podzone"
	w.queue, err = pgx.ConnectConfig(ctx, config)
	return w, err
}

func (w *watch) close() {
	_ = w.postgres.Close(context.Background())
	_ = w.bouncer.Close(context.Background())
	_ = w.queue.Close(context.Background())
}

func (w *watch) connections(ctx context.Context) (count int, err error) {
	err = w.postgres.QueryRow(ctx,
		`SELECT count(*) FROM pg_stat_activity WHERE datname ~ '^tenant_[0-9a-f]{32}$'`).Scan(&count)
	return count, err
}

func (w *watch) look(ctx context.Context) (sight, error) {
	var (
		s   sight
		err error
	)
	if s.statements, err = w.statements(ctx); err != nil {
		return s, err
	}
	for _, pod := range w.pods {
		status, body, err := send(ctx, "GET", pod+"/metrics", nil, nil)
		if err != nil {
			return s, err
		}
		if status != http.StatusOK {
			return s, fmt.Errorf("GET /metrics: %d", status)
		}
		s.waited += metric(string(body), `metap_db_acquire_wait_seconds_total{pool="tenant"}`)
	}
	return s, nil
}

// statements counts all SQL that went through PgBouncer.
func (w *watch) statements(ctx context.Context) (float64, error) {
	rows, err := w.bouncer.Query(ctx, "SHOW STATS_TOTALS")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	total := 0.0
	for rows.Next() {
		for i, field := range rows.FieldDescriptions() {
			if field.Name != "query_count" {
				continue
			}
			count, err := strconv.ParseFloat(string(rows.RawValues()[i]), 64)
			if err != nil {
				return 0, err
			}
			total += count
		}
	}
	return total, rows.Err()
}

// after says what goes on when nobody asks any more.
func (w *watch) after(ctx context.Context, shops []*shop) error {
	late, left, err := w.history(ctx, shops)
	if err != nil {
		return err
	}
	if left > 0 {
		fmt.Printf("\nThe history still misses %d changes %.0f s after the last request.\n", left, late.Seconds())
	} else {
		fmt.Printf("\nThe history was complete %.0f s after the last request.\n", late.Seconds())
	}
	// podzone looks more often for some seconds after a change.
	time.Sleep(6 * time.Second)
	idle, err := w.idle(ctx, 20*time.Second)
	if err == nil {
		fmt.Printf("While nobody asks: %.1f SQL statements a second for %d workspaces.\n", idle, len(shops))
	}
	return err
}

// idle counts the statements in a second in which nobody asks.
func (w *watch) idle(ctx context.Context, over time.Duration) (float64, error) {
	before, err := w.statements(ctx)
	if err != nil {
		return 0, err
	}
	time.Sleep(over)
	after, err := w.statements(ctx)
	return (after - before) / over.Seconds(), err
}

// history is how long after the last request the history of all records was complete. Each change waits in an
// outbox until podzone takes it into the history. It gives up after a minute.
func (w *watch) history(ctx context.Context, shops []*shop) (took time.Duration, left int, err error) {
	started := time.Now()
	for {
		left = 0
		for _, shop := range shops {
			count, err := w.waiting(ctx, shop)
			if err != nil {
				return 0, 0, err
			}
			left += count
		}
		if left == 0 || time.Since(started) > time.Minute {
			return time.Since(started), left, ctx.Err()
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// sales is what became of the checkouts of some workspaces.
type sales struct{ paid, placed, stuck, orders int }

func (w *watch) sales(ctx context.Context, shops []*shop) (all sales, err error) {
	for _, shop := range shops {
		var one sales
		if err := w.ask(ctx, shop, `SELECT count(*) FILTER (WHERE status = 'paid'),
			count(*) FILTER (WHERE status = 'placed'), count(*) FILTER (WHERE status = 'stuck'),
			(SELECT count(*) FROM pod.pod_orders WHERE "paidWith" = 'mock' AND NOT deleted)
			FROM pod.pod_checkouts`, &one.paid, &one.placed, &one.stuck, &one.orders); err != nil {
			return all, err
		}
		all.paid, all.placed = all.paid+one.paid, all.placed+one.placed
		all.stuck, all.orders = all.stuck+one.stuck, all.orders+one.orders
	}
	return all, nil
}

// orders waits until all paid checkouts are orders, and says how long it took and whether one is missing or twice
// since before.
func (w *watch) orders(ctx context.Context, shops []*shop, before sales) error {
	started, first := time.Now(), -1
	for {
		now, err := w.sales(ctx, shops)
		if err != nil {
			return err
		}
		if first < 0 {
			first = now.paid
		}
		if now.paid > 0 && time.Since(started) < 5*time.Minute {
			// This asks each workspace, which the worker feels.
			time.Sleep(2 * time.Second)
			continue
		}
		placed, stuck, made := now.placed-before.placed, now.stuck-before.stuck, now.orders-before.orders
		fmt.Printf("\n%d paid checkouts waited for the worker, and %d still do after %.0f s.\n",
			first, now.paid, time.Since(started).Seconds())
		fmt.Printf("%d checkouts became %d orders, and %d are stuck.\n", placed, made, stuck)
		if placed != made || stuck > 0 {
			return errors.New("paid checkouts and orders differ")
		}
		return ctx.Err()
	}
}

func (w *watch) waiting(ctx context.Context, shop *shop) (count int, err error) {
	err = w.ask(ctx, shop,
		`SELECT count(*) FROM meta_outbox_events WHERE published_at IS NULL AND topic = 'audit.entry'`, &count)
	return count, err
}

// ask reads one row from the database of a workspace.
func (w *watch) ask(ctx context.Context, shop *shop, question string, into ...any) error {
	conn, err := w.open(ctx, shop)
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx)) //nolint:errcheck // Only read from it.
	return conn.QueryRow(ctx, question).Scan(into...)
}

// metric finds a value on a page of /metrics.
func metric(page, name string) float64 {
	for line := range strings.Lines(page) {
		if rest, ok := strings.CutPrefix(line, name+" "); ok {
			value, _ := strconv.ParseFloat(strings.TrimSpace(rest), 64)
			return value
		}
	}
	return 0
}
