package operations_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/backoffice/application/operations"
	catalogmocks "github.com/tuannm99/podzone/internal/backoffice/domain/catalog/mocks"
	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	routingmocks "github.com/tuannm99/podzone/internal/backoffice/domain/routing/mocks"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
)

func TestCreateOrderGivesAllLinesToOnePartner(t *testing.T) {
	t.Parallel()

	interactor, state := newOrderRoutingTestInteractor(t,
		product(t, "tee", "t-shirt", "8", "20"),
		product(t, "poster", "poster", "3", "15"),
	)
	cmd := orderCmd(
		orderctx.OrderedVariant{VariantID: "tee-v", Quantity: 2},
		orderctx.OrderedVariant{VariantID: "poster-v", Quantity: 1},
	)
	cmd.Discount = "5.50"
	cmd.ShippingCharged = "6"
	cmd.Tax = "4"

	order, err := interactor.CreateOrder(testTenantRoutingContext(), cmd)
	require.NoError(t, err)
	require.Equal(t, routingctx.OrderStatusQueued, order.Status())
	require.Equal(t, "$55.00", order.Subtotal().Format())
	require.Equal(t, "$59.50", order.Total().Format())
	require.Equal(t, "$4.00", order.Lines[0].Discount.Format())
	require.Equal(t, "$1.50", order.Lines[1].Discount.Format())
	require.Equal(t, "Black", order.Lines[0].Color)

	require.Len(t, order.FulfillmentOrders, 1)
	part := order.FulfillmentOrders[0]
	require.Equal(t, "Fulfill Fast", part.Partner)
	require.Equal(t, "prt-2", part.PartnerID)
	require.Equal(t, "Product tee + 1 more", part.ProductTitle)
	require.Equal(t, 3, part.Quantity)
	require.Equal(t, order.ID, part.CustomerOrderID)
	require.Equal(t, "US", part.Country)
	require.Equal(t, "$49.50", part.Total.Format())
	require.Equal(t, "$19.00", part.BaseCostSnapshot.Format())
	require.Equal(t, "$21.00", part.FulfillmentCost.Format())
	require.Equal(t, "$2.00", part.ShippingCost.Format(), "shipping counts once")
	require.Equal(t, "$26.50", part.RealizedMargin.Format())
	require.Equal(t, "$32.50", order.Margin().Format(), "tax is not revenue")
	require.Equal(t, RoutedOrderShipmentStatusAwaitingLabel, part.ShipmentStatus)
	require.Equal(t, RoutedOrderSettlementStatusPending, part.SettlementStatus)
	require.Len(t, part.ActivityLog, 2)
	for _, line := range order.Lines {
		require.Equal(t, part.ID, line.RoutedOrderID)
	}
	require.Equal(t, map[string]int64{"tee": 4, "poster": 4}, state.productVersions)

	for _, activity := range part.ActivityLog {
		for _, detail := range activity.Details {
			require.NotContains(t, detail.Value, "alex@example.com")
			require.NotContains(t, detail.Value, "Main St")
		}
	}
}

