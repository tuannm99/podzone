// catalog has the blank products that designs are printed on, and tells browsers of them. That needs no database.
//
//	S3_BUCKET, S3_ENDPOINT, S3_PUBLIC_ENDPOINT, S3_REGION, S3_ACCESS_KEY, S3_SECRET_KEY
//	                        the storage, as in podzone
//	PORT                    4006 if it is not set
//	SHUTDOWN_DELAY_SECONDS  how long it still answers after it was told to stop
//
//	catalog import <folder>...   publishes the products of these folders, and ends
//	catalog manage               serves the page where people of the platform add products, with what metap reads
//	                             (DATABASE_URL, JWKS_KEYS_DIR, ...). CATALOG_ADMIN_EMAIL and CATALOG_ADMIN_PASSWORD make
//	                             its first account
//	catalog migrate ...          the tables of `catalog manage`
package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/app"
	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/kit/shutdown"
	"github.com/metap-org/metap/pkg/web"

	"github.com/tuannm99/podzone/internal/catalog"
	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/catalog/manage"
	"github.com/tuannm99/podzone/internal/catalog/manage/migrations"
	"github.com/tuannm99/podzone/internal/files"
	"github.com/tuannm99/podzone/internal/measures"
)

func main() {
	run := serve
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "manage", "migrate":
			run = manageProducts
		default:
			run = publish
		}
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

func manageProducts() error {
	ctx := context.Background()
	told, stop := shutdown.Context(ctx)
	defer stop()
	var service *manage.Service
	options := app.Options{
		Name:          "catalog",
		Migrations:    migrations.FS,
		MigrationsDir: "internal/catalog/manage/migrations",
		// It has one database, and all records belong to one tenant.
		SingleDatabase: true,
		DefaultTenant:  blanks.Owner,
		Modules:        []web.Mount{},
		WrapBackend: func(state *web.State) (action.Backend, error) {
			return manage.Guard{Backend: state.Crud}, nil
		},
		Configure: func(state *web.State) error {
			store, err := files.Open(ctx)
			if err != nil {
				return err
			}
			service = manage.New(store, state.Crud.Trusted(), blanks.Owner)
			go service.Run(told)
			return nil
		},
		Actions: func(state *web.State, registry *action.Registry) error {
			return service.Register(registry, action.Deps{Records: state.Crud, Sink: action.NewSink(state.Router)})
		},
		Routes: func(r *web.Router, state *web.State) { service.Mount(r, state) },
	}
	if os.Args[1] == "migrate" {
		return app.MigrateCommand(ctx, options, os.Args[2:], os.Stdout)
	}
	// The role and the first account are made at the start.
	for name, value := range map[string]string{
		"BOOTSTRAP_ON_BOOT": "true", "BOOTSTRAP_TENANT_IDS": blanks.Owner.String(),
	} {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	return app.Run(ctx, options)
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
