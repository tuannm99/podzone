package resolver

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	backofficeoperations "github.com/tuannm99/podzone/internal/backoffice/application/operations"
	operationsmocks "github.com/tuannm99/podzone/internal/backoffice/application/operations/mocks"
	"github.com/tuannm99/podzone/internal/backoffice/controller/graphql/generated/model"
	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	cataloginputmocks "github.com/tuannm99/podzone/internal/backoffice/domain/catalog/mocks"
	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/internal/backoffice/runtime/scope"
)

const testStoreID = "store-ops"

func TestBulkUpdateRoutedOrdersMapsPointersAndList(t *testing.T) {
	t.Parallel()

	sla := time.Date(2026, 5, 15, 18, 30, 0, 0, time.UTC)
	owner := "ops.lead"
	status := routingctx.RoutedOrderSettlementStatusPaid
	orderUC := operationsmocks.NewMockOrderRoutingUsecase(t)
	productUC := cataloginputmocks.NewMockProductUsecase(t)
	orderUC.EXPECT().
		BulkUpdateRoutedOrders(mock.Anything, mock.Anything).
		RunAndReturn(func(
			_ context.Context,
			cmd backofficeoperations.BulkUpdateRoutedOrdersCmd,
		) ([]routingctx.RoutedOrder, error) {
			require.Equal(t, []string{"ord-1", "ord-2"}, cmd.OrderIDs)
			require.NotNil(t, cmd.OperatorAssignee)
			require.Equal(t, owner, *cmd.OperatorAssignee)
			require.NotNil(t, cmd.ShipmentSlaDueAt)
			require.True(t, cmd.ShipmentSlaDueAt.Equal(sla))
			require.NotNil(t, cmd.SettlementStatus)
			require.Equal(t, status, *cmd.SettlementStatus)
			return []routingctx.RoutedOrder{
				{ID: "ord-1", OperatorAssignee: owner, ShipmentSlaDueAt: &sla, SettlementStatus: status},
				{ID: "ord-2", OperatorAssignee: owner, ShipmentSlaDueAt: &sla, SettlementStatus: status},
			}, nil
		}).
		Once()

	resolver := &mutationResolver{&Resolver{
		ProductUsecase:      productUC,
		OrderRoutingUsecase: orderUC,
	}}

	got, err := resolver.BulkUpdateRoutedOrders(storeScopedContext(), model.BulkUpdateRoutedOrdersInput{
		OrderIds:         []string{"ord-1", "ord-2"},
		OperatorAssignee: &owner,
		ShipmentSLADueAt: &sla,
		SettlementStatus: &status,
	})
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, "ord-1", got[0].ID)
	require.Equal(t, owner, got[0].OperatorAssignee)
	require.NotNil(t, got[0].ShipmentSLADueAt)
	require.True(t, got[0].ShipmentSLADueAt.Equal(sla))
	require.Equal(t, status, got[0].SettlementStatus)
}

func TestForceRerouteBlockedOrderMapsInputAndOutput(t *testing.T) {
	t.Parallel()

	orderUC := operationsmocks.NewMockOrderRoutingUsecase(t)
	productUC := cataloginputmocks.NewMockProductUsecase(t)
	orderUC.EXPECT().
		ForceRerouteBlockedOrder(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, cmd routingctx.ForceRerouteBlockedOrderCmd) (*routingctx.RoutedOrder, error) {
			require.Equal(t, routingctx.ForceRerouteBlockedOrderCmd{
				StoreID:          testStoreID,
				OrderID:          "ord-1",
				PreferredPartner: "Fulfill Fast",
			}, cmd)
			now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			return &routingctx.RoutedOrder{
				ID:                 "ord-1",
				ProductTitle:       "Poster",
				Partner:            "Fulfill Fast",
				Quantity:           1,
				Total:              usd(t, "$8.00"),
				CustomerName:       "Blocked Customer",
				Status:             routingctx.RoutedOrderStatusQueued,
				ShipmentStatus:     routingctx.RoutedOrderShipmentStatusAwaitingLabel,
				OperatorAssignee:   "unassigned",
				RoutingBlockCode:   "",
				RoutingBlockReason: "",
				FulfillmentCost:    usd(t, "$7.00"),
				ShippingCost:       usd(t, "$2.00"),
				RealizedMargin:     usd(t, "$-1.00"),
				SettlementStatus:   routingctx.RoutedOrderSettlementStatusPending,
				CreatedAt:          now,
				UpdatedAt:          now,
			}, nil
		}).
		Once()

	resolver := &mutationResolver{&Resolver{
		ProductUsecase:      productUC,
		OrderRoutingUsecase: orderUC,
	}}

	got, err := resolver.ForceRerouteBlockedOrder(storeScopedContext(), model.ForceRerouteBlockedOrderInput{
		OrderID:          "ord-1",
		PreferredPartner: "Fulfill Fast",
	})
	require.NoError(t, err)
	require.Equal(t, "ord-1", got.ID)
	require.Equal(t, "Fulfill Fast", got.Partner)
	require.Equal(t, routingctx.RoutedOrderStatusQueued, got.Status)
}

