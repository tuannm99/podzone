package operations

import (
	"context"

	exceptionctx "github.com/tuannm99/podzone/internal/backoffice/domain/exception"
	fulfillmentctx "github.com/tuannm99/podzone/internal/backoffice/domain/fulfillment"
	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	settlementctx "github.com/tuannm99/podzone/internal/backoffice/domain/settlement"
	"github.com/tuannm99/podzone/pkg/collection"
)

type (
	CreateOrderCmd                = orderctx.CreateOrderCmd
	AdvanceRoutedOrderCmd         = orderctx.AdvanceFulfillmentOrderCmd
	OpenOrderExceptionCmd         = exceptionctx.OpenOrderExceptionCmd
	UpdateOrderExceptionStatusCmd = exceptionctx.UpdateOrderExceptionStatusCmd
	UpdateOrderShipmentCmd        = fulfillmentctx.UpdateOrderShipmentCmd
	UpdateOrderSettlementCmd      = settlementctx.UpdateOrderSettlementCmd
	UpdateOrderIssueHandlingCmd   = settlementctx.UpdateOrderIssueHandlingCmd
	UpdateOrderQueueControlCmd    = orderctx.UpdateOrderQueueControlCmd
	BulkUpdateRoutedOrdersCmd     = orderctx.BulkUpdateOrdersCmd
	ListRoutedOrderPageQuery      = orderctx.ListOrderPageQuery
	ListOrderPageQuery            = orderctx.ListOrderPageQuery
)

type OrderRoutingUsecase interface {
	routingctx.RoutingCommandUsecase
	routingctx.RoutingQueryUsecase

	// CreateOrder places an order once for each request id.
	CreateOrder(ctx context.Context, cmd CreateOrderCmd) (*routingctx.Order, error)
	GetOrder(ctx context.Context, storeID, orderID string) (*routingctx.Order, error)
	ListOrderPage(ctx context.Context, query ListOrderPageQuery) (collection.Page[routingctx.Order], error)
	ListRoutedOrderPage(
		ctx context.Context,
		query ListRoutedOrderPageQuery,
	) (collection.Page[routingctx.RoutedOrder], error)
	ListRoutedOrderActivities(
		ctx context.Context,
		query routingctx.RoutedOrderActivityFeedQuery,
	) (*routingctx.RoutedOrderActivityFeedPage, error)
	AdvanceRoutedOrder(ctx context.Context, cmd AdvanceRoutedOrderCmd) (*routingctx.RoutedOrder, error)
	OpenOrderException(ctx context.Context, cmd OpenOrderExceptionCmd) (*routingctx.RoutedOrder, error)
	UpdateOrderExceptionStatus(
		ctx context.Context,
		cmd UpdateOrderExceptionStatusCmd,
	) (*routingctx.RoutedOrder, error)
	UpdateOrderShipment(ctx context.Context, cmd UpdateOrderShipmentCmd) (*routingctx.RoutedOrder, error)
	UpdateOrderSettlement(ctx context.Context, cmd UpdateOrderSettlementCmd) (*routingctx.RoutedOrder, error)
	UpdateOrderIssueHandling(ctx context.Context, cmd UpdateOrderIssueHandlingCmd) (*routingctx.RoutedOrder, error)
	UpdateOrderQueueControl(ctx context.Context, cmd UpdateOrderQueueControlCmd) (*routingctx.RoutedOrder, error)
	BulkUpdateRoutedOrders(ctx context.Context, cmd BulkUpdateRoutedOrdersCmd) ([]routingctx.RoutedOrder, error)
}
