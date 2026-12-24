// podzone is the service for stores, partners, products and orders, built on metap. Each workspace is a tenant of
// tenant-manager and has a database of its own. See docs/09-pzep/PZEP-0030-move-to-metap.md.
//
// Environment, besides what metap reads (DATABASE_URL, JWKS_KEYS_DIR, ...):
//
//	TENANT_MANAGER_DATABASE_URL  the database of tenant-manager
//	TENANT_DSN_TEMPLATE          connection string of a workspace, with {database}
//	TENANT_CELLS                 more servers with workspaces, such as b, each with its TENANT_DSN_TEMPLATE_B
//	CELL                         this process serves only the workspaces of this cell, with TENANT_DSN_TEMPLATE for it.
//	                             DATABASE_URL is a database of the cell then, and TENANT_CELLS is not read. See PZEP-0063
//	S3_BUCKET, S3_ENDPOINT, S3_ACCESS_KEY, S3_SECRET_KEY
//	                             the storage of pictures and images. Only the bucket is needed on AWS, where a pod
//	                             has an identity
//	S3_PUBLIC_ENDPOINT           the same storage as browsers reach it, if that is another address
//	S3_REGION                    us-east-1 if it is not set
//	KAFKA_BROKERS                gets changes of shops and has the views of products, such as kafka:9092. Without it
//	                             everything else works
//	TENANT_DROP_AFTER_SECONDS    how long after its deletion the files of a workspace go, as in tenant-manager. 0, the
//	                             default, keeps them. A process with JOBS_SLOTS=0 never removes any
//	COUNT_VIEWS                  false: this process does not count the views. One with JOBS_SLOTS=0 never does
//	KAFKA_REPLICAS               copies of a new topic, 1 if it is not set
//	CHECKOUT_TOKEN               lets the program checkout in, on CHECKOUT_PORT (4003). Without it no shop sells
//
// Commands, besides `podzone migrate`:
//
//	podzone import-templates <folder>...   stores the blank products that designs are printed on
package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/app"
	"github.com/metap-org/metap/pkg/config"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/metap-org/metap/pkg/kit/env"
	"github.com/metap-org/metap/pkg/messaging/outbox"
	"github.com/metap-org/metap/pkg/secrets"
	"github.com/metap-org/metap/pkg/storage/s3store"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/metap/pkg/web"
	"github.com/metap-org/tenant-manager/dsn"
	"github.com/metap-org/tenant-manager/lifecycle"
	"github.com/metap-org/tenant-manager/registry"

	"github.com/tuannm99/podzone/internal/podzone/checkoutapi"
	_ "github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/events"
	"github.com/tuannm99/podzone/internal/podzone/guard"
	"github.com/tuannm99/podzone/internal/podzone/media"
	"github.com/tuannm99/podzone/internal/podzone/media/templates"
	"github.com/tuannm99/podzone/internal/podzone/migrations"
	"github.com/tuannm99/podzone/internal/podzone/ordering"
	_ "github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/showcase"
	"github.com/tuannm99/podzone/internal/podzone/views"
)

func main() {
	config.MustLoadFileFromEnv()
	if len(os.Args) > 1 && os.Args[1] == "import-templates" {
		if err := importTemplates(context.Background(), os.Args[2:]); err != nil {
			slog.Error("podzone: importing the product templates", "error", err)
			os.Exit(1)
		}
		return
	}
	// The reader of views says goodbye to Kafka. If not, the next one would wait until Kafka gives up on this one.
	told, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var wait []<-chan struct{}
	designs := &media.Service{}
	checkouts := &ordering.Checkouts{}
	token := os.Getenv("CHECKOUT_TOKEN")
	options := app.Options{
		Name:          "podzone",
		Migrations:    migrations.FS,
		MigrationsDir: "internal/podzone/migrations",
		WrapBackend: func(state *web.State) (action.Backend, error) {
			return guard.All(state.Crud, state.Router), nil
		},
		// The actions write orders behind the guards, which refuse every other write to them.
		Actions: func(state *web.State, registry *action.Registry) error {
			deps := action.Deps{Records: state.Crud, Sink: action.NewSink(state.Router)}
			if err := ordering.Register(registry, deps, state.Router, designs); err != nil {
				return err
			}
			if err := (&views.Service{Databases: state.Router}).Register(registry, deps); err != nil {
				return err
			}
			return designs.Register(registry, deps)
		},
		Jobs: func(*web.State) (map[string]queue.Handler, error) {
			jobs := designs.Jobs()
			maps.Copy(jobs, checkouts.Jobs())
			return jobs, nil
		},
		Schedules: ordering.Schedules(),
		// Somebody has paid for some of them.
		KeepJobsOfClosedTenants: true,
		Routes: func(r *web.Router, state *web.State) {
			designs.Mount(r, state)
			(&showcase.Service{Records: state.Crud.Trusted(), Photos: designs, Sells: token != ""}).Mount(r, state)
		},
		Configure: func(state *web.State) error {
			if brokers := os.Getenv("KAFKA_BROKERS"); brokers != "" && countsViews() {
				reader := &views.Reader{Brokers: brokers, Cell: os.Getenv("CELL"), Databases: state.Router}
				counted := make(chan struct{})
				go func() {
					defer close(counted)
					reader.Run(told)
				}()
				wait = append(wait, counted)
			}
			files, err := openStorage(context.Background())
			if err != nil {
				return err
			}
			state.ObjectStore = files
			removeFiles(told, state.Lifecycle, files)
			designs.Files, designs.Templates = files, &templates.Catalog{Pool: state.Pool, Files: files}
			designs.Locker, designs.Records = state.Router, state.Crud.Trusted()
			designs.Limits = state.Router
			checkouts.Records, checkouts.Sink = state.Crud.Trusted(), action.NewSink(state.Router)
			if token == "" {
				return nil
			}
			answered, err := openCheckout(told, checkouts, state, token)
			wait = append(wait, answered)
			return err
		},
	}
	// Without Kafka nobody reads any.
	options.EventsWanted = func(string) bool { return false }
	if brokers := os.Getenv("KAFKA_BROKERS"); brokers != "" {
		options.Events = func(*web.State) (outbox.Sender, error) { return openEvents(brokers) }
		options.EventsWanted = events.Wanted
	}
	// Writing and running migrations needs no workspace.
	if len(os.Args) < 2 {
		if err := useWorkspaces(context.Background(), &options); err != nil {
			slog.Error("podzone: connecting to tenant-manager", "error", err)
			os.Exit(1)
		}
	}
	app.Main(options)
	late := time.After(6 * time.Second)
	for _, done := range wait {
		select {
		case <-done:
		case <-late: // Kafka sorts its readers just now, and nobody can leave.
		}
	}
}

