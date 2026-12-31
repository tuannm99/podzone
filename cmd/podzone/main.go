// podzone is the service for stores, partners, products and orders, built on metap. Each workspace is a tenant of
// tenant-manager and has a database of its own. See docs/09-pzep/PZEP-0030-move-to-metap.md.
//
// Environment, besides what metap reads (DATABASE_URL, JWKS_KEYS_DIR, ...):
//
//	TENANT_MANAGER_DATABASE_URL  the database of tenant-manager
//	ACCOUNTS_URL                 where people sign in before they choose a workspace, as browsers reach it.
//	                             ACCOUNTS_INTERNAL_URL is the same for this process, and
//	                             ACCOUNTS_CLIENT_SECRET its secret there. Without it each workspace has
//	                             passwords of its own. See PZEP-0087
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
//	AUDIT_KEEP_MONTHS            how many full months of history stay in the databases. Older ones go to the storage.
//	                             0, the default, keeps all. tenant-manager has the same setting
//	COUNT_VIEWS                  false: this process does not count the views. One with JOBS_SLOTS=0 never does
//	KAFKA_REPLICAS               copies of a new topic, 1 if it is not set
//	CHECKOUT_TOKEN               lets the program checkout in, on CHECKOUT_PORT (4003). Without it no shop sells
//
// Commands, besides `podzone migrate`:
//
//	podzone publish-templates   gives the blank products of older versions to the program catalog
//	podzone history restore <workspace> 2026-01
//	                            brings a month of the history back from the storage for 30 days
//	podzone history check <workspace>
//	                            reads all of it in the storage, and whether somebody changed it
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
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/app"
	"github.com/metap-org/metap/pkg/config"
	"github.com/metap-org/metap/pkg/db"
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

	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/files"
	"github.com/tuannm99/podzone/internal/podzone/checkoutapi"
	_ "github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/events"
	"github.com/tuannm99/podzone/internal/podzone/guard"
	"github.com/tuannm99/podzone/internal/podzone/history"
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
	if len(os.Args) > 1 && os.Args[1] == "publish-templates" {
		if err := publishTemplates(context.Background()); err != nil {
			slog.Error("podzone: publishing the product templates", "error", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "history" {
		if err := oldHistory(context.Background(), os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "podzone history:", err)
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
	old := &history.Service{Months: env.Int("AUDIT_KEEP_MONTHS", 0)}
	token := os.Getenv("CHECKOUT_TOKEN")
	options := app.Options{
		Name:          "podzone",
		Migrations:    migrations.FS,
		MigrationsDir: "internal/podzone/migrations",
		WrapBackend: func(state *web.State) (action.Backend, error) {
			return guard.All(state.Crud, state.Router, guard.Sends{
				Texts: state.SMS.Configured(), Mails: state.Outmail.Configured(),
			}), nil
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
		Jobs: func(state *web.State) (map[string]queue.Handler, error) {
			jobs := designs.Jobs()
			maps.Copy(jobs, checkouts.Jobs())
			maps.Copy(jobs, old.Jobs())
			maps.Copy(jobs, (&ordering.Teller{
				Records: state.Crud.Trusted(), Sink: action.NewSink(state.Router), Locker: state.Router,
				Texts: state.SMS, Mails: state.Outmail,
			}).Jobs())
			return jobs, nil
		},
		Schedules: append(ordering.Schedules(), history.Schedules()...),
		// Somebody has paid for some of them.
		KeepJobsOfClosedTenants: true,
		Routes: func(r *web.Router, state *web.State) {
			(&showcase.Service{
				Records: state.Crud.Trusted(), Databases: state.Router, Photos: designs, Sells: token != "",
			}).Mount(r, state)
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
			// It is not asked for anything here. Without it there are no uploads and no new images, but a copy that starts then
			// still has to take orders. publish-templates makes the bucket.
			store, err := files.Open(context.Background())
			if err != nil {
				return err
			}
			state.ObjectStore = store
			removeFiles(told, state.Lifecycle, store)
			designs.Files, designs.Templates = store, &blanks.Reader{Files: store}
			designs.Locker, designs.Records = state.Router, state.Crud.Trusted()
			designs.Limits = state.Router
			old.Databases, old.Files = state.Router, store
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
	var broker *events.Sender
	if brokers := os.Getenv("KAFKA_BROKERS"); brokers != "" {
		options.Events = func(*web.State) (_ outbox.Sender, err error) {
			broker, err = openEvents(brokers)
			return broker, err
		}
		options.EventsWanted = events.Wanted
	}
	// For the alarms. Buyers and teams notice some of these late or not at all.
	options.Dependencies = func(state *web.State) (map[string]func(context.Context) error, error) {
		checks := map[string]func(context.Context) error{"workspaces": reachWorkspaces}
		if store, ok := state.ObjectStore.(*s3store.S3ObjectStore); ok {
			checks["storage"] = store.Ping
		}
		if broker != nil {
			checks["kafka"] = broker.Ping
		}
		return checks, nil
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
	server, err := checkoutapi.New(checkouts, state.Lifecycle, token, state.PublicAppURL, state.TenantsWhileAway)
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
			slog.ErrorContext(ctx, "podzone: the port for checkout", "error", err)
		}
	}()
	return answered, nil
}

func openEvents(brokers string) (*events.Sender, error) {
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

// reachWorkspaces goes the way of the requests to the database of a workspace, so through PgBouncer, but to that of the
// service.
func reachWorkspaces(ctx context.Context) error {
	own, err := pgx.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	// It has settings of a pool too.
	way, err := pgxpool.ParseConfig(strings.ReplaceAll(os.Getenv("TENANT_DSN_TEMPLATE"), "{database}", own.Database))
	if err != nil {
		return err
	}
	conn, err := pgx.ConnectConfig(ctx, way.ConnConfig)
	if err != nil {
		return err
	}
	defer conn.Close(ctx) //nolint:errcheck // Only asked.
	return conn.Ping(ctx)
}

func publishTemplates(ctx context.Context) error {
	url, err := env.Require("DATABASE_URL")
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	store, err := openStorage(ctx)
	if err != nil {
		return err
	}
	return templates.Publish(ctx, pool, store)
}

// openStorage is for commands. It makes the bucket if there is none.
func openStorage(ctx context.Context) (*s3store.S3ObjectStore, error) {
	store, err := files.Open(ctx)
	if err != nil {
		return nil, err
	}
	return store, store.EnsureBucket(ctx)
}

// useWorkspaces serves the workspaces of tenant-manager, each from its own database.
func useWorkspaces(ctx context.Context, options *app.Options) error {
	url, err := env.Require("TENANT_MANAGER_DATABASE_URL")
	if err != nil {
		return err
	}
	pool, err := db.Connect(ctx, url)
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
