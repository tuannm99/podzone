package operations_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
)

func TestForceRerouteBlockedOrderClearsBlockAndQueuesOrder(t *testing.T) {
	t.Parallel()

	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:           "ord-blocked-reroute",
		ProductTitle: "Poster",
		Quantity:     1,
		Lines: []orderctx.Line{{
			Quantity:     1,
			ProductType:  "poster",
			UnitPrice:    usd(t, "8"),
			UnitBaseCost: usd(t, "8"),
			Discount:     usd(t, "0"),
		}},
		Total:              usd(t, "$8.00"),
		CustomerName:       "Blocked Customer",
		Status:             RoutedOrderStatusRoutingBlocked,
		ShipmentStatus:     RoutedOrderShipmentStatusAwaitingLabel,
		OperatorAssignee:   "unassigned",
		RoutingBlockCode:   "negative_margin",
		RoutingBlockReason: "all eligible partners have negative expected margin",
		BaseCostSnapshot:   usd(t, "$8.00"),
		IssueCost:          usd(t, "$0.00"),
		IssueResolution:    RoutedOrderIssueResolutionMonitor,
		SettlementStatus:   RoutedOrderSettlementStatusPending,
		Timeline:           []string{"created", "Routing blocked: all eligible partners have negative expected margin"},
		ActivityLog: []RoutedOrderActivity{
			{
				Type:      RoutedOrderActivityTypeSystem,
				Actor:     "system",
				Message:   "Order created for Poster",
				CreatedAt: time.Date(2026, 5, 15, 8, 0, 0, 0, time.UTC),
				Details: []RoutedOrderActivityDetail{
					{Key: "product_type", Value: "poster"},
					{Key: "ship_region", Value: "us"},
				},
			},
		},
	})

	ctx := testTenantRoutingContext()
	order, err := interactor.ForceRerouteBlockedOrder(ctx, ForceRerouteBlockedOrderCmd{
		OrderID:          "ord-blocked-reroute",
		PreferredPartner: "Fulfill Fast",
	})
	require.NoError(t, err)
	require.Equal(t, RoutedOrderStatusQueued, order.Status)
	require.Equal(t, "Fulfill Fast", order.Partner)
	require.Empty(t, order.RoutingBlockCode)
	require.Empty(t, order.RoutingBlockReason)
	require.Equal(t, "$7.00", order.FulfillmentCost.Format())
	require.Equal(t, "$2.00", order.ShippingCost.Format())
	require.Equal(t, "$-1.00", order.RealizedMargin.Format())
	require.Contains(t, order.Timeline[len(order.Timeline)-1], "Routing unblocked")
	lastActivity := order.ActivityLog[len(order.ActivityLog)-1]
	require.True(t, hasActivityDetail(lastActivity.Details, "manual_reroute", "true"))
	require.True(t, hasActivityDetail(lastActivity.Details, "partner", "Fulfill Fast"))
	require.True(t, hasActivityDetail(lastActivity.Details, "previous_routing_block_code", "negative_margin"))
	require.True(t, hasActivityDetail(
		lastActivity.Details,
		"previous_routing_block_reason",
		"all eligible partners have negative expected margin",
	))
}

func TestForceRerouteBlockedOrderRefusesPartnerThatCannotMakeTheLines(t *testing.T) {
	t.Parallel()

	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:               "ord-blocked",
		Status:           RoutedOrderStatusRoutingBlocked,
		RoutingBlockCode: "unsupported_product",
		Country:          "US",
		Lines:            []orderctx.Line{{Quantity: 1, ProductType: "mug", UnitPrice: usd(t, "8")}},
	})

	for partner, want := range map[string]any{
		"Fulfill Fast": new(*shared.PreconditionError),
		"nobody":       new(*shared.FieldError),
	} {
		_, err := interactor.ForceRerouteBlockedOrder(testTenantRoutingContext(), ForceRerouteBlockedOrderCmd{
			OrderID:          "ord-blocked",
			PreferredPartner: partner,
		})
		require.ErrorAs(t, err, want)
	}
	require.Equal(t, RoutedOrderStatusRoutingBlocked, orders.orders["ord-blocked"].Status)
}

