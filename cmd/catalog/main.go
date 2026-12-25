// catalog has the blank products that designs are printed on, and tells browsers of them. It has no database.
//
//	S3_BUCKET, S3_ENDPOINT, S3_PUBLIC_ENDPOINT, S3_REGION, S3_ACCESS_KEY, S3_SECRET_KEY
//	                        the storage, as in podzone
//	PORT                    4006 if it is not set
//	SHUTDOWN_DELAY_SECONDS  how long it still answers after it was told to stop
//
//	catalog import <folder>...   publishes the products of these folders, and ends
package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/kit/shutdown"

	"github.com/tuannm99/podzone/internal/catalog"
	"github.com/tuannm99/podzone/internal/files"
	"github.com/tuannm99/podzone/internal/measures"
)

func main() {
	run := serve
	if len(os.Args) > 1 {
		run = publish
	}
	if err := run(); err != nil {
		slog.Error("catalog", "error", err)
		os.Exit(1)
	}
}

func publish() error {
	if os.Args[1] != "import" || len(os.Args) < 3 {
		return fmt.Errorf("usage: catalog import <folder>")
	}
	ctx := context.Background()
	store, err := files.Open(ctx)
	if err != nil {
		return err
	}
	if err := store.EnsureBucket(ctx); err != nil {
		return err
	}
	for _, folder := range os.Args[2:] {
		changed, err := catalog.Import(ctx, store, folder)
		if err != nil {
			return fmt.Errorf("%s: %w", folder, err)
		}
		slog.Info("catalog: blank product", "folder", folder, "changed", changed)
	}
	return nil
}

func serve() error {
	delay, err := strconv.Atoi(cmp.Or(os.Getenv("SHUTDOWN_DELAY_SECONDS"), "0"))
	if err != nil {
		return err
	}
	store, err := files.Open(context.Background())
	if err != nil {
		return err
	}
	service := catalog.New(store)
	told, stop := shutdown.Context(context.Background())
	defer stop()
	serving, end := context.WithCancel(context.Background())
	defer end()
	measures.Watch(serving, service.Metrics, map[string]func(context.Context) error{"storage": store.Ping})
	go func() {
		<-told.Done()
		service.Stopping.Store(true)
		time.Sleep(time.Duration(delay) * time.Second)
		end()
	}()
	server := httpx.NewServer(":"+cmp.Or(os.Getenv("PORT"), "4006"), service.Handler())
	return httpx.ServeContext(serving, server, httpx.DefaultShutdownTimeout)
}
