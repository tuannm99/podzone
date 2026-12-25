package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// target starts the same number of orders in each second, however long the answers take, and says whether the stack
// kept up. The other cases wait for an answer before they ask again, so a slow stack gets less to do and looks fine.
type target struct {
	entrance  string
	all       *crowd
	perSecond int
	length    time.Duration

	underWay atomic.Int64

	mu     sync.Mutex
	paid   map[string][]payment // by workspace
	times  []time.Duration      // from the moment that the order was due until it was paid
	behind []time.Duration      // how late this program was itself
	failed int
	why    string
}

const (
	// settle is the time for connections and caches. Its orders are looked for like all others, but not timed.
	settle = 15 * time.Second
	// tooMany seconds of orders under way at once mean that nothing comes back any more. More only fill the memory.
	tooMany = 20

	// The limits of alerts.yml: RequestsSlow and OrdersLate.
	slowestPaid  = 2 * time.Second
	slowestOrder = time.Minute
	// A queue with more seconds of work than this grows, and five minutes more would show it.
	mostWaiting = 5
	// mostBehind is when the numbers are about this program and not about the stack.
	mostBehind = 100 * time.Millisecond
)

// targetResult is the last line of the output, for scripts/dev/measure_orders.py.
type targetResult struct {
	PerSecond int     `json:"perSecond"`
	Seconds   float64 `json:"seconds"`
	Asked     int     `json:"asked"`
	Paid      int     `json:"paid"`
	Failed    int     `json:"failed"`
	Why       string  `json:"why,omitempty"`
	// PaidMs is from the moment that an order was due until it was paid: half, 95 % and 99 %.
	PaidMs [3]float64 `json:"paidMs"`
	// OrderSeconds is from the payment to the order: half, 95 % and the longest.
	OrderSeconds [3]float64 `json:"orderSeconds"`
	// Waiting is how many paid orders were not made yet when the asking ended, and Most the most in between.
	Waiting  int     `json:"waiting"`
	Most     int     `json:"mostWaiting"`
	Lost     int     `json:"lost"`
	Twice    int     `json:"twice"`
	BehindMs float64 `json:"behindMs"`
	// Missed says what is not as it should be, and Invalid why the run says nothing.
	Missed  []string `json:"missed"`
	Invalid string   `json:"invalid,omitempty"`
}

func (t *target) run(ctx context.Context, watch *watch) (targetResult, error) {
	t.paid = map[string][]payment{}
	byHost := map[string]string{}
	for _, one := range t.all.workspaces {
		byHost[one.Address+".localhost"] = one.Tenant
	}
	asking, stop := context.WithCancel(ctx)
	defer stop()
	waiting := make(chan [2]int, 1)
	go func() { waiting <- t.follow(asking, watch) }()

	var buyers sync.WaitGroup
	begin := time.Now()
	timed, end := begin.Add(settle), begin.Add(settle+t.length)
	asked := 0
	for ; ; asked++ {
		due := begin.Add(time.Duration(asked) * time.Second / time.Duration(t.perSecond))
		if !due.Before(end) || ctx.Err() != nil {
			break
		}
		time.Sleep(time.Until(due))
		if t.underWay.Load() >= int64(tooMany*t.perSecond) {
			t.fail(fmt.Sprintf("not asked, as %d others have no answer", tooMany*t.perSecond))
			continue
		}
		at := t.all.shops[rand.IntN(len(t.all.shops))] //nolint:gosec // No secret.
		t.underWay.Add(1)
		buyers.Go(func() {
			defer t.underWay.Add(-1)
			t.buyer(ctx, byHost[at.host], at, due, !due.Before(timed))
		})
	}
	stop()
	left := <-waiting
	buyers.Wait()
	if ctx.Err() != nil {
		return targetResult{}, ctx.Err()
	}

	fmt.Fprintln(os.Stderr, "looking for the order of each payment ...")
	out, err := t.outcome(ctx, watch)
	if err != nil {
		return targetResult{}, err
	}
	slices.Sort(t.times)
	slices.Sort(t.behind)
	late := make([]time.Duration, len(out.Orders))
	for i, one := range out.Orders {
		late[i] = time.Duration(one[1] * float64(time.Second))
	}
	slices.Sort(late)
	got := targetResult{
		PerSecond: t.perSecond, Seconds: t.length.Seconds(), Asked: asked, Paid: out.Paid, Failed: t.failed, Why: t.why,
		PaidMs:       [3]float64{percentile(t.times, 50), percentile(t.times, 95), percentile(t.times, 99)},
		OrderSeconds: [3]float64{percentile(late, 50) / 1000, percentile(late, 95) / 1000, percentile(late, 100) / 1000},
		Waiting:      left[0], Most: left[1], Lost: len(out.Lost), Twice: len(out.Twice), BehindMs: percentile(t.behind, 99),
	}
	got.judge()
	return got, nil
}