func TestCreateOrderSplitsBetweenPartnersAndBlocksOnlyWhatNobodyMakes(t *testing.T) {
	t.Parallel()

	interactor, _ := newOrderRoutingTestInteractor(t,
		product(t, "hoodie", "hoodie", "15", "45"),
		product(t, "mug", "mug", "4", "12"),
		product(t, "poster", "poster", "3", "15"),
		product(t, "tote", "tote", "5", "25"),
	)
	order, err := interactor.CreateOrder(testTenantRoutingContext(), orderCmd(
		orderctx.OrderedVariant{VariantID: "hoodie-v", Quantity: 1},
		orderctx.OrderedVariant{VariantID: "mug-v", Quantity: 1},
		orderctx.OrderedVariant{VariantID: "poster-v", Quantity: 1},
		orderctx.OrderedVariant{VariantID: "tote-v", Quantity: 1},
	))
	require.NoError(t, err)
	require.Len(t, order.FulfillmentOrders, 3)

	first, second, blocked := order.FulfillmentOrders[0], order.FulfillmentOrders[1], order.FulfillmentOrders[2]
	require.Equal(t, "Print Partner A", first.Partner)
	require.Len(t, first.Lines, 2)
	require.Equal(t, "$48.00", first.RealizedMargin.Format(), "70 - 2*9 - one shipment of 4")
	require.Equal(t, "Fulfill Fast", second.Partner)
	require.Equal(t, RoutedOrderStatusQueued, second.Status)

	require.Equal(t, RoutedOrderStatusRoutingBlocked, blocked.Status)
	require.Equal(t, routingctx.BlockCodeUnsupportedProduct, blocked.RoutingBlockCode)
	require.NotEmpty(t, blocked.RoutingBlockReason)
	require.Empty(t, blocked.Partner)
	require.Equal(t, "MUG", blocked.Lines[0].SKU)
	require.False(t, blocked.RealizedMargin.IsKnown())
	require.Equal(t, routingctx.OrderStatusNeedsAttention, order.Status())
	require.False(t, order.Margin().IsKnown())
}

func TestCreateOrderInAnotherCurrencyHasUnknownMargin(t *testing.T) {
	t.Parallel()

	tee := product(t, "tee", "t-shirt", "8", "20")
	tee.Currency = "VND"
	price, err := shared.ParseAmount("250000", "VND")
	require.NoError(t, err)
	tee.Variants[0].RetailPrice = price
	tee.Variants[0].BaseCost = shared.Money{}
	interactor, _ := newOrderRoutingTestInteractor(t, tee)

	order, err := interactor.CreateOrder(
		testTenantRoutingContext(),
		orderCmd(orderctx.OrderedVariant{VariantID: "tee-v", Quantity: 1}),
	)
	require.NoError(t, err)
	part := order.FulfillmentOrders[0]
	require.Equal(t, "250000 VND", part.Total.Format())
	require.Equal(t, RoutedOrderStatusQueued, part.Status)
	require.False(t, part.FulfillmentCost.IsKnown())
	require.False(t, order.Margin().IsKnown())
}

func TestCreateOrderRepeatedRequest(t *testing.T) {
	t.Parallel()

	interactor, state := newOrderRoutingTestInteractor(t, product(t, "tee", "t-shirt", "8", "20"))
	ctx := testTenantRoutingContext()
	cmd := orderCmd(orderctx.OrderedVariant{VariantID: "tee-v", Quantity: 1})
	cmd.ShippingCharged = "5"
	first, err := interactor.CreateOrder(ctx, cmd)
	require.NoError(t, err)

	cmd.ShippingCharged = " 5.00"
	cmd.Buyer.Name = " Alex POD "
	again, err := interactor.CreateOrder(ctx, cmd)
	require.NoError(t, err)
	require.Equal(t, first.ID, again.ID)
	require.Len(t, state.customerOrders, 1)

	cmd.Lines[0].Quantity = 2
	_, err = interactor.CreateOrder(ctx, cmd)
	require.ErrorIs(t, err, routingctx.ErrRequestIDReused)
}

func TestCreateOrderLosesRaceForRequestID(t *testing.T) {
	t.Parallel()

	interactor, state := newOrderRoutingTestInteractor(t, product(t, "tee", "t-shirt", "8", "20"))
	ctx := testTenantRoutingContext()
	cmd := orderCmd(orderctx.OrderedVariant{VariantID: "tee-v", Quantity: 1})
	state.beforeCreate = func() {
		state.beforeCreate = nil
		_, err := interactor.CreateOrder(ctx, cmd)
		require.NoError(t, err)
	}

	order, err := interactor.CreateOrder(ctx, cmd)
	require.NoError(t, err)
	require.Len(t, state.customerOrders, 1)
	require.Equal(t, state.customerOrders[0].ID, order.ID)
}

