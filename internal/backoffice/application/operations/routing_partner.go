package operations

import (
	"context"
	"strings"

	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/ddd"
	"github.com/tuannm99/podzone/pkg/toolkit"
)

type RoutingInteractor struct {
	orders   routingctx.OrderRoutingRepository
	products catalogctx.ProductRepository
	partners routingctx.PartnerDirectory
	events   ddd.EventDispatcher
	clock    ddd.Clock
}

var (
	_ routingctx.RoutingCommandUsecase = (*RoutingInteractor)(nil)
	_ routingctx.RoutingQueryUsecase   = (*RoutingInteractor)(nil)
)

func NewRoutingInteractor(
	orders routingctx.OrderRoutingRepository,
	products catalogctx.ProductRepository,
	partners routingctx.PartnerDirectory,
	dispatcher ddd.EventDispatcher,
	clock ddd.Clock,
) *RoutingInteractor {
	return &RoutingInteractor{
		orders:   orders,
		products: products,
		partners: partners,
		events:   dispatcher,
		clock:    clock,
	}
}

func (i *RoutingInteractor) RecommendRoutedOrderPartner(
	ctx context.Context,
	query routingctx.RecommendRoutedOrderPartnerQuery,
) (*routingctx.RoutedOrderRecommendation, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, query.StoreID)
	if err != nil {
		return nil, err
	}
	lines, _, err := orderableLines(ctx, i.products, storeID, query.Lines)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, shared.NewFieldError("lines", "at least one line is required")
	}
	country := strings.ToUpper(strings.TrimSpace(query.Country))
	if !orderctx.IsCountryCode(country) {
		return nil, shared.NewFieldError("country", "country must be a two-letter code such as US")
	}
	partners, err := activePartners(ctx, i.partners)
	if err != nil {
		return nil, err
	}
	return routingctx.Recommend(lines, routingctx.DestinationForCountry(country), partners), nil
}

func (i *RoutingInteractor) ForceRerouteBlockedOrder(
	ctx context.Context,
	cmd routingctx.ForceRerouteBlockedOrderCmd,
) (*routingctx.RoutedOrder, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, cmd.StoreID)
	if err != nil {
		return nil, err
	}
	order, err := i.orders.GetByID(ctx, storeID, strings.TrimSpace(cmd.OrderID))
	if err != nil {
		return nil, err
	}
	if order.Status != routingctx.RoutedOrderStatusRoutingBlocked {
		return nil, &shared.PreconditionError{Message: "routed order is not in routing_blocked status"}
	}
	preferredPartner := strings.TrimSpace(cmd.PreferredPartner)
	if preferredPartner == "" {
		return nil, shared.NewFieldError("preferredPartner", "preferred partner is required")
	}
	partners, err := activePartners(ctx, i.partners)
	if err != nil {
		return nil, err
	}
	lines := make([]routingctx.RoutingLine, 0, len(order.Lines))
	for _, line := range order.Lines {
		lines = append(lines, routingctx.RoutingLine{Line: line})
	}
	option, err := routingctx.EvaluatePreferredPartner(
		preferredPartner,
		lines,
		routingctx.DestinationOf(order),
		partners,
	)
	if err != nil {
		return nil, err
	}
	domainEvents, err := applyManualReroute(
		order,
		*option,
		routingctx.ActivityActorFromContext(ctx),
		i.clock.Now(),
	)
	if err != nil {
		return nil, err
	}
	saved, err := i.orders.Update(ctx, *order)
	if err != nil {
		return nil, err
	}
	if err := dispatchDomainEvents(ctx, i.events, domainEvents); err != nil {
		return nil, err
	}
	return saved, nil
}

func activePartners(
	ctx context.Context,
	directory routingctx.PartnerDirectory,
) ([]routingctx.PartnerRoutingProfile, error) {
	tenantID, err := toolkit.GetTenantID(ctx)
	if err != nil {
		return nil, err
	}
	return directory.ListActivePartners(ctx, tenantID)
}
