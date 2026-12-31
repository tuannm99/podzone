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
	"maps"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"
)

type settings struct {
	Callers    int
	Workspaces int
	Seconds    int
	// Stores is how many shops each workspace has, and Orders how many the first one has at least.
	Stores, Orders int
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
		podzone, accounts, mail, postgres, bouncer string
		state, only, storefront, checkout, catalog string
		entrance                                   string
		accept                                     bool
		buyers, perSecond                          int
	)
	flag.IntVar(&s.Callers, "callers", 32, "requests at the same time")
	flag.IntVar(&s.Workspaces, "workspaces", 50, "workspaces that share them")
	flag.IntVar(&s.Stores, "stores", 20, "shops of each workspace")
	flag.IntVar(&s.Orders, "orders", 100_000, "orders of the first workspace")
	flag.IntVar(&s.Seconds, "seconds", 8, "length of each case")
	flag.StringVar(&only, "only", "", "cases to run, such as list,place. All if empty")
	flag.StringVar(&podzone, "podzone", "http://podzone:4001", "each address behind the name gets requests")
	flag.StringVar(&storefront, "storefront", "http://storefront:4002", "the same for buyers")
	flag.StringVar(&checkout, "checkout", "http://checkout:4004", "the same for buyers who order")
	flag.StringVar(&catalog, "catalog", "http://catalog:4006", "the same for the editor")
	flag.StringVar(&entrance, "entrance", "http://edge:8080", "podzone-edge, for the cases that come through it")
	flag.StringVar(&accounts, "accounts", "http://accounts:4001", "where people sign in")
	flag.StringVar(&mail, "mail", "http://mockhub:8053", "the API of mockhub, which gets the mails")
	flag.StringVar(&postgres, "postgres", "postgres://postgres:postgres@postgres:5432/postgres", "counts connections")
	flag.StringVar(&bouncer, "pgbouncer", "postgres://podzone_app:podzone_app@pgbouncer:6432/pgbouncer", "counts SQL")
	flag.StringVar(&state, "state", "/state", "folder for the workspaces and the last result")
	flag.IntVar(&buyers, "steady", 0, "let so many buyers order in each second until it is stopped, for break_metap.py")
	flag.IntVar(&perSecond, "target", 0, "only start so many orders in each second, for `make orders-target`")
	flag.BoolVar(&accept, "accept", false, "take the numbers of this run as those to compare with, also lower ones")
	flag.Parse()
	if min(s.Callers, s.Workspaces, s.Seconds, s.Stores) < 1 {
		fatal(errors.New("callers, workspaces, seconds and stores must be at least 1"))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pods, err := addresses(ctx, podzone)
	fatal(err)
	s.Pods = len(pods)
	entrances, err := addresses(ctx, entrance)
	fatal(err)
	stack := &stack{pods: pods, entrances: entrances, accounts: accounts, mail: mail}
	if perSecond == 0 {
		stack.storefronts, err = addresses(ctx, storefront)
		fatal(err)
		stack.checkouts, err = addresses(ctx, checkout)
		fatal(err)
		stack.catalogs, err = addresses(ctx, catalog)
		fatal(err)
	}
	shops, err := stack.shops(ctx, filepath.Join(state, "shops.json"), s.Workspaces)
	fatal(err)
	watch, err := newWatch(ctx, postgres, bouncer, pods)
	fatal(err)
	defer watch.close()
	fmt.Fprintf(os.Stderr, "looking for %d shops and %d orders ...\n", s.Workspaces*s.Stores, s.Orders)
	all, err := watch.gather(ctx, shops, s.Stores, s.Orders)
	fatal(err)
	fatal(watch.unlimited(ctx, shops))

	if buyers > 0 {
		fatal(all.open(ctx, entrances))
		fatal((&steady{entrance: entrances[0], all: all}).run(ctx, watch, buyers))
		return
	}

	if perSecond > 0 {
		aim := &target{
			entrance: entrances[0], all: all, perSecond: perSecond, length: time.Duration(s.Seconds) * time.Second,
		}
		got, err := aim.run(ctx, watch)
		fatal(err)
		fatal(json.NewEncoder(os.Stdout).Encode(got))
		return
	}

	sold, err := watch.sales(ctx, shops)
	fatal(err)

	// Another load says nothing about this one.
	last := filepath.Join(state, fmt.Sprintf("best-%d-%d-%d-%d-%d-%d.json",
		s.Callers, s.Workspaces, s.Stores, s.Orders, s.Pods, s.Seconds))
	best := map[string]result{}
	var before run
	fatal(load(last, &before))
	for _, r := range before.Results {
		best[r.Case] = r
	}

	now := run{Settings: s, At: time.Now()}
	for _, c := range cases {
		if only != "" && !strings.Contains(","+only+",", ","+c.name+",") {
			continue
		}
		fmt.Fprintln(os.Stderr, c.name, "...")
		got, err := measure(ctx, c, stack, watch, all, s)
		fatal(err)
		if old, ok := best[c.name]; ok && !accept && fell(old, got) != "" {
			// Something else may have used the computer.
			fmt.Fprintln(os.Stderr, c.name, "again ...")
			got, err = measure(ctx, c, stack, watch, all, s)
			fatal(err)
		}
		now.Results = append(now.Results, got)
	}
	if now.has("checkout") || now.has("day") || now.has("peak") {
		fatal(watch.orders(ctx, shops, sold))
	}
	report(now, best)
	if only == "" {
		fatal(watch.after(ctx, shops))
	}
	bad := false
	for _, r := range now.Results {
		if r.Failed > 0 {
			bad = true
			fmt.Printf("%s: %d requests failed, such as %s\n", r.Case, r.Failed, r.Failure)
			continue
		}
		old, ok := best[r.Case]
		if ok && !accept {
			if why := fell(old, r); why != "" {
				bad = true
				fmt.Printf("%s: %s\n", r.Case, why)
				continue
			}
			r = better(old, r)
		}
		best[r.Case] = r
	}
	next := run{Settings: s, At: now.At}
	for _, name := range slices.Sorted(maps.Keys(best)) {
		next.Results = append(next.Results, best[name])
	}
	fatal(save(last, next))
	if bad {
		fatal(errors.New("a number fell or a request failed. If this is right, run it once with -accept"))
	}
}