func TestUpdateOrderShipmentPropagatesUsecaseErrors(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("invalid shipment status")
	orderUC := operationsmocks.NewMockOrderRoutingUsecase(t)
	productUC := cataloginputmocks.NewMockProductUsecase(t)
	orderUC.EXPECT().
		UpdateOrderShipment(mock.Anything, mock.Anything).
		RunAndReturn(func(
			_ context.Context,
			cmd backofficeoperations.UpdateOrderShipmentCmd,
		) (*routingctx.RoutedOrder, error) {
			require.Equal(t, "ord-1", cmd.OrderID)
			require.Equal(t, "bad-status", cmd.ShipmentStatus)
			return nil, wantErr
		}).
		Once()

	resolver := &mutationResolver{&Resolver{
		ProductUsecase:      productUC,
		OrderRoutingUsecase: orderUC,
	}}

	got, err := resolver.UpdateOrderShipment(storeScopedContext(), model.UpdateOrderShipmentInput{
		OrderID:        "ord-1",
		ShipmentStatus: "bad-status",
		Carrier:        "DHL",
		TrackingNumber: "TRACK-1",
		TrackingURL:    "https://tracking.example/TRACK-1",
		Notes:          "bad input",
	})
	require.ErrorIs(t, err, wantErr)
	require.Nil(t, got)
}

func TestRoutedOrderActivitiesMapsQueryAndResponse(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, 5, 15, 0, 0, 0, 0, time.UTC)
	orderUC := operationsmocks.NewMockOrderRoutingUsecase(t)
	productUC := cataloginputmocks.NewMockProductUsecase(t)
	orderUC.EXPECT().
		ListRoutedOrderActivities(mock.Anything, mock.Anything).
		RunAndReturn(func(
			_ context.Context,
			query routingctx.RoutedOrderActivityFeedQuery,
		) (*routingctx.RoutedOrderActivityFeedPage, error) {
			require.Equal(t, "shipment_note", query.ActivityType)
			require.Equal(t, testStoreID, query.StoreID)
			require.Equal(t, "user:12", query.ActorContains)
			require.Equal(t, "ord-1", query.OrderID)
			require.Equal(t, "print partner a", query.Partner)
			require.Equal(t, "ops.lead", query.Assignee)
			require.NotNil(t, query.Since)
			require.True(t, query.Since.Equal(since))
			require.Equal(t, 25, query.Limit)
			require.Equal(t, "cursor-1", query.After)
			require.True(t, query.IncludeSystem)
			nextCursor := "cursor-2"
			return &routingctx.RoutedOrderActivityFeedPage{
				Entries: []routingctx.RoutedOrderActivityFeedEntry{
					{
						OrderID:          "ord-1",
						ProductTitle:     "Vintage Tee",
						Partner:          "Print Partner A",
						OperatorAssignee: "ops.lead",
						Activity: routingctx.RoutedOrderActivity{
							Type:      routingctx.RoutedOrderActivityTypeShipmentNote,
							Actor:     "user:12",
							Message:   "Handed off to carrier",
							Details:   []routingctx.RoutedOrderActivityDetail{{Key: "carrier", Value: "DHL"}},
							CreatedAt: since,
						},
					},
				},
				Total:      80,
				NextCursor: &nextCursor,
			}, nil
		}).
		Once()

	resolver := &queryResolver{&Resolver{
		ProductUsecase:      productUC,
		OrderRoutingUsecase: orderUC,
	}}

	got, err := resolver.RoutedOrderActivities(storeScopedContext(), &model.RoutedOrderActivityFeedInput{
		ActivityType:  ptrString("shipment_note"),
		ActorContains: ptrString("user:12"),
		OrderID:       ptrString("ord-1"),
		Partner:       ptrString("print partner a"),
		Assignee:      ptrString("ops.lead"),
		Since:         &since,
		Limit:         ptrInt(25),
		After:         ptrString("cursor-1"),
		IncludeSystem: ptrBool(true),
	})
	require.NoError(t, err)
	require.Len(t, got.Entries, 1)
	require.Equal(t, "ord-1", got.Entries[0].OrderID)
	require.Equal(t, "Print Partner A", got.Entries[0].Partner)
	require.Equal(t, "DHL", got.Entries[0].Activity.Details[0].Value)
	require.Equal(t, 80, got.Total)
	require.NotNil(t, got.NextCursor)
	require.Equal(t, "cursor-2", *got.NextCursor)
}

