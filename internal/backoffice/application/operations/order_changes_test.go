package operations_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/ddd"
)

// Acceptance criteria 2 and 3 of PZEP-0027.
func TestChangesOfAnOutdatedOrderAreRefused(t *testing.T) {
	t.Parallel()

	interactor, orders := newOrderRoutingTestInteractor(t)
	seen, old := ddd.Version(3), ddd.Version(2)
	orders.mustSeed(RoutedOrder{
		ID: "ord-1", AggregateVersion: seen, Status: RoutedOrderStatusQueued, Partner: "Print Partner A",
		ShipmentStatus: RoutedOrderShipmentStatusAwaitingLabel, Timeline: []string{"created"},
	})
	ctx := testRoutingContext()

	for name, change := range map[string]func() error{
		"advance": func() error {
			_, err := interactor.AdvanceRoutedOrder(ctx, AdvanceRoutedOrderCmd{OrderID: "ord-1", Version: &old})
			return err
		},
		"reroute": func() error {
			_, err := interactor.ForceRerouteBlockedOrder(ctx, ForceRerouteBlockedOrderCmd{
				OrderID: "ord-1", PreferredPartner: "Print Partner B", Version: &old,
			})
			return err
		},
		"open an issue": func() error {
			_, err := interactor.OpenOrderException(ctx, OpenOrderExceptionCmd{
				OrderID: "ord-1", ExceptionType: "partner_delay", Version: &old,
			})
			return err
		},
		"change an issue": func() error {
			_, err := interactor.UpdateOrderExceptionStatus(ctx, UpdateOrderExceptionStatusCmd{
				OrderID: "ord-1", Status: RoutedOrderExceptionStatusResolved, Version: &old,
			})
			return err
		},
		"shipment": func() error {
			_, err := interactor.UpdateOrderShipment(ctx, UpdateOrderShipmentCmd{
				OrderID: "ord-1", ShipmentStatus: "label_ready", Version: &old,
			})
			return err
		},
		"settlement": func() error {
			_, err := interactor.UpdateOrderSettlement(ctx, UpdateOrderSettlementCmd{
				OrderID: "ord-1", FulfillmentCost: "1", ShippingCost: "1", SettlementStatus: "paid", Version: &old,
			})
			return err
		},
		"cost of an issue": func() error {
			_, err := interactor.UpdateOrderIssueHandling(ctx, UpdateOrderIssueHandlingCmd{
				OrderID: "ord-1", IssueCost: "1", IssueResolution: "refund", Version: &old,
			})
			return err
		},
		"responsible person": func() error {
			_, err := interactor.UpdateOrderQueueControl(ctx, UpdateOrderQueueControlCmd{
				OrderID: "ord-1", OperatorAssignee: "minh", Version: &old,
			})
			return err
		},
	} {
		require.ErrorIs(t, change(), ddd.ErrVersionConflict, name)
	}

	order, err := interactor.AdvanceRoutedOrder(ctx, AdvanceRoutedOrderCmd{OrderID: "ord-1", Version: &seen})
	require.NoError(t, err)
	assert.Equal(t, RoutedOrderStatusInProduction, order.Status)
	assert.Equal(t, RoutedOrderShipmentStatusAwaitingLabel, order.ShipmentStatus)
}

func TestBulkUpdateRefusesAnUnknownSettlementStatus(t *testing.T) {
	t.Parallel()

	interactor, _ := newOrderRoutingTestInteractor(t)
	status := "done"
	_, err := interactor.BulkUpdateRoutedOrders(testRoutingContext(), BulkUpdateRoutedOrdersCmd{
		OrderIDs: []string{"ord-1"}, SettlementStatus: &status,
	})
	var field *shared.FieldError
	require.ErrorAs(t, err, &field)
	assert.Equal(t, "settlementStatus", field.Field)
}
