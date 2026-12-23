// Package mockup keeps products with designs on them and renders the mockups and print files.
package mockup

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"go.uber.org/fx"
	"google.golang.org/grpc"

	"github.com/tuannm99/podzone/internal/mockup/application"
	"github.com/tuannm99/podzone/internal/mockup/config"
	"github.com/tuannm99/podzone/internal/mockup/controller/grpchandler"
	"github.com/tuannm99/podzone/internal/mockup/domain"
	"github.com/tuannm99/podzone/internal/mockup/infrastructure/designfiles"
	"github.com/tuannm99/podzone/internal/mockup/infrastructure/repository"
	"github.com/tuannm99/podzone/internal/mockup/migrations"
	"github.com/tuannm99/podzone/internal/mockup/render"
	pbmockupv1 "github.com/tuannm99/podzone/pkg/api/proto/mockup/v1"
	"github.com/tuannm99/podzone/pkg/ddd"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/pds3"
	"github.com/tuannm99/podzone/pkg/pdsql"
	"github.com/tuannm99/podzone/pkg/pdstoreauth"
	"github.com/tuannm99/podzone/pkg/pdworker"
)

const migrationTimeout = 30 * time.Second

// Module is what the API, the worker and the operator command share.
var Module = fx.Options(
	pdsql.ModuleFor("mockup"),
	fx.Provide(
		config.NewConfigFromKoanf,
		fx.Annotate(repository.New, fx.As(new(domain.Repository))),
		func(cfg config.Config) *pds3.Store { return pds3.New(cfg.Storage) },
		func(store *pds3.Store) domain.ObjectStore { return store },
		fx.Annotate(ddd.NewUUIDGenerator, fx.As(new(ddd.IDGenerator))),
		fx.Annotate(ddd.NewSystemClock, fx.As(new(ddd.Clock))),
	),
)

var ServerModule = fx.Options(
	Module,
	fx.Provide(
		fx.Annotate(application.NewInteractor, fx.As(new(application.Usecase))),
		fx.Annotate(designfiles.New, fx.As(new(domain.DesignFiles))),
		func(cfg config.Config) pdstoreauth.Config {
			return pdstoreauth.Config{Auth: cfg.Auth, IAM: cfg.IAM, GuestSecret: cfg.GuestSecret}
		},
		pdstoreauth.New,
		grpchandler.NewServer,
	),
	fx.Invoke(migrate, registerServer),
)

var WorkerModule = fx.Options(
	Module,
	fx.Provide(
		fx.Annotate(render.New, fx.As(new(domain.Renderer))),
		fx.Annotate(application.NewWorker, fx.As(new(pdworker.Worker))),
	),
	fx.Invoke(pdworker.StartWorker),
)

// TemplatesModule serves the operator command.
var TemplatesModule = fx.Options(
	Module,
	fx.Provide(application.NewImporter),
	fx.Invoke(migrate),
)

func registerServer(server *grpc.Server, handler *grpchandler.Server) {
	pbmockupv1.RegisterMockupServiceServer(server, handler)
}

type migrateParams struct {
	fx.In
	Logger pdlog.Logger
	Config *pdsql.Config `name:"sql-mockup-config"`
	DB     *sqlx.DB      `name:"sql-mockup"`
}

func migrate(p migrateParams) error {
	if !p.Config.ShouldRunMigration {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), migrationTimeout)
	defer cancel()
	if err := migrations.Apply(ctx, p.DB.DB, "postgres"); err != nil {
		return fmt.Errorf("migrate mockup database: %w", err)
	}
	p.Logger.Info("mockup database is up to date")
	return nil
}