func countsViews() bool {
	return os.Getenv("JOBS_SLOTS") != "0" && os.Getenv("COUNT_VIEWS") != "false"
}

// firstCell is whether this process does what is for all cells. They share the storage and the list of deleted
// workspaces.
func firstCell() bool { return slices.Contains([]string{"", dsn.DefaultCell}, os.Getenv("CELL")) }

// removeFiles removes the files of deleted workspaces every hour, as long after the deletion as tenant-manager
// drops their databases. It is off when TENANT_DROP_AFTER_SECONDS is 0, as it is there. See PZEP-0058.
func removeFiles(ctx context.Context, workspaces tenancy.WorkspaceLifecycle, files lifecycle.Files) {
	after := env.Seconds("TENANT_DROP_AFTER_SECONDS", 0)
	manager, ok := workspaces.(*lifecycle.Service)
	if ok && after > 0 && os.Getenv("JOBS_SLOTS") != "0" && firstCell() {
		go manager.RunRemoveFiles(ctx, files, after, time.Hour)
	}
}

// openCheckout answers the program checkout until ctx ends.
func openCheckout(
	ctx context.Context, checkouts *ordering.Checkouts, state *web.State, token string,
) (<-chan struct{}, error) {
	server, err := checkoutapi.New(checkouts, state.Lifecycle, token, state.TenantsWhileAway)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", ":"+cmp.Or(os.Getenv("CHECKOUT_PORT"), "4003"))
	if err != nil {
		return nil, err
	}
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		if err := server.Serve(ctx, listener); err != nil {
			slog.Error("podzone: the port for checkout", "error", err)
		}
	}()
	return answered, nil
}

func openEvents(brokers string) (outbox.Sender, error) {
	replicas, err := strconv.ParseInt(cmp.Or(os.Getenv("KAFKA_REPLICAS"), "1"), 10, 16)
	if err != nil {
		return nil, fmt.Errorf("KAFKA_REPLICAS: %w", err)
	}
	sender, err := events.New(brokers, os.Getenv("CELL"))
	if err != nil {
		return nil, err
	}
	go sender.MakeTopics(context.Background(), int16(replicas))
	return sender, nil
}

func openStorage(ctx context.Context) (*s3store.S3ObjectStore, error) {
	settings := s3store.S3ObjectStoreConfig{
		EndpointURL:       os.Getenv("S3_ENDPOINT"),
		PublicEndpointURL: os.Getenv("S3_PUBLIC_ENDPOINT"),
		Region:            cmp.Or(os.Getenv("S3_REGION"), "us-east-1"),
		AccessKey:         os.Getenv("S3_ACCESS_KEY"),
		SecretKey:         os.Getenv("S3_SECRET_KEY"),
		ForcePathStyle:    true,
	}
	var err error
	if settings.Bucket, err = env.Require("S3_BUCKET"); err != nil {
		return nil, err
	}
	files, err := s3store.NewS3ObjectStore(ctx, settings)
	if err != nil {
		return nil, err
	}
	return files, files.EnsureBucket(ctx)
}

func importTemplates(ctx context.Context, folders []string) error {
	url, err := env.Require("DATABASE_URL")
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	files, err := openStorage(ctx)
	if err != nil {
		return err
	}
	catalog := &templates.Catalog{Pool: pool, Files: files}
	for _, folder := range folders {
		created, err := catalog.Import(ctx, folder)
		if err != nil {
			return fmt.Errorf("%s: %w", folder, err)
		}
		slog.Info("podzone: product template", "folder", folder, "new", created)
	}
	return catalog.Publish(ctx)
}

// useWorkspaces serves the workspaces of tenant-manager, each from its own database.
func useWorkspaces(ctx context.Context, options *app.Options) error {
	url, err := env.Require("TENANT_MANAGER_DATABASE_URL")
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	workspaces := registry.New(pool)
	options.TenantSecrets = func(next secrets.Store) (secrets.Store, error) { return dsn.FromEnv(next) }
	if cell := os.Getenv("CELL"); cell != "" {
		workspaces = workspaces.InCell(cell)
		options.TenantSecrets = func(next secrets.Store) (secrets.Store, error) {
			return dsn.NewOneCellStore(cell, os.Getenv("TENANT_DSN_TEMPLATE"), next)
		}
	}
	options.Registry = workspaces
	options.Lifecycle = &lifecycle.Service{Pool: pool}
	return nil
}
