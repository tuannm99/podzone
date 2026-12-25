// Package measures gives the small programs, which metap does not run, the same measures and request ids that podzone
// has from metap.
package measures

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/web/middleware"
	"github.com/prometheus/client_golang/prometheus"
)

// atOnce is how many requests a program works on. While podzone or Valkey hangs they wait here, each with about
// 60 KB, and 1,600 of them were more than the memory of checkout.
const atOnce = 500

// Counts shows one counter, with a value of label for each of what counts has.
func Counts(on *middleware.MetricsRegistry, name, help, label string, counts map[string]*atomic.Int64) {
	for value, count := range counts {
		on.Registry.MustRegister(prometheus.NewCounterFunc(
			prometheus.CounterOpts{Name: name, Help: help, ConstLabels: prometheus.Labels{label: value}},
			func() float64 { return float64(count.Load()) },
		))
	}
}

// Watch asks what the program needs every 15 seconds whether it answers, as podzone does.
func Watch(ctx context.Context, on *middleware.MetricsRegistry, checks map[string]func(context.Context) error) {
	on.Watch(ctx, 15*time.Second, checks)
}

// Around adds GET /metrics to mux, measures each of its routes, and gives each request an id, which is also in the
// answer. A panic becomes an error of that request, and one request too many gets a 503 at once.
func Around(mux *http.ServeMux, on *middleware.MetricsRegistry) http.Handler {
	mux.Handle("GET /metrics", on.Handler())
	return httpx.GenerateRequestIDs(on.Middleware(httpx.RequestContext(httpx.AtOnce(atOnce)(httpx.Recover(mux)))))
}
