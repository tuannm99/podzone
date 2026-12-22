package backoffice

import (
	"go.uber.org/fx"

	backofficecatalog "github.com/tuannm99/podzone/internal/backoffice/application/catalog"
	backofficeoperations "github.com/tuannm99/podzone/internal/backoffice/application/operations"
	backofficestore "github.com/tuannm99/podzone/internal/backoffice/application/store"
	boconfig "github.com/tuannm99/podzone/internal/backoffice/config"
	"github.com/tuannm99/podzone/internal/backoffice/controller/graphql/resolver"
	backofficehttp "github.com/tuannm99/podzone/internal/backoffice/controller/httphandler"
	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	storectx "github.com/tuannm99/podzone/internal/backoffice/domain/store"
	"github.com/tuannm99/podzone/internal/backoffice/infrastructure/mockupplatform"
	partnerdirectory "github.com/tuannm99/podzone/internal/backoffice/infrastructure/partnerdirectory"
	catalogrepo "github.com/tuannm99/podzone/internal/backoffice/infrastructure/repository/catalog"
	routingrepo "github.com/tuannm99/podzone/internal/backoffice/infrastructure/repository/routing"
	storerepo "github.com/tuannm99/podzone/internal/backoffice/infrastructure/repository/store"
	"github.com/tuannm99/podzone/internal/backoffice/runtime/storeaccess"
	"github.com/tuannm99/podzone/internal/backoffice/runtime/tenancy"
	"github.com/tuannm99/podzone/pkg/ddd"
	dddinprocess "github.com/tuannm99/podzone/pkg/ddd/inprocess"
	"github.com/tuannm99/podzone/pkg/pdglobalmiddleware"
	"github.com/tuannm99/podzone/pkg/pdhttp"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/pdmongo"
	"github.com/tuannm99/podzone/pkg/pdtenantdb"
)

// newReadyRoute wires a real /readyz for backoffice (PS10,
// docs/07-problems/platform-scaling-2026-07-23.md /
// docs/09-pzep/PZEP-0019-staging-k8s-survivability-track-a.md) - pings the
// Mongo connection backoffice shares with onboarding (the KV placement
// store this service depends on for tenant routing), instead of the
// shared CommonGinMiddlewareModule's always-200 /healthz.
func newReadyRoute(logger pdlog.Logger, mongoClient pdmongo.MongoClient) pdhttp.RouteRegistrar {
	return pdglobalmiddleware.NewReadyRoute(logger, mongoClient.Ping)
}

// Module provides all backoffice dependencies (GraphQL, domain, infra)
var Module = fx.Options(
	fx.Provide(
		newTenantDBConfig,
		boconfig.NewConfigFromKoanf,
		fx.Annotate(
			NewTenantAuthorizer,
			fx.As(new(TenantAuthorizer)),
			fx.As(new(storectx.StoreAccess)),
			fx.As(new(routingctx.BuyerContactAccess)),
		),

		fx.Annotate(NewTenantBootstrapper, fx.As(new(TenantBootstrapper)), fx.As(new(tenancy.Readiness))),
		fx.Annotate(storeaccess.New, fx.As(new(storeaccess.Access))),
		fx.Annotate(tenancy.New, fx.As(new(tenancy.Runtime))),
		fx.Annotate(partnerdirectory.New, fx.As(new(routingctx.PartnerDirectory))),
		fx.Annotate(mockupplatform.New, fx.As(new(catalogctx.DesignRevisions))),
		fx.Annotate(dddinprocess.NewNoopEventDispatcher, fx.As(new(ddd.EventDispatcher))),
		fx.Annotate(ddd.NewUUIDGenerator, fx.As(new(ddd.IDGenerator))),
		fx.Annotate(ddd.NewSystemClock, fx.As(new(ddd.Clock))),

		// --- Infrastructure layer ---
		fx.Annotate(storerepo.New, fx.As(new(storectx.StoreRepository))),
		fx.Annotate(catalogrepo.New, fx.As(new(catalogctx.ProductRepository))),
		fx.Annotate(
			routingrepo.New,
			fx.As(new(routingctx.OrderRoutingRepository)),
			fx.As(new(routingctx.CustomerOrderRepository)),
		),

		// --- Domain layer ---
		fx.Annotate(backofficestore.NewInteractor, fx.As(new(storectx.StoreUsecase))),
		fx.Annotate(backofficecatalog.NewInteractor, fx.As(new(catalogctx.ProductUsecase))),
		fx.Annotate(
			backofficeoperations.NewOrderRoutingInteractor,
			fx.As(new(backofficeoperations.OrderRoutingUsecase)),
		),

		// --- GraphQL resolver root ---
		resolver.NewResolver,
		backofficehttp.NewStoreBootstrapHandler,
		fx.Annotate(
			func(handler *backofficehttp.StoreBootstrapHandler) pdhttp.RouteRegistrar {
				return handler.RegisterRoutes()
			},
			fx.ResultTags(`group:"gin-routes"`),
		),
		fx.Annotate(
			newReadyRoute,
			fx.ParamTags(``, `name:"mongo-onboarding"`),
			fx.ResultTags(`group:"gin-routes"`),
		),
	),

	pdtenantdb.Module,
	graphqlModule,
)
