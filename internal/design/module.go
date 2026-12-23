// Package design keeps what people draw and upload, before it is put on a product.
package design

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"go.uber.org/fx"
	"google.golang.org/grpc"

	"github.com/tuannm99/podzone/internal/design/application"
	"github.com/tuannm99/podzone/internal/design/config"
	"github.com/tuannm99/podzone/internal/design/controller/grpchandler"
	"github.com/tuannm99/podzone/internal/design/domain"
	"github.com/tuannm99/podzone/internal/design/infrastructure/mockupservice"
	"github.com/tuannm99/podzone/internal/design/infrastructure/repository"
	"github.com/tuannm99/podzone/internal/design/migrations"
	"github.com/tuannm99/podzone/internal/design/move"
	pbdesignv1 "github.com/tuannm99/podzone/pkg/api/proto/design/v1"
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
	pdsql.ModuleFor("design"),
	fx.Provide(
		config.NewConfigFromKoanf,
		func(cfg config.Config) *pds3.Store { return pds3.New(cfg.Storage) },
		func(store *pds3.Store) domain.ObjectStore { return store },
		fx.Annotate(repository.New, fx.As(new(domain.Repository))),
		fx.Annotate(ddd.NewUUIDGenerator, fx.As(new(ddd.IDGenerator))),
		fx.Annotate(ddd.NewSystemClock, fx.As(new(ddd.Clock))),
	),
)

var ServerModule = fx.Options(
	Module,
	fx.Provide(
		func(cfg config.Config) pdstoreauth.Config { return pdstoreauth.Config{Auth: cfg.Auth, IAM: cfg.IAM} },
		pdstoreauth.New,
		func(cfg config.Config) (*pdstoreauth.Guests, error) {
			return pdstoreauth.NewGuests(cfg.GuestSecret, cfg.Auth.JWTSecret)
		},
		fx.Annotate(mockupservice.New, fx.As(new(domain.MockupService))),
		fx.Annotate(application.NewInteractor, fx.As(new(application.Usecase))),
		grpchandler.NewServer,
	),
	fx.Invoke(migrate, func(server *grpc.Server, handler *grpchandler.Server) {
		pbdesignv1.RegisterDesignServiceServer(server, handler)
	}),
)

var WorkerModule = fx.Options(
	Module,
	fx.Provide(fx.Annotate(application.NewWorker, fx.As(new(pdworker.Worker)))),
	fx.Invoke(pdworker.StartWorker),
)

// SetupModule serves the operator command.
var SetupModule = fx.Options(Module, fx.Invoke(migrate))

// MoveModule also opens the database of the Mockup service.
var MoveModule = fx.Options(SetupModule, pdsql.ModuleFor("mockup"), fx.Provide(move.New))

type migrateParams struct {
	fx.In
	Logger pdlog.Logger
	Config *pdsql.Config `name:"sql-design-config"`
	DB     *sqlx.DB      `name:"sql-design"`
}

func migrate(p migrateParams) error {
	if !p.Config.ShouldRunMigration {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), migrationTimeout)
	defer cancel()
	if err := migrations.Apply(ctx, p.DB.DB, "postgres"); err != nil {
		return fmt.Errorf("migrate design database: %w", err)
	}
	p.Logger.Info("design database is up to date")
	return nil
}