func TestRoutedOrderRecommendationMapsQueryAndResponse(t *testing.T) {
	t.Parallel()

	orderUC := operationsmocks.NewMockOrderRoutingUsecase(t)
	productUC := cataloginputmocks.NewMockProductUsecase(t)
	orderUC.EXPECT().
		RecommendRoutedOrderPartner(mock.Anything, mock.Anything).
		RunAndReturn(func(
			_ context.Context,
			query routingctx.RecommendRoutedOrderPartnerQuery,
		) (*routingctx.RoutedOrderRecommendation, error) {
			require.Equal(t, routingctx.RecommendRoutedOrderPartnerQuery{
				StoreID: testStoreID,
				Lines:   []orderctx.OrderedVariant{{VariantID: "var-1", Quantity: 1}, {VariantID: "var-2", Quantity: 2}},
				Country: "US",
			}, query)
			return &routingctx.RoutedOrderRecommendation{
				ProductTitle:      "Vintage Tee",
				ProductType:       "tshirt",
				ShipRegion:        "us",
				SelectedPartner:   "Fulfill Fast",
				BlockedReasonCode: "",
				BlockedReason:     "",
				Summary:           "Preferred partner selected.",
				Parts:             []routingctx.RoutingPart{{Lines: []int{1}, BlockCode: "unsupported_product"}},
				Options: []routingctx.RoutingPartnerOption{
					{
						Partner: routingctx.PartnerRoutingProfile{
							ID:                    "prt-2",
							Code:                  "fulfill-fast",
							Name:                  "Fulfill Fast",
							PartnerType:           "fulfillment",
							Status:                "active",
							SupportedProductTypes: []string{"poster", "tshirt"},
							SupportedRegions:      []string{"us", "uk"},
							SLADays:               2,
							RoutingPriority:       90,
						},
						Eligible: true,
						Reason:   "preferred partner matched the routing request",
					},
				},
			}, nil
		}).
		Once()

	resolver := &queryResolver{&Resolver{
		ProductUsecase:      productUC,
		OrderRoutingUsecase: orderUC,
	}}

	got, err := resolver.RoutedOrderRecommendation(storeScopedContext(), model.RoutedOrderRecommendationInput{
		Lines:   []*model.OrderLineInput{{VariantID: "var-1", Quantity: 1}, {VariantID: "var-2", Quantity: 2}},
		Country: "US",
	})
	require.NoError(t, err)
	require.Equal(t, "Fulfill Fast", got.SelectedPartner)
	require.Equal(t, []string{"var-2"}, got.Parts[0].VariantIds)
	require.Empty(t, got.Parts[0].Partner)
	require.Nil(t, got.Parts[0].Margin)
	require.Empty(t, got.BlockedReasonCode)
	require.Len(t, got.Options, 1)
	require.Equal(t, "Fulfill Fast", got.Options[0].Partner.Name)
	require.Equal(t, 90, got.Options[0].Partner.RoutingPriority)
}

