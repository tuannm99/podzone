// storefront answers buyers with the public pages of shops. It asks podzone and keeps the answers.
//
//	PODZONE_URL             podzone, such as http://podzone:4001
//	VALKEY_URL              keeps pages for all copies, such as redis://valkey:6379. Without it each has its own
//	KAFKA_BROKERS           tells of changes in shops, and takes views of products, such as kafka:9092. Without it a
//	                        change shows within a minute, and nobody counts views
//	CELL                    the cell whose shops it has, as podzone at PODZONE_URL has it. Empty when all share it
//	PORT                    4002 if it is not set
//	MEMORY_MB               for pages and photos in this process, 64 if it is not set
//	SHUTDOWN_DELAY_SECONDS  how long it still answers after it was told to stop
package main

import (
	"cmp"
	"context"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/metap-org/metap/pkg/kit/env"
	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/kit/shutdown"

	"github.com/tuannm99/podzone/internal/measures"
	"github.com/tuannm99/podzone/internal/storefront"
)

func main() {
	if err := run(); err != nil {
		slog.Error("storefront", "error", err)
		os.Exit(1)
	}
}

func run() error {
	podzone, err := env.Require("PODZONE_URL")
	if err != nil {
		return err
	}
	megabytes, err := strconv.Atoi(cmp.Or(os.Getenv("MEMORY_MB"), "64"))
	if err != nil {
		return err
	}
	delay, err := strconv.Atoi(cmp.Or(os.Getenv("SHUTDOWN_DELAY_SECONDS"), "0"))
	if err != nil {
		return err
	}
	var shared *storefront.Valkey
	if url := os.Getenv("VALKEY_URL"); url != "" {
		if shared, err = storefront.OpenValkey(url); err != nil {
			return err
		}
		defer shared.Close() //nolint:errcheck // The process ends.
	}
	service, err := storefront.New(podzone, megabytes<<20, shared)
	if err != nil {
		return err
	}
	if brokers := os.Getenv("KAFKA_BROKERS"); brokers != "" {
		end, err := service.Connect(brokers, os.Getenv("CELL"))
		if err != nil {
			return err
		}
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			end(ctx)
		}()
	}
	told, stop := shutdown.Context(context.Background())
	defer stop()
	serving, end := context.WithCancel(context.Background())
	defer end()
	if shared != nil {
		measures.Watch(serving, service.Metrics, map[string]func(context.Context) error{"valkey": shared.Ping})
	}
	go func() {
		<-told.Done()
		service.Stopping.Store(true)
		time.Sleep(time.Duration(delay) * time.Second)
		end()
	}()
	server := httpx.NewServer(":"+cmp.Or(os.Getenv("PORT"), "4002"), service.Handler())
	return httpx.ServeContext(serving, server, httpx.DefaultShutdownTimeout)
}