func TestUpdateOrderSettlementRecalculatesMarginIncludingIssueCost(t *testing.T) {
	t.Parallel()

	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:               "ord-1",
		Total:            usd(t, "$40.00"),
		FulfillmentCost:  usd(t, "$10.00"),
		ShippingCost:     usd(t, "$4.00"),
		IssueCost:        usd(t, "$3.00"),
		SettlementStatus: RoutedOrderSettlementStatusPending,
		Timeline:         []string{"created"},
	})

	order, err := interactor.UpdateOrderSettlement(testRoutingContext(), UpdateOrderSettlementCmd{
		OrderID:          "ord-1",
		FulfillmentCost:  "$12.00",
		ShippingCost:     "$5.50",
		SettlementStatus: RoutedOrderSettlementStatusReconciled,
		Notes:            "Supplier invoice matched",
	})
	require.NoError(t, err)
	require.Equal(t, "$12.00", order.FulfillmentCost.Format())
	require.Equal(t, "$5.50", order.ShippingCost.Format())
	require.Equal(t, "$19.50", order.RealizedMargin.Format())
	require.Equal(t, RoutedOrderSettlementStatusReconciled, order.SettlementStatus)
	require.Equal(t, "Supplier invoice matched", order.SettlementNotes)
	require.Contains(t, order.Timeline[len(order.Timeline)-1], "Settlement")
	got := order.ActivityLog[len(order.ActivityLog)-1]
	require.Equal(t, RoutedOrderActivityTypeSettlementNote, got.Type)
	require.Equal(t, "Supplier invoice matched", got.Message)
	require.Equal(t, "system", got.Actor)
	require.True(
		t,
		hasActivityDetail(got.Details, "settlement_status", RoutedOrderSettlementStatusReconciled),
	)
}

func TestUpdateOrderIssueHandlingRequiresActiveIssue(t *testing.T) {
	t.Parallel()

	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:               "ord-no-issue",
		Total:            usd(t, "$40.00"),
		FulfillmentCost:  usd(t, "$10.00"),
		ShippingCost:     usd(t, "$5.00"),
		IssueCost:        usd(t, "$0.00"),
		ShipmentStatus:   RoutedOrderShipmentStatusAwaitingLabel,
		SettlementStatus: RoutedOrderSettlementStatusPending,
	})

	_, err := interactor.UpdateOrderIssueHandling(testRoutingContext(), UpdateOrderIssueHandlingCmd{
		OrderID:         "ord-no-issue",
		IssueCost:       "$6.00",
		IssueResolution: RoutedOrderIssueResolutionReprint,
		Notes:           "Needs reprint",
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "active exception or delivery issue")
}

func TestUpdateOrderIssueHandlingRecalculatesMargin(t *testing.T) {
	t.Parallel()

	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:               "ord-issue",
		Total:            usd(t, "$40.00"),
		FulfillmentCost:  usd(t, "$10.00"),
		ShippingCost:     usd(t, "$5.00"),
		IssueCost:        usd(t, "$0.00"),
		ExceptionType:    "reprint_request",
		ExceptionStatus:  RoutedOrderExceptionStatusOpen,
		ShipmentStatus:   RoutedOrderShipmentStatusAwaitingLabel,
		SettlementStatus: RoutedOrderSettlementStatusPending,
		Timeline:         []string{"created"},
	})

	order, err := interactor.UpdateOrderIssueHandling(
		testRoutingContext(),
		UpdateOrderIssueHandlingCmd{
			OrderID:         "ord-issue",
			IssueCost:       "$6.00",
			IssueResolution: RoutedOrderIssueResolutionReprint,
			Notes:           "Reprint approved",
		},
	)
	require.NoError(t, err)
	require.Equal(t, "$6.00", order.IssueCost.Format())
	require.Equal(t, RoutedOrderIssueResolutionReprint, order.IssueResolution)
	require.Equal(t, "$19.00", order.RealizedMargin.Format())
	require.Contains(t, order.Timeline[len(order.Timeline)-1], "Issue handling")
	got := order.ActivityLog[len(order.ActivityLog)-1]
	require.Equal(t, RoutedOrderActivityTypeIssueNote, got.Type)
	require.Equal(t, "Reprint approved", got.Message)
	require.Equal(t, "system", got.Actor)
	require.True(t, hasActivityDetail(got.Details, "issue_resolution", RoutedOrderIssueResolutionReprint))
}