// buyer orders and pays once. Somebody real would try again, but a target that needs this is not reached.
func (t *target) buyer(ctx context.Context, workspace string, at guest, due time.Time, timed bool) {
	behind := time.Since(due)
	as := &shop{host: at.host}
	status, body, err := send(ctx, "POST", t.entrance+"/public/checkouts", as, checkoutOf(at))
	var made struct {
		Data struct{ Key, PaymentURL string }
	}
	if err == nil && status == http.StatusOK {
		err = json.Unmarshal(body, &made)
	}
	if err != nil || status != http.StatusOK {
		t.fail(said("order", status, body, err))
		return
	}
	status, body, err = send(ctx, "POST", t.entrance+made.Data.PaymentURL, as, url.Values{"decision": {"pay"}})
	if err != nil || status != http.StatusSeeOther && status != http.StatusOK {
		t.fail(said("pay", status, body, err))
		return
	}
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.paid[workspace] = append(t.paid[workspace], payment{made.Data.Key, now})
	if timed {
		t.times, t.behind = append(t.times, now.Sub(due)), append(t.behind, behind)
	}
}

func said(what string, status int, body []byte, err error) string {
	if err != nil {
		return what + ": " + err.Error()
	}
	return fmt.Sprintf("%s: %d %s", what, status, short(body))
}

func (t *target) fail(why string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.failed++
	t.why = cmp.Or(t.why, why)
}

// follow prints how it goes every 5 seconds until the asking ends. It returns how many paid orders wait in the queue at
// the end, and the most in between.
func (t *target) follow(asking context.Context, watch *watch) (left [2]int) {
	ctx := context.WithoutCancel(asking)
	look := func() {
		count, err := watch.queued(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, "the queue does not answer:", err)
			return
		}
		left = [2]int{count, max(left[1], count)}
	}
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	started, before := time.Now(), 0
	for {
		select {
		case <-asking.Done():
			look()
			return left
		case <-tick.C:
		}
		look()
		t.mu.Lock()
		paid := 0
		for _, one := range t.paid {
			paid += len(one)
		}
		failed := t.failed
		t.mu.Unlock()
		fmt.Fprintf(os.Stderr, "%4.0f s: %d orders/s paid, %d under way, %d wait for the worker, %d failed\n",
			time.Since(started).Seconds(), (paid-before)/5, t.underWay.Load(), left[0], failed)
		before = paid
	}
}

// queued counts the paid checkouts that are no order yet.
func (w *watch) queued(ctx context.Context) (count int, err error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	err = w.queue.QueryRow(ctx, `SELECT count(*) FROM meta_queue_jobs
		WHERE kind = 'checkout.place' AND status IN ('queued', 'running')`).Scan(&count)
	return count, err
}

// outcome looks for the orders until all are there, or for some minutes.
func (t *target) outcome(ctx context.Context, watch *watch) (outcome, error) {
	for started := time.Now(); ; time.Sleep(5 * time.Second) {
		var out outcome
		for _, one := range t.all.workspaces {
			if err := out.add(ctx, watch, one, t.paid[one.Tenant]); err != nil {
				return out, err
			}
		}
		if len(out.Lost) == 0 || time.Since(started) > wholeWait {
			return out, nil
		}
	}
}

// judge says what the target asks for and did not get.
func (r *targetResult) judge() {
	r.Missed = []string{}
	missed := func(bad bool, format string, values ...any) {
		if bad {
			r.Missed = append(r.Missed, fmt.Sprintf(format, values...))
		}
	}
	missed(r.Failed > 0, "%d of %d orders failed, such as %s", r.Failed, r.Asked, r.Why)
	missed(r.Lost > 0, "%d paid orders are lost", r.Lost)
	missed(r.Twice > 0, "%d paid orders are there twice", r.Twice)
	missed(r.PaidMs[2] > float64(slowestPaid.Milliseconds()),
		"one of 100 buyers waited longer than %.1f s", r.PaidMs[2]/1000)
	missed(r.OrderSeconds[2] > slowestOrder.Seconds(), "a paid order was made after %.0f s", r.OrderSeconds[2])
	missed(r.Waiting > mostWaiting*r.PerSecond,
		"%d paid orders waited for the worker at the end, which is more than %d s of them", r.Waiting, mostWaiting)
	if r.BehindMs > float64(mostBehind.Milliseconds()) {
		r.Invalid = fmt.Sprintf("the load program was %.0f ms late itself and needs more CPU", r.BehindMs)
	}
}