// Two runs of the same code differ by up to 10 %, and SQL that runs beside is in the count of statements.
const (
	leastPart     = 0.8
	mostStatement = 1.15
)

// fell says what is clearly worse than before, if anything is.
func fell(old, now result) string {
	switch {
	case now.PerSecond < old.PerSecond*leastPart:
		return fmt.Sprintf("%.0f requests/s, and it was %.0f", now.PerSecond, old.PerSecond)
	case now.Statements > old.Statements*mostStatement+1:
		return fmt.Sprintf("%.1f SQL statements for a request, and it was %.1f", now.Statements, old.Statements)
	}
	return ""
}

// better goes up with a good run, but only halfway, as that may have been luck. It never goes down, or many small
// steps back would be none.
func better(old, now result) result {
	if now.PerSecond > old.PerSecond {
		old.PerSecond = (old.PerSecond + now.PerSecond) / 2
	}
	old.Statements = min(old.Statements, now.Statements)
	return old
}

func report(now run, best map[string]result) {
	s := now.Settings
	fmt.Printf("\n%d callers, %d workspaces with %d shops each, podzone x %d, %d s for each case\n\n",
		s.Callers, s.Workspaces, s.Stores, s.Pods, s.Seconds)
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(w, "case\trequests/s\tbest\tp50 ms\tp95 ms\tp99 ms\tfailed\tSQL each\twait ms each\tconnections\t")
	for _, r := range now.Results {
		old := "-"
		if b, ok := best[r.Case]; ok {
			old = fmt.Sprintf("%.0f", b.PerSecond)
		}
		fmt.Fprintf(w, "%s\t%.0f\t%s\t%.0f\t%.0f\t%.0f\t%d\t%.0f\t%.1f\t%d\t\n", r.Case, r.PerSecond, old,
			r.P50, r.P95, r.P99, r.Failed, r.Statements, r.Wait, r.Connections)
	}
	w.Flush()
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
