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
	"strconv"
	"strings"
	"time"

	"github.com/metap-org/metap/pkg/kit/env"
	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/kit/shutdown"
	"github.com/metap-org/metap/pkg/web/middleware"

	"github.com/tuannm99/podzone/internal/checkout"
	"github.com/tuannm99/podzone/internal/checkoutpb"
	"github.com/tuannm99/podzone/internal/measures"
)

func main() {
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
	delay, err := strconv.Atoi(cmp.Or(os.Getenv("SHUTDOWN_DELAY_SECONDS"), "0"))
	if err != nil {
		return err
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
	conn, err := checkout.Dial(podzone, token)
	if err != nil {
		return err
	}
	defer conn.Close() //nolint:errcheck // The process ends.

	service := &checkout.Service{
		Podzone: checkoutpb.NewCheckoutsClient(conn), Provider: checkout.NewMock(token), Limit: limit, Trusted: trusted,
		Metrics: middleware.NewMetricsRegistry(),
	}
	told, stop := shutdown.Context(context.Background())
	defer stop()
	serving, end := context.WithCancel(context.Background())
	defer end()
	if os.Getenv("VALKEY_URL") != "" {
		measures.Watch(serving, service.Metrics, map[string]func(context.Context) error{"valkey": limit.Ping})
	}
	go func() {
		<-told.Done()
		service.Stopping.Store(true)
		time.Sleep(time.Duration(delay) * time.Second)
		end()
	}()
	server := httpx.NewServer(":"+cmp.Or(os.Getenv("PORT"), "4004"), service.Handler())
	return httpx.ServeContext(serving, server, httpx.DefaultShutdownTimeout)
}
