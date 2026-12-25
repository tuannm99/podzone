// cellproxy stands between the edge and the cells, and sends each request to the cell of its workspace. An environment
// where all cells share their programs does not need it. See docs/09-pzep/PZEP-0063-pods-of-a-cell.md.
//
// It answers for the services of a cell on their own ports, so the edge only gets another name for them:
//
//	4001  podzone, at PODZONE_URL
//	4002  storefront, at STOREFRONT_URL
//	4004  checkout, at CHECKOUT_URL. Without that address nobody can order
//	4005  /health, /ready and /metrics
//
// Environment:
//
//	TENANT_MANAGER_DATABASE_URL  the list of workspaces
//	TENANT_CELLS                 the cells besides default, such as b. Each has its own PODZONE_URL_B and so on
//	SHUTDOWN_DELAY_SECONDS       how long it still answers after it was told to stop
package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/kit/env"
	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/kit/shutdown"
	"github.com/metap-org/metap/pkg/web/middleware"
	"github.com/metap-org/tenant-manager/cellproxy"
	"github.com/metap-org/tenant-manager/dsn"
	"github.com/metap-org/tenant-manager/lifecycle"
	"github.com/metap-org/tenant-manager/registry"
	"golang.org/x/sync/errgroup"
)

func main() {
	if err := run(); err != nil {
		slog.Error("cellproxy", "error", err)
		os.Exit(1)
	}
}

func run() error {
	list, err := env.Require("TENANT_MANAGER_DATABASE_URL")
	if err != nil {
		return err
	}
	delay, err := strconv.Atoi(cmp.Or(os.Getenv("SHUTDOWN_DELAY_SECONDS"), "0"))
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(context.Background(), list)
	if err != nil {
		return err
	}
	defer pool.Close()

	finder := cellproxy.NewFinder(registry.New(pool), &lifecycle.Service{Pool: pool})
	var stopping atomic.Bool
	measured := middleware.NewMetricsRegistry()
	servers := map[string]http.Handler{"4005": state(&stopping, measured)}
	for port, setting := range map[string]string{"4001": "PODZONE_URL", "4002": "STOREFRONT_URL", "4004": "CHECKOUT_URL"} {
		if setting == "CHECKOUT_URL" && os.Getenv(setting) == "" {
			continue
		}
		cells := map[string]string{}
		for _, cell := range dsn.CellsFromEnv() {
			if cells[cell], err = dsn.EnvOf(setting, cell); err != nil {
				return err
			}
		}
		if servers[port], err = cellproxy.New(finder, cells, dsn.DefaultCell); err != nil {
			return fmt.Errorf("%s: %w", setting, err)
		}
		servers[port] = around(servers[port], strings.ToLower(strings.TrimSuffix(setting, "_URL")), measured)
	}

	told, stop := shutdown.Context(context.Background())
	defer stop()
	serving, end := context.WithCancel(context.Background())
	defer end()
	go func() {
		<-told.Done()
		stopping.Store(true)
		time.Sleep(time.Duration(delay) * time.Second)
		end()
	}()
	all, serving := errgroup.WithContext(serving)
	for port, handler := range servers {
		all.Go(func() error {
			return httpx.ServeContext(serving, httpx.NewServer(":"+port, handler), httpx.DefaultShutdownTimeout)
		})
	}
	return all.Wait()
}

// atOnce is how many requests to one service are under way, so that a cell that hangs does not take all memory.
const atOnce = 300

// around measures the requests to a service, with its name as the route.
func around(service http.Handler, name string, measured *middleware.MetricsRegistry) http.Handler {
	limited := httpx.AtOnce(atOnce)(service)
	return measured.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Pattern = name
		limited.ServeHTTP(w, r)
	}))
}

func state(stopping *atomic.Bool, measured *middleware.MetricsRegistry) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", measured.Handler())
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) {
		if stopping.Load() {
			http.Error(w, "stopping", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	return mux
}
