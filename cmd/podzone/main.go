// podzone is the service for stores, partners, products and orders, built on metap. Each workspace is a tenant of
// tenant-manager and has a database of its own. See docs/09-pzep/PZEP-0030-move-to-metap.md.
//
// Environment, besides what metap reads (DATABASE_URL, JWKS_KEYS_DIR, ...):
//
//	TENANT_MANAGER_DATABASE_URL  the database of tenant-manager
//	TENANT_DSN_TEMPLATE          connection string of a workspace, with {database}
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/app"
	"github.com/metap-org/metap/pkg/config"
	"github.com/metap-org/metap/pkg/kit/env"
	"github.com/metap-org/metap/pkg/secrets"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/metap/pkg/web"
	"github.com/metap-org/tenant-manager/dsn"
	"github.com/metap-org/tenant-manager/lifecycle"
	"github.com/metap-org/tenant-manager/registry"

	_ "github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/guard"
	"github.com/tuannm99/podzone/internal/podzone/migrations"
	"github.com/tuannm99/podzone/internal/podzone/ordering"
	_ "github.com/tuannm99/podzone/internal/podzone/roles"
)

func main() {
	config.MustLoadFileFromEnv()
	options := app.Options{
		Name:          "podzone",
		Migrations:    migrations.FS,
		MigrationsDir: "internal/podzone/migrations",
		WrapBackend: func(state *web.State) (action.Backend, error) {
			return guard.All(state.Crud), nil
		},
		// The actions write orders behind the guards, which refuse every other write to them.
		Actions: func(state *web.State, registry *action.Registry) error {
			deps := action.Deps{Records: state.Crud, Sink: action.NewSink(state.Router)}
			return ordering.Register(registry, deps, state.Router)
		},
	}
	// Writing and running migrations needs no workspace.
	if len(os.Args) < 2 {
		if err := useWorkspaces(context.Background(), &options); err != nil {
			slog.Error("podzone: connecting to tenant-manager", "error", err)
			os.Exit(1)
		}
	}
	app.Main(options)
}

// useWorkspaces serves the workspaces of tenant-manager, each from its own database.
func useWorkspaces(ctx context.Context, options *app.Options) error {
	url, err := env.Require("TENANT_MANAGER_DATABASE_URL")
	if err != nil {
		return err
	}
	template, err := env.Require("TENANT_DSN_TEMPLATE")
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	options.Registry = registry.New(pool)
	options.TenantSecrets = func(next secrets.Store) (secrets.Store, error) {
		return dsn.NewStore(template, next)
	}
	options.Lifecycle = addresses{manager: &lifecycle.Service{Pool: pool}}
	return nil
}

// addresses finds a workspace by its address and knows its name. It cannot delete one: that stays
// with tenant-manager.
type addresses struct {
	tenancy.NoLifecycle
	manager *lifecycle.Service
}

func (a addresses) Name(ctx context.Context, workspace uuid.UUID) string {
	return a.manager.Name(ctx, workspace)
}

func (a addresses) TenantForHostname(ctx context.Context, host string) (uuid.UUID, bool, error) {
	return a.manager.TenantForHostname(ctx, host)
}
