// podzone is the service for stores and partners, built on metap. Each workspace is a tenant of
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

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/app"
	"github.com/metap-org/metap/pkg/config"
	"github.com/metap-org/metap/pkg/kit/env"
	"github.com/metap-org/metap/pkg/web"

	_ "github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/guard"
	"github.com/tuannm99/podzone/internal/podzone/migrations"
	"github.com/tuannm99/podzone/internal/podzone/tenants"
)

func main() {
	config.MustLoadFileFromEnv()
	options := app.Options{
		Name:          "podzone",
		Migrations:    migrations.FS,
		MigrationsDir: "internal/podzone/migrations",
		WrapBackend: func(state *web.State) (action.Backend, error) {
			return guard.Partner{Backend: state.Crud}, nil
		},
	}
	// Writing and running migrations needs no workspace.
	if len(os.Args) < 2 {
		registry, err := workspaces(context.Background())
		if err != nil {
			slog.Error("podzone: connecting to tenant-manager", "error", err)
			os.Exit(1)
		}
		options.Registry = registry
	}
	app.Main(options)
}

func workspaces(ctx context.Context) (*tenants.Registry, error) {
	url, err := env.Require("TENANT_MANAGER_DATABASE_URL")
	if err != nil {
		return nil, err
	}
	template, err := env.Require("TENANT_DSN_TEMPLATE")
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	return tenants.New(pool, template)
}