func TestUpdateOrderQueueControlNormalizesAssigneeAndPersistsSLA(t *testing.T) {
	t.Parallel()

	shipmentSLA := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	issueSLA := shipmentSLA.Add(4 * time.Hour)
	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:       "ord-queue",
		Timeline: []string{"created"},
	})

	order, err := interactor.UpdateOrderQueueControl(testRoutingContext(), UpdateOrderQueueControlCmd{
		OrderID:          "ord-queue",
		OperatorAssignee: "  ",
		ShipmentSlaDueAt: &shipmentSLA,
		IssueSlaDueAt:    &issueSLA,
	})
	require.NoError(t, err)
	require.Equal(t, "unassigned", order.OperatorAssignee)
	require.NotNil(t, order.ShipmentSlaDueAt)
	require.True(t, order.ShipmentSlaDueAt.Equal(shipmentSLA))
	require.NotNil(t, order.IssueSlaDueAt)
	require.True(t, order.IssueSlaDueAt.Equal(issueSLA))
	require.Contains(t, order.Timeline[len(order.Timeline)-1], "Queue ownership updated")
}

func TestBulkUpdateRoutedOrdersUpdatesSelectedOrders(t *testing.T) {
	t.Parallel()

	shipmentSLA := time.Date(2026, 5, 15, 18, 30, 0, 0, time.UTC)
	assignee := "ops.lead"
	settlementStatus := RoutedOrderSettlementStatusPaid
	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:               "ord-1",
		OperatorAssignee: "unassigned",
		SettlementStatus: RoutedOrderSettlementStatusPending,
		Timeline:         []string{"created"},
	})
	orders.mustSeed(RoutedOrder{
		ID:               "ord-2",
		OperatorAssignee: "unassigned",
		SettlementStatus: RoutedOrderSettlementStatusPending,
		Timeline:         []string{"created"},
	})

	updated, err := interactor.BulkUpdateRoutedOrders(testRoutingContext(), BulkUpdateRoutedOrdersCmd{
		OrderIDs:         []string{"ord-1", " ord-2 "},
		OperatorAssignee: &assignee,
		ShipmentSlaDueAt: &shipmentSLA,
		SettlementStatus: &settlementStatus,
	})
	require.NoError(t, err)
	require.Len(t, updated, 2)
	for _, order := range updated {
		require.Equal(t, "ops.lead", order.OperatorAssignee)
		require.NotNil(t, order.ShipmentSlaDueAt)
		require.True(t, order.ShipmentSlaDueAt.Equal(shipmentSLA))
		require.Equal(t, RoutedOrderSettlementStatusPaid, order.SettlementStatus)
		require.Contains(t, order.Timeline[len(order.Timeline)-1], "Bulk queue update applied")
	}
}

