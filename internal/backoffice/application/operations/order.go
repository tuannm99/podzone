package operations

import (
	"context"
	"strings"

	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	settlementctx "github.com/tuannm99/podzone/internal/backoffice/domain/settlement"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
)

type OrderInteractor struct {
	orders routingctx.OrderRoutingRepository
	events ddd.EventDispatcher
	clock  ddd.Clock
}

func NewOrderInteractor(
	orders routingctx.OrderRoutingRepository,
	dispatcher ddd.EventDispatcher,
	clock ddd.Clock,
) *OrderInteractor {
	return &OrderInteractor{orders: orders, events: dispatcher, clock: clock}
}

func (i *OrderInteractor) ListRoutedOrderPage(
	ctx context.Context,
	query ListRoutedOrderPageQuery,
) (collection.Page[routingctx.RoutedOrder], error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, query.StoreID)
	if err != nil {
		return collection.Page[routingctx.RoutedOrder]{}, err
	}
	return i.orders.ListPageByStore(ctx, storeID, query.Collection.Normalize())
}

func (i *OrderInteractor) AdvanceFulfillmentOrder(
	ctx context.Context,
	cmd orderctx.AdvanceFulfillmentOrderCmd,
) (*routingctx.RoutedOrder, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, cmd.StoreID)
	if err != nil {
		return nil, err
	}
	order, err := loadOrder(ctx, i.orders, storeID, cmd.OrderID, cmd.Version)
	if err != nil {
		return nil, err
	}
	now := i.clock.Now()
	domainEvents, err := advanceRoutedOrder(
		order,
		routingctx.ActivityActorFromContext(ctx),
		now,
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

func (i *OrderInteractor) UpdateOrderQueueControl(
	ctx context.Context,
	cmd orderctx.UpdateOrderQueueControlCmd,
) (*routingctx.RoutedOrder, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, cmd.StoreID)
	if err != nil {
		return nil, err
	}
	order, err := loadOrder(ctx, i.orders, storeID, cmd.OrderID, cmd.Version)
	if err != nil {
		return nil, err
	}

	now := i.clock.Now()
	domainEvents, err := updateOrderQueueControl(
		order,
		cmd.OperatorAssignee,
		cmd.ShipmentSlaDueAt,
		cmd.IssueSlaDueAt,
		routingctx.ActivityActorFromContext(ctx),
		now,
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

func (i *OrderInteractor) BulkUpdateOrders(
	ctx context.Context,
	cmd orderctx.BulkUpdateOrdersCmd,
) ([]routingctx.RoutedOrder, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, cmd.StoreID)
	if err != nil {
		return nil, err
	}
	if len(cmd.OrderIDs) == 0 {
		return nil, shared.NewFieldError("orderIds", "at least one routed order id is required")
	}
	if cmd.OperatorAssignee == nil && cmd.ShipmentSlaDueAt == nil && cmd.SettlementStatus == nil {
		return nil, shared.NewFieldError("input", "at least one bulk update field is required")
	}
	if cmd.SettlementStatus != nil && !settlementctx.IsStatus(*cmd.SettlementStatus) {
		return nil, orderctx.ErrSettlementStatusInvalid
	}

	updated := make([]routingctx.RoutedOrder, 0, len(cmd.OrderIDs))
	for _, rawID := range cmd.OrderIDs {
		orderID := strings.TrimSpace(rawID)
		if orderID == "" {
			continue
		}
		order, err := i.orders.GetByID(ctx, storeID, orderID)
		if err != nil {
			return nil, err
		}

		now := i.clock.Now()
		domainEvents, err := applyBulkQueueControl(
			order,
			cmd.OperatorAssignee,
			cmd.ShipmentSlaDueAt,
			cmd.SettlementStatus,
			routingctx.ActivityActorFromContext(ctx),
			now,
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
		updated = append(updated, *saved)
	}
	return updated, nil
}