func TestCreateProductMapsUnknownAmountsAndStatus(t *testing.T) {
	t.Parallel()

	productUC := cataloginputmocks.NewMockProductUsecase(t)
	productUC.EXPECT().
		CreateProduct(mock.Anything, testStoreID, catalogctx.ProductContent{
			Title:       "Mug",
			ProductType: "mug",
			Currency:    "USD",
			Variants:    []catalogctx.VariantContent{{SKU: "MUG", RetailPrice: "12.5"}},
		}).
		Return(&catalogctx.Product{
			ID:       "product-1",
			Version:  1,
			Status:   catalogctx.ProductStatusDraft,
			Variants: []catalogctx.Variant{{ID: "var-1", RetailPrice: usd(t, "12.50")}},
		}, nil).
		Once()

	got, err := (&mutationResolver{&Resolver{ProductUsecase: productUC}}).CreateProduct(
		storeScopedContext(),
		model.ProductInput{
			Title:       "Mug",
			ProductType: "mug",
			Currency:    "USD",
			Variants:    []*model.ProductVariantInput{{Sku: "MUG", RetailPrice: ptrString("12.5")}},
		},
	)
	require.NoError(t, err)
	require.Equal(t, model.ProductStatusDraft, got.Status)
	require.Nil(t, got.PreferredPartnerID)
	require.Nil(t, got.Variants[0].BaseCost)
	require.Equal(t, &model.Money{Amount: "12.50", Currency: "USD"}, got.Variants[0].RetailPrice)
}

func TestOrderMapsHiddenContactAndUnknownMargin(t *testing.T) {
	t.Parallel()

	order := routingctx.Order{
		CustomerOrder: orderctx.CustomerOrder{
			ID:              "order-1",
			Buyer:           orderctx.Buyer{Name: "Alex", Email: "alex@example.com"},
			Address:         orderctx.Address{Line1: "1 Main St", City: "Austin", Country: "US"},
			Currency:        "USD",
			ShippingCharged: usd(t, "5"),
			Discount:        usd(t, "0"),
			Tax:             usd(t, "0"),
			Lines:           []orderctx.Line{{ID: "l1", Quantity: 2, UnitPrice: usd(t, "20"), Discount: usd(t, "0")}},
		},
		FulfillmentOrders: []routingctx.RoutedOrder{{Status: routingctx.RoutedOrderStatusQueued}},
	}
	orderUC := operationsmocks.NewMockOrderRoutingUsecase(t)
	hidden := order.WithoutContact()
	orderUC.EXPECT().GetOrder(mock.Anything, testStoreID, "order-1").Return(&hidden, nil).Once()
	orderUC.EXPECT().GetOrder(mock.Anything, testStoreID, "order-1").Return(&order, nil).Once()
	query := &queryResolver{&Resolver{OrderRoutingUsecase: orderUC}}

	got, err := query.Order(storeScopedContext(), "order-1")
	require.NoError(t, err)
	require.False(t, got.ContactVisible)
	require.Nil(t, got.Email)
	require.Nil(t, got.ShippingAddress)
	require.Equal(t, "Alex", got.CustomerName)
	require.Equal(t, "US", got.Country)
	require.Equal(t, "45.00", got.Total.Amount)
	require.Nil(t, got.Margin)

	got, err = query.Order(storeScopedContext(), "order-1")
	require.NoError(t, err)
	require.True(t, got.ContactVisible)
	require.Equal(t, "Austin", got.ShippingAddress.City)
}

func usd(t *testing.T, raw string) shared.Money {
	t.Helper()
	money, err := shared.ParseMoney(raw, shared.CurrencyUSD)
	require.NoError(t, err)
	return money
}

func ptrString(value string) *string { return &value }
func ptrInt(value int) *int          { return &value }
func ptrBool(value bool) *bool       { return &value }

func storeScopedContext() context.Context {
	return scope.WithStoreContext(context.Background(), scope.StoreContext{StoreID: testStoreID})
}
