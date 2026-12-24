package main

import (
	"context"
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
	// buyer cases go to the storefront, all others to podzone.
	buyer bool
	// ask makes one request as the shop, to the pod.
	ask func(ctx context.Context, pod string, shop *shop) (status int, body []byte, err error)
}

var cases = []loadCase{
	{"read", false, func(ctx context.Context, pod string, shop *shop) (int, []byte, error) {
		return send(ctx, "GET", pod+"/api/pod.orders/"+shop.Order, shop, nil)
	}},
	{"list", false, func(ctx context.Context, pod string, shop *shop) (int, []byte, error) {
		return send(ctx, "GET", pod+"/api/pod.orders?limit=20", shop, nil)
	}},
	{"place", false, func(ctx context.Context, pod string, shop *shop) (int, []byte, error) {
		return send(ctx, "POST", pod+"/api/pod.orders/actions/place", shop, newOrder(shop))
	}},
	// What the storefront asks when it has no page.
	{"page", false, func(ctx context.Context, pod string, as *shop) (int, []byte, error) {
		return send(ctx, "GET", pod+"/public/shops/"+as.Address, &shop{Tenant: as.Tenant}, nil)
	}},
	{"buyer", true, func(ctx context.Context, pod string, as *shop) (int, []byte, error) {
		return send(ctx, "GET", pod+"/public/shops/"+as.Address, &shop{host: as.Address + ".localhost"}, nil)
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
	ctx context.Context, c loadCase, on *stack, watch *watch, shops []*shop, s settings,
) (result, error) {
	pods := on.pods
	if c.buyer {
		pods = on.storefronts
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
			for turn := caller; ctx.Err() == nil; turn++ {
				started := time.Now()
				if !started.Before(end) {
					break
				}
				status, body, err := c.ask(ctx, pods[turn%len(pods)], shops[turn%len(shops)])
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
	postgres, bouncer *pgx.Conn
	pods              []string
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
	w.postgres, err = pgx.Connect(ctx, postgres)
	return w, err
}

func (w *watch) close() {
	_ = w.postgres.Close(context.Background())
	_ = w.bouncer.Close(context.Background())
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

func (w *watch) waiting(ctx context.Context, shop *shop) (count int, err error) {
	config := w.postgres.Config()
	config.Database = "tenant_" + strings.ReplaceAll(shop.Tenant, "-", "")
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return 0, err
	}
	defer conn.Close(context.WithoutCancel(ctx)) //nolint:errcheck // Only read from it.
	err = conn.QueryRow(ctx,
		`SELECT count(*) FROM meta_outbox_events WHERE published_at IS NULL AND topic = 'audit.entry'`).Scan(&count)
	return count, err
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