func TestListRoutedOrderActivitiesFiltersAndSorts(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:               "ord-1",
		ProductTitle:     "Vintage Tee",
		OperatorAssignee: "ops.lead",
		ActivityLog: []RoutedOrderActivity{
			{
				Type:      RoutedOrderActivityTypeSystem,
				Actor:     "system",
				Message:   "Queued",
				CreatedAt: now.Add(-2 * time.Hour),
			},
			{
				Type:      RoutedOrderActivityTypeShipmentNote,
				Actor:     "user:12",
				Message:   "Carrier assigned",
				CreatedAt: now.Add(-1 * time.Hour),
			},
		},
	})
	orders.mustSeed(RoutedOrder{
		ID:               "ord-2",
		ProductTitle:     "Poster",
		OperatorAssignee: "ops.a",
		ActivityLog: []RoutedOrderActivity{
			{
				Type:      RoutedOrderActivityTypeShipmentNote,
				Actor:     "user:15",
				Message:   "Packed",
				CreatedAt: now.Add(-30 * time.Minute),
			},
		},
	})

	firstPage, err := interactor.ListRoutedOrderActivities(
		testRoutingContext(),
		RoutedOrderActivityFeedQuery{
			ActivityType:  RoutedOrderActivityTypeShipmentNote,
			ActorContains: "user:",
			Since:         ptrTime(now.Add(-90 * time.Minute)),
			Limit:         1,
			IncludeSystem: false,
		},
	)
	require.NoError(t, err)
	require.Equal(t, 2, firstPage.Total)
	require.Len(t, firstPage.Entries, 1)
	require.Equal(t, "ord-2", firstPage.Entries[0].OrderID)
	require.NotNil(t, firstPage.NextCursor)
	require.NotEmpty(t, *firstPage.NextCursor)

	secondPage, err := interactor.ListRoutedOrderActivities(
		testRoutingContext(),
		RoutedOrderActivityFeedQuery{
			ActivityType:  RoutedOrderActivityTypeShipmentNote,
			ActorContains: "user:",
			Since:         ptrTime(now.Add(-90 * time.Minute)),
			Limit:         1,
			After:         *firstPage.NextCursor,
			IncludeSystem: false,
		},
	)
	require.NoError(t, err)
	require.Len(t, secondPage.Entries, 1)
	require.Equal(t, "ord-1", secondPage.Entries[0].OrderID)
	require.Nil(t, secondPage.NextCursor)
}

func TestAdvanceRoutedOrderBlocksWhenExceptionActive(t *testing.T) {
	t.Parallel()

	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:              "ord-blocked",
		Status:          RoutedOrderStatusQueued,
		ExceptionType:   "partner_delay",
		ExceptionStatus: RoutedOrderExceptionStatusOpen,
	})

	_, err := interactor.AdvanceRoutedOrder(testRoutingContext(), AdvanceRoutedOrderCmd{
		StoreID: testRoutingStoreID, OrderID: "ord-blocked",
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "resolve the active exception")
}

func TestAdvanceRoutedOrderBlocksWhenRoutingBlocked(t *testing.T) {
	t.Parallel()

	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:                 "ord-routing-blocked",
		Status:             RoutedOrderStatusRoutingBlocked,
		RoutingBlockCode:   "negative_margin",
		RoutingBlockReason: "all eligible partners have negative expected margin",
	})

	_, err := interactor.AdvanceRoutedOrder(testRoutingContext(), AdvanceRoutedOrderCmd{
		StoreID: testRoutingStoreID, OrderID: "ord-routing-blocked",
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "resolve the routing block")
}

func TestAdvanceRoutedOrderTransitionsQueuedToProduction(t *testing.T) {
	t.Parallel()

	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:       "ord-advance",
		Status:   RoutedOrderStatusQueued,
		Partner:  "Print Partner A",
		Timeline: []string{"created"},
	})

	order, err := interactor.AdvanceRoutedOrder(testRoutingContext(), AdvanceRoutedOrderCmd{
		StoreID: testRoutingStoreID, OrderID: "ord-advance",
	})
	require.NoError(t, err)
	require.Equal(t, RoutedOrderStatusInProduction, order.Status)
	require.Contains(t, order.Timeline[len(order.Timeline)-1], "POD production")
}

