// podzone-load puts load on the Docker dev and prints how it did, next to the run before:
//
//	make dev                               in one terminal
//	make load                              in another
//	make load LOAD="-callers 96"           other settings, see -help
//
// It runs inside of Docker, straight to podzone and the storefront: the ingress of the dev is small, and only a
// neighbor may say for whom it asks, which the rate limit needs. On the first run it signs up its workspaces, and
// later runs use them again. It is for this one computer, so compare runs with each other and with nothing else.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"
)

type settings struct {
	Callers    int
	Workspaces int
	Seconds    int
	// Pods is how many copies of podzone answered.
	Pods int
}

type run struct {
	Settings settings
	At       time.Time
	Results  []result
}

func (r run) has(name string) bool {
	return slices.ContainsFunc(r.Results, func(one result) bool { return one.Case == name })
}

func main() {
	var (
		s                                          settings
		podzone, tenants, mail, postgres, bouncer  string
		state, only, storefront, checkout, catalog string
	)
	flag.IntVar(&s.Callers, "callers", 32, "requests at the same time")
	flag.IntVar(&s.Workspaces, "workspaces", 16, "workspaces that share them")
	flag.IntVar(&s.Seconds, "seconds", 8, "length of each case")
	flag.StringVar(&only, "only", "", "cases to run, such as list,place. All if empty")
	flag.StringVar(&podzone, "podzone", "http://podzone:4001", "each address behind the name gets requests")
	flag.StringVar(&storefront, "storefront", "http://storefront:4002", "the same for buyers")
	flag.StringVar(&checkout, "checkout", "http://checkout:4004", "the same for buyers who order")
	flag.StringVar(&catalog, "catalog", "http://catalog:4006", "the same for the editor")
	flag.StringVar(&tenants, "tenants", "http://tenant-manager:4001", "tenant-manager")
	flag.StringVar(&mail, "mail", "http://mailpit:8025", "Mailpit")
	flag.StringVar(&postgres, "postgres", "postgres://postgres:postgres@postgres:5432/postgres", "counts connections")
	flag.StringVar(&bouncer, "pgbouncer", "postgres://podzone_app:podzone_app@pgbouncer:6432/pgbouncer", "counts SQL")
	flag.StringVar(&state, "state", "/state", "folder for the workspaces and the last result")
	flag.Parse()
	if s.Callers < 1 || s.Workspaces < 1 || s.Seconds < 1 {
		fatal(errors.New("callers, workspaces and seconds must be at least 1"))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	pods, err := addresses(ctx, podzone)
	fatal(err)
	s.Pods = len(pods)
	storefronts, err := addresses(ctx, storefront)
	fatal(err)
	checkouts, err := addresses(ctx, checkout)
	fatal(err)
	catalogs, err := addresses(ctx, catalog)
	fatal(err)
	stack := &stack{
		pods: pods, storefronts: storefronts, checkouts: checkouts, catalogs: catalogs, tenants: tenants, mail: mail,
	}
	shops, err := stack.shops(ctx, filepath.Join(state, "shops.json"), s.Workspaces)
	fatal(err)
	watch, err := newWatch(ctx, postgres, bouncer, pods)
	fatal(err)
	defer watch.close()

	now := run{Settings: s, At: time.Now()}
	for _, c := range cases {
		if only != "" && !strings.Contains(","+only+",", ","+c.name+",") {
			continue
		}
		fmt.Fprintln(os.Stderr, c.name, "...")
		got, err := measure(ctx, c, stack, watch, shops, s)
		fatal(err)
		now.Results = append(now.Results, got)
	}
	fmt.Fprintln(os.Stderr, "nobody asks ...")
	late, left, err := watch.history(ctx, shops)
	fatal(err)
	// podzone looks more often for some seconds after a change.
	time.Sleep(6 * time.Second)
	idle, err := watch.idle(ctx, 20*time.Second)
	fatal(err)

	if now.has("checkout") {
		fatal(watch.orders(ctx, shops))
	}
	last := filepath.Join(state, "last.json")
	var before run
	// Another load says nothing about this one.
	if err := load(last, &before); err != nil || before.Settings != s {
		before = run{}
	}
	report(now, before)
	if left > 0 {
		fmt.Printf("\nThe history still misses %d changes %.0f s after the last request.\n", left, late.Seconds())
	} else {
		fmt.Printf("\nThe history was complete %.0f s after the last request.\n", late.Seconds())
	}
	fmt.Printf("While nobody asks: %.1f SQL statements a second for %d workspaces.\n", idle, s.Workspaces)
	fatal(save(last, now))
	for _, r := range now.Results {
		if r.Failed > 0 {
			fatal(fmt.Errorf("%s: %d requests failed, such as %s", r.Case, r.Failed, r.Failure))
		}
	}
}

func report(now, before run) {
	s := now.Settings
	fmt.Printf("\n%d callers, %d workspaces, podzone x %d, %d s for each case\n\n",
		s.Callers, s.Workspaces, s.Pods, s.Seconds)
	was := map[string]result{}
	for _, r := range before.Results {
		was[r.Case] = r
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(w, "case\trequests/s\tbefore\tp50 ms\tp95 ms\tp99 ms\tfailed\tSQL each\twait ms each\tconnections\t")
	for _, r := range now.Results {
		old := "-"
		if b, ok := was[r.Case]; ok {
			old = fmt.Sprintf("%.0f", b.PerSecond)
		}
		fmt.Fprintf(w, "%s\t%.0f\t%s\t%.0f\t%.0f\t%.0f\t%d\t%.0f\t%.1f\t%d\t\n", r.Case, r.PerSecond, old,
			r.P50, r.P95, r.P99, r.Failed, r.Statements, r.Wait, r.Connections)
	}
	w.Flush()
	if len(before.Results) > 0 {
		fmt.Printf("\nBefore was %s.\n", before.At.Local().Format("2006-01-02 15:04"))
	}
}

// addresses lists the copies of a service, which Docker has under one name.
func addresses(ctx context.Context, service string) ([]string, error) {
	u, err := url.Parse(service)
	if err != nil {
		return nil, err
	}
	hosts, err := net.DefaultResolver.LookupHost(ctx, u.Hostname())
	if err != nil {
		return nil, fmt.Errorf("%w. Does `make dev` run?", err)
	}
	all := make([]string, 0, len(hosts))
	for _, host := range hosts {
		all = append(all, "http://"+net.JoinHostPort(host, u.Port()))
	}
	return all, nil
}

func load(path string, into any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

func save(path string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func fatal(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "podzone-load:", err)
		os.Exit(1)
	}
}
