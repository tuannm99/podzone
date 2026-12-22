package operations

import (
	"context"

	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
)

type OrderRoutingInteractor struct {
	placement          *PlacementInteractor
	orderOperations    *OrderInteractor
	activityQueries    *ActivityInteractor
	routingCommands    routingctx.RoutingCommandUsecase
	routingQueries     routingctx.RoutingQueryUsecase
	exceptionCommands  *ExceptionInteractor
	fulfillmentCommand *FulfillmentInteractor
	settlementCommands *SettlementInteractor
}

var _ OrderRoutingUsecase = (*OrderRoutingInteractor)(nil)

func NewOrderRoutingInteractor(
	orders routingctx.OrderRoutingRepository,
	customerOrders routingctx.CustomerOrderRepository,
	products catalogctx.ProductRepository,
	partners routingctx.PartnerDirectory,
	contactAccess routingctx.BuyerContactAccess,
	dispatcher ddd.EventDispatcher,
	ids ddd.IDGenerator,
	clock ddd.Clock,
) OrderRoutingUsecase {
	orderUsecase := NewOrderInteractor(orders, dispatcher, clock)
	routingUsecase := NewRoutingInteractor(orders, products, partners, dispatcher, clock)

	return &OrderRoutingInteractor{
		placement:          NewPlacementInteractor(customerOrders, products, partners, contactAccess, dispatcher, ids, clock),
		orderOperations:    orderUsecase,
		activityQueries:    NewActivityInteractor(orders),
		routingCommands:    routingUsecase,
		routingQueries:     routingUsecase,
		exceptionCommands:  NewExceptionInteractor(orders, dispatcher, clock),
		fulfillmentCommand: NewFulfillmentInteractor(orders, dispatcher, clock),
		settlementCommands: NewSettlementInteractor(orders, dispatcher, clock),
	}
}

func (i *OrderRoutingInteractor) CreateOrder(ctx context.Context, cmd CreateOrderCmd) (*routingctx.Order, error) {
	return i.placement.CreateOrder(ctx, cmd)
}

func (i *OrderRoutingInteractor) GetOrder(
	ctx context.Context,
	storeID string,
	orderID string,
) (*routingctx.Order, error) {
	return i.placement.GetOrder(ctx, storeID, orderID)
}

func (i *OrderRoutingInteractor) ListOrderPage(
	ctx context.Context,
	query ListOrderPageQuery,
) (collection.Page[routingctx.Order], error) {
	return i.placement.ListOrderPage(ctx, query)
}

func (i *OrderRoutingInteractor) ListRoutedOrderPage(
	ctx context.Context,
	query ListRoutedOrderPageQuery,
) (collection.Page[routingctx.RoutedOrder], error) {
	return i.orderOperations.ListRoutedOrderPage(ctx, query)
}

func (i *OrderRoutingInteractor) ListRoutedOrderActivities(
	ctx context.Context,
	query routingctx.RoutedOrderActivityFeedQuery,
) (*routingctx.RoutedOrderActivityFeedPage, error) {
	return i.activityQueries.ListRoutedOrderActivities(ctx, query)
}

func (i *OrderRoutingInteractor) RecommendRoutedOrderPartner(
	ctx context.Context,
	query routingctx.RecommendRoutedOrderPartnerQuery,
) (*routingctx.RoutedOrderRecommendation, error) {
	return i.routingQueries.RecommendRoutedOrderPartner(ctx, query)
}

func (i *OrderRoutingInteractor) ForceRerouteBlockedOrder(
	ctx context.Context,
	cmd routingctx.ForceRerouteBlockedOrderCmd,
) (*routingctx.RoutedOrder, error) {
	return i.routingCommands.ForceRerouteBlockedOrder(ctx, cmd)
}

func (i *OrderRoutingInteractor) AdvanceRoutedOrder(
	ctx context.Context,
	storeID string,
	orderID string,
) (*routingctx.RoutedOrder, error) {
	return i.orderOperations.AdvanceFulfillmentOrder(ctx, orderctx.AdvanceFulfillmentOrderCmd{
		StoreID: storeID,
		OrderID: orderID,
	})
}

func (i *OrderRoutingInteractor) OpenOrderException(
	ctx context.Context,
	cmd OpenOrderExceptionCmd,
) (*routingctx.RoutedOrder, error) {
	return i.exceptionCommands.OpenOrderException(ctx, cmd)
}

func (i *OrderRoutingInteractor) UpdateOrderExceptionStatus(
	ctx context.Context,
	cmd UpdateOrderExceptionStatusCmd,
) (*routingctx.RoutedOrder, error) {
	return i.exceptionCommands.UpdateOrderExceptionStatus(ctx, cmd)
}

func (i *OrderRoutingInteractor) UpdateOrderShipment(
	ctx context.Context,
	cmd UpdateOrderShipmentCmd,
) (*routingctx.RoutedOrder, error) {
	return i.fulfillmentCommand.UpdateOrderShipment(ctx, cmd)
}

func (i *OrderRoutingInteractor) UpdateOrderSettlement(
	ctx context.Context,
	cmd UpdateOrderSettlementCmd,
) (*routingctx.RoutedOrder, error) {
	return i.settlementCommands.UpdateOrderSettlement(ctx, cmd)
}

func (i *OrderRoutingInteractor) UpdateOrderIssueHandling(
	ctx context.Context,
	cmd UpdateOrderIssueHandlingCmd,
) (*routingctx.RoutedOrder, error) {
	return i.settlementCommands.UpdateOrderIssueHandling(ctx, cmd)
}

func (i *OrderRoutingInteractor) UpdateOrderQueueControl(
	ctx context.Context,
	cmd UpdateOrderQueueControlCmd,
) (*routingctx.RoutedOrder, error) {
	return i.orderOperations.UpdateOrderQueueControl(ctx, cmd)
}

func (i *OrderRoutingInteractor) BulkUpdateRoutedOrders(
	ctx context.Context,
	cmd BulkUpdateRoutedOrdersCmd,
) ([]routingctx.RoutedOrder, error) {
	return i.orderOperations.BulkUpdateOrders(ctx, cmd)
}
