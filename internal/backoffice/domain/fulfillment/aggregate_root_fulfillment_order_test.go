package fulfillment

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUpdateShipmentMarksInTransitAndEmitsEvent(t *testing.T) {
	t.Parallel()

	order, err := RehydrateFulfillmentOrder(FulfillmentOrderSnapshot{
		OrderID: "ord-1",
		Partner: "Fulfill Fast",
		Status:  StatusAwaitingLabel,
	})
	require.NoError(t, err)

	now := time.Date(2026, 6, 4, 10, 30, 0, 0, time.UTC)
	systemChange, noteChange, shouldMarkOrderShipped, err := order.UpdateShipment(ShipmentUpdate{
		Status:         StatusInTransit,
		Carrier:        "DHL",
		TrackingNumber: "TRACK-1",
		Notes:          "Handed off to carrier",
	}, now)

	require.NoError(t, err)
	require.True(t, shouldMarkOrderShipped)
	require.Contains(t, systemChange.Message, "in transit via DHL")
	require.NotNil(t, noteChange)

	snapshot := order.Snapshot()
	require.Equal(t, StatusInTransit, snapshot.Status)
	require.NotNil(t, snapshot.ShippedAt)
	require.Nil(t, snapshot.DeliveredAt)

	events := order.PullEvents()
	require.Len(t, events, 1)
	require.Equal(t, "ShipmentInTransit", events[0].EventType())
	require.Empty(t, order.PullEvents())
}

func TestUpdateShipmentRequiresPartnerBeforeShipping(t *testing.T) {
	t.Parallel()

	order, err := RehydrateFulfillmentOrder(FulfillmentOrderSnapshot{
		OrderID: "ord-1",
		Status:  StatusAwaitingLabel,
	})
	require.NoError(t, err)

	_, _, _, err = order.UpdateShipment(ShipmentUpdate{
		Status:  StatusInTransit,
		Carrier: "DHL",
	}, time.Date(2026, 6, 4, 10, 30, 0, 0, time.UTC))

	require.Error(t, err)
	require.Contains(t, err.Error(), "partner")
}

func TestUpdateShipmentRequiresCarrierForTransit(t *testing.T) {
	t.Parallel()

	order, err := RehydrateFulfillmentOrder(FulfillmentOrderSnapshot{
		OrderID: "ord-1",
		Partner: "Fulfill Fast",
		Status:  StatusAwaitingLabel,
	})
	require.NoError(t, err)

	_, _, _, err = order.UpdateShipment(ShipmentUpdate{
		Status: StatusInTransit,
	}, time.Date(2026, 6, 4, 10, 30, 0, 0, time.UTC))

	require.Error(t, err)
	require.Contains(t, err.Error(), "carrier")
}

func TestRehydrateFulfillmentOrderDoesNotEmitEvents(t *testing.T) {
	t.Parallel()

	order, err := RehydrateFulfillmentOrder(FulfillmentOrderSnapshot{
		OrderID: "ord-1",
		Partner: "Fulfill Fast",
		Status:  StatusAwaitingLabel,
	})

	require.NoError(t, err)
	require.Empty(t, order.PullEvents())
}

// Acceptance criterion 4 of PZEP-0027.
func TestUpdateShipmentCorrectsAndClearsTracking(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 4, 10, 30, 0, 0, time.UTC)
	order, err := RehydrateFulfillmentOrder(FulfillmentOrderSnapshot{
		OrderID: "ord-1", Partner: "Fulfill Fast", Status: StatusLabelReady,
		Carrier: "DHL", TrackingNumber: "WRONG", TrackingURL: "https://dhl.example/WRONG",
	})
	require.NoError(t, err)

	for _, link := range []string{"javascript:alert(1)", "dhl.example/1", "https://", "ftp://dhl.example/1"} {
		_, _, _, err = order.UpdateShipment(ShipmentUpdate{Status: StatusLabelReady, TrackingURL: link}, now)
		require.ErrorIs(t, err, ErrTrackingURLInvalid, link)
	}
	require.Equal(t, "WRONG", order.Snapshot().TrackingNumber)

	_, _, _, err = order.UpdateShipment(ShipmentUpdate{Status: StatusLabelReady, Carrier: " UPS "}, now)
	require.NoError(t, err)
	snapshot := order.Snapshot()
	require.Equal(t, "UPS", snapshot.Carrier)
	require.Empty(t, snapshot.TrackingNumber)
	require.Empty(t, snapshot.TrackingURL)
}

func TestUpdateShipmentOfAShippedOrderCannotGoBackToTheLabel(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 4, 10, 30, 0, 0, time.UTC)
	order, err := RehydrateFulfillmentOrder(FulfillmentOrderSnapshot{
		OrderID: "ord-1", Partner: "Fulfill Fast", Status: StatusDelivered, Carrier: "DHL", ShippedAt: &now,
	})
	require.NoError(t, err)

	_, _, _, err = order.UpdateShipment(ShipmentUpdate{Status: StatusAwaitingLabel}, now)
	require.ErrorIs(t, err, ErrAlreadyShipped)
	_, _, _, err = order.UpdateShipment(ShipmentUpdate{Status: StatusDeliveryIssue, Carrier: "DHL"}, now)
	require.NoError(t, err)
}