func TestCreateOrderRefusesVariantsThatCannotBeOrdered(t *testing.T) {
	t.Parallel()

	draft := product(t, "draft", "t-shirt", "8", "20")
	draft.Status = "draft"
	archived := product(t, "old", "t-shirt", "8", "20")
	archived.Variants[0].Status = "archived"
	euro := product(t, "euro", "t-shirt", "8", "20")
	euro.Currency = "EUR"
	euro.Variants[0].RetailPrice = shared.ZeroMoney("EUR")
	interactor, state := newOrderRoutingTestInteractor(
		t, draft, archived, euro, product(t, "tee", "t-shirt", "8", "20"),
	)

	for _, tt := range []struct {
		variants []string
		target   any
	}{
		{[]string{"draft-v"}, new(*shared.PreconditionError)},
		{[]string{"old-v"}, new(*shared.PreconditionError)},
		{[]string{"missing"}, new(*shared.NotFoundError)},
		{[]string{"tee-v", "euro-v"}, new(*shared.FieldError)},
		{[]string{"tee-v", "tee-v"}, new(*shared.FieldError)},
		{nil, new(*shared.FieldError)},
	} {
		cmd := orderCmd()
		for _, id := range tt.variants {
			cmd.Lines = append(cmd.Lines, orderctx.OrderedVariant{VariantID: id, Quantity: 1})
		}
		_, err := interactor.CreateOrder(testTenantRoutingContext(), cmd)
		require.ErrorAs(t, err, tt.target, "%v", tt.variants)
	}
	require.Empty(t, state.customerOrders)
}

func TestReadersWithoutUpdatePermissionGetNoContact(t *testing.T) {
	t.Parallel()

	order := routingctx.Order{CustomerOrder: orderctx.CustomerOrder{
		ID:      "order-1",
		Buyer:   orderctx.Buyer{Name: "Alex", Email: "alex@example.com", Phone: "555"},
		Address: orderctx.Address{Line1: "1 Main St", City: "Austin", Country: "US"},
	}}
	orders := routingmocks.NewMockCustomerOrderRepository(t)
	orders.EXPECT().GetOrder(mock.Anything, testRoutingStoreID, "order-1").
		RunAndReturn(func(_ context.Context, _ string, _ string) (*routingctx.Order, error) {
			found := order
			return &found, nil
		})
	orders.EXPECT().ListOrderPage(mock.Anything, testRoutingStoreID, mock.Anything).
		RunAndReturn(func(_ context.Context, _ string, query collection.Query) (collection.Page[routingctx.Order], error) {
			return collection.NewPage([]routingctx.Order{order}, 1, query), nil
		})
	access := routingmocks.NewMockBuyerContactAccess(t)
	placement := operations.NewPlacementInteractor(
		orders,
		catalogmocks.NewMockProductRepository(t),
		routingmocks.NewMockPartnerDirectory(t),
		access,
		nil,
		ddd.NewUUIDGenerator(),
		ddd.NewFixedClock(time.Now()),
	)

	access.EXPECT().CanSeeBuyerContact(mock.Anything, testRoutingStoreID).Return(false, nil).Twice()
	got, err := placement.GetOrder(testRoutingContext(), "", "order-1")
	require.NoError(t, err)
	page, err := placement.ListOrderPage(testRoutingContext(), operations.ListOrderPageQuery{})
	require.NoError(t, err)
	for _, hidden := range []routingctx.Order{*got, page.Items[0]} {
		require.True(t, hidden.ContactHidden)
		require.Equal(t, orderctx.Buyer{Name: "Alex"}, hidden.Buyer)
		require.Equal(t, orderctx.Address{Country: "US"}, hidden.Address)
	}

	access.EXPECT().CanSeeBuyerContact(mock.Anything, testRoutingStoreID).Return(true, nil).Once()
	got, err = placement.GetOrder(testRoutingContext(), "", "order-1")
	require.NoError(t, err)
	require.Equal(t, "Austin", got.Address.City)

	access.EXPECT().CanSeeBuyerContact(mock.Anything, testRoutingStoreID).Return(false, errors.New("iam down")).Once()
	_, err = placement.GetOrder(testRoutingContext(), "", "order-1")
	require.Error(t, err)
}
