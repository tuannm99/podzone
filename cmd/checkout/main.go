// checkout takes the orders of buyers and sends them to pay. podzone keeps the orders.
//
//	PODZONE_GRPC            podzone, such as dns:///podzone:4003. Behind the name can be several copies
//	CHECKOUT_TOKEN          the same secret as podzone has
//	PAYMENTS                who takes the money. There is only "mock": everybody orders without money
//	VALKEY_URL              counts requests for all copies, such as redis://valkey:6379. Without it each counts alone
//	TRUSTED_PROXIES         networks of the proxies in front, which say who asks
//	PORT                    4004 if it is not set
//	SHUTDOWN_DELAY_SECONDS  how long it still answers after it was told to stop
package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/metap-org/metap/pkg/kit/env"
	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/observe"
	"github.com/metap-org/metap/pkg/web/middleware"

	"github.com/tuannm99/podzone/internal/checkout"
	"github.com/tuannm99/podzone/internal/checkoutpb"
)

func main() {
	observe.Init()
	if err := run(); err != nil {
		slog.Error("checkout", "error", err)
		os.Exit(1)
	}
}

func run() error {
	podzone, err := env.Require("PODZONE_GRPC")
	if err != nil {
		return err
	}
	token, err := env.Require("CHECKOUT_TOKEN")
	if err != nil {
		return err
	}
	// Nobody should get the mock because a setting was forgotten.
	if payments := os.Getenv("PAYMENTS"); payments != "mock" {
		return fmt.Errorf("PAYMENTS is %q, and only mock exists", payments)
	}
	var networks []string
	if list := os.Getenv("TRUSTED_PROXIES"); list != "" {
		networks = strings.Split(list, ",")
	}
	trusted, err := httpx.ParseTrustedProxies(networks)
	if err != nil {
		return err
	}
	limit, err := checkout.NewLimit(os.Getenv("VALKEY_URL"))
	if err != nil {
		return err
	}
	defer limit.Close() //nolint:errcheck // The process ends.
	metrics := middleware.NewMetricsRegistry()
	conn, err := checkout.Dial(podzone, token, metrics)
	if err != nil {
		return err
	}
	defer conn.Close() //nolint:errcheck // The process ends.

	service := &checkout.Service{
		Podzone: checkoutpb.NewCheckoutsClient(conn), Provider: checkout.NewMock(token), Limit: limit, Trusted: trusted,
		Metrics: metrics,
	}
	checks := map[string]func(context.Context) error{}
	if os.Getenv("VALKEY_URL") != "" {
		checks["valkey"] = limit.Ping
	}
	return observe.Serve(context.Background(), observe.Program{
		Name: "checkout",
		Addr: ":" + cmp.Or(os.Getenv("PORT"), "4004"), Handler: service.Handler(), Metrics: service.Metrics,
		Checks: checks, Stopping: &service.Stopping,
	})
}