func TestOpenAndResolveOrderException(t *testing.T) {
	t.Parallel()

	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:       "ord-exception",
		Timeline: []string{"created"},
	})

	opened, err := interactor.OpenOrderException(testRoutingContext(), OpenOrderExceptionCmd{
		OrderID:       "ord-exception",
		ExceptionType: "reprint_request",
	})
	require.NoError(t, err)
	require.Equal(t, "reprint_request", opened.ExceptionType)
	require.Equal(t, RoutedOrderExceptionStatusOpen, opened.ExceptionStatus)
	require.Contains(t, opened.Timeline[len(opened.Timeline)-1], "Exception opened")

	resolved, err := interactor.UpdateOrderExceptionStatus(
		testRoutingContext(),
		UpdateOrderExceptionStatusCmd{
			OrderID: "ord-exception",
			Status:  RoutedOrderExceptionStatusResolved,
		},
	)
	require.NoError(t, err)
	require.Equal(t, RoutedOrderExceptionStatusResolved, resolved.ExceptionStatus)
	require.Contains(t, resolved.Timeline[len(resolved.Timeline)-1], "Exception resolved")
}

func TestUpdateOrderShipmentMarksInTransitAndAppendsTracking(t *testing.T) {
	t.Parallel()

	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:             "ord-ship",
		Status:         RoutedOrderStatusQueued,
		ShipmentStatus: RoutedOrderShipmentStatusAwaitingLabel,
		Partner:        "Print Partner A",
		Timeline:       []string{"created"},
	})

	order, err := interactor.UpdateOrderShipment(testRoutingContext(), UpdateOrderShipmentCmd{
		OrderID:        "ord-ship",
		ShipmentStatus: RoutedOrderShipmentStatusInTransit,
		Carrier:        "DHL",
		TrackingNumber: "TRACK-123",
		TrackingURL:    "https://tracking.example/TRACK-123",
		Notes:          "Handed off to carrier",
	})
	require.NoError(t, err)
	require.Equal(t, RoutedOrderStatusShipped, order.Status)
	require.NotNil(t, order.ShippedAt)
	require.Nil(t, order.DeliveredAt)
	require.Equal(t, "DHL", order.ShipmentCarrier)
	require.Contains(t, order.Timeline[len(order.Timeline)-1], "in transit via DHL")
	got := order.ActivityLog[len(order.ActivityLog)-1]
	require.Equal(t, RoutedOrderActivityTypeShipmentNote, got.Type)
	require.Equal(t, "Handed off to carrier", got.Message)
	require.Equal(t, "system", got.Actor)
	require.True(t, hasActivityDetail(got.Details, "shipment_status", RoutedOrderShipmentStatusInTransit))
}

func TestUpdateOrderShipmentMarksDelivered(t *testing.T) {
	t.Parallel()

	shippedAt := time.Date(2026, 5, 15, 8, 0, 0, 0, time.UTC)
	interactor, orders := newOrderRoutingTestInteractor(t)
	orders.mustSeed(RoutedOrder{
		ID:              "ord-delivered",
		Status:          RoutedOrderStatusShipped,
		Partner:         "Print Partner A",
		ShipmentStatus:  RoutedOrderShipmentStatusInTransit,
		ShipmentCarrier: "DHL",
		ShippedAt:       &shippedAt,
		Timeline:        []string{"created"},
	})

	order, err := interactor.UpdateOrderShipment(testRoutingContext(), UpdateOrderShipmentCmd{
		OrderID:        "ord-delivered",
		ShipmentStatus: RoutedOrderShipmentStatusDelivered,
		Carrier:        "DHL",
		Notes:          "Delivered to customer",
	})
	require.NoError(t, err)
	require.NotNil(t, order.DeliveredAt)
	require.NotNil(t, order.ShippedAt)
	require.True(t, order.ShippedAt.Equal(shippedAt))
	require.Contains(t, order.Timeline[len(order.Timeline)-1], "marked delivered")
}
