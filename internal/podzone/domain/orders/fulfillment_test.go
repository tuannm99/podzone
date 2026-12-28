package orders

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

var now = time.Date(2026, 6, 4, 10, 30, 0, 0, time.UTC)

func queued() *Fulfillment {
	order := &Order{Currency: "USD", Lines: []Line{
		{Quantity: 2, UnitPrice: usd("20"), Discount: usd("4")},
		{Quantity: 1, UnitPrice: usd("15"), Discount: usd("1.50")},
	}}
	return NewFulfillment(order, RoutingPart{
		Partner: &Partner{ID: "p1", Name: "Fulfill Fast"}, Lines: []int{0, 1},
		FulfillmentCost: usd("21"), ShippingCost: usd("2"), Summary: "Recommended",
	})
}

func blocked() *Fulfillment {
	order := &Order{Currency: "USD", Lines: []Line{{Quantity: 1, UnitPrice: usd("10"), Discount: usd("0")}}}
	return NewFulfillment(order, RoutingPart{
		Lines: []int{0}, BlockCode: BlockCodeNegativeMargin, BlockReason: "all lose money",
	})
}

func requireRefused(t *testing.T, err error) {
	t.Helper()
	require.ErrorAs(t, err, new(*RefusedError))
}

func requireInvalid(t *testing.T, err error, field string) {
	t.Helper()
	var invalid *InvalidError
	require.ErrorAs(t, err, &invalid, field)
	require.Equal(t, field, invalid.Field)
}

func TestNewFulfillmentCountsItsOwnLines(t *testing.T) {
	t.Parallel()

	f := queued()
	require.Equal(t, StatusQueued, f.Status)
	require.Equal(t, "p1", f.PartnerID)
	require.Equal(t, "$49.50", f.Total.Format())
	require.Equal(t, "$26.50", f.Margin.Format())
	require.Equal(t, ShipmentAwaitingLabel, f.ShipmentStatus)
	require.Equal(t, SettlementPending, f.SettlementStatus)
	require.Equal(t, "$32.50", OrderMargin(usd("6"), []*Fulfillment{f}).Format(), "tax is not revenue")

	b := blocked()
	require.Equal(t, StatusRoutingBlocked, b.Status)
	require.Equal(t, BlockCodeNegativeMargin, b.BlockCode)
	require.Empty(t, b.PartnerID)
	require.False(t, b.Margin.IsKnown())
	require.False(t, OrderMargin(usd("6"), []*Fulfillment{f, b}).IsKnown())
}

func TestCostsInAnotherCurrencyAreUnknown(t *testing.T) {
	t.Parallel()

	price, err := money.ParseAmount("250000", "VND")
	require.NoError(t, err)
	order := &Order{Currency: "VND", Lines: []Line{{Quantity: 1, UnitPrice: price, Discount: money.Zero("VND")}}}
	f := NewFulfillment(order, RoutingPart{
		Partner: &Partner{ID: "p1"}, Lines: []int{0}, FulfillmentCost: usd("9"), ShippingCost: usd("4"),
	})
	require.Equal(t, "250000 VND", f.Total.Format())
	require.Equal(t, StatusQueued, f.Status)
	require.False(t, f.FulfillmentCost.IsKnown())
	require.False(t, f.Margin.IsKnown())
}

func TestAdvance(t *testing.T) {
	t.Parallel()

	f := queued()
	require.NoError(t, f.OpenIssue("partner_delay"))
	requireRefused(t, f.Advance())
	require.NoError(t, f.SetIssueStatus(IssueEscalated))
	requireRefused(t, f.Advance())
	require.NoError(t, f.SetIssueStatus(IssueResolved))
	require.NoError(t, f.Advance())
	require.Equal(t, StatusInProduction, f.Status)
	require.NoError(t, f.Advance())
	require.Equal(t, StatusShipped, f.Status)
	requireRefused(t, f.Advance())
	requireRefused(t, blocked().Advance())
}

func TestRerouteIsForBlockedWorkOnly(t *testing.T) {
	t.Parallel()

	option := Option{
		Partner: Partner{ID: "p2"}, Eligible: true, Reason: "eligible",
		FulfillmentCost: usd("12"), ShippingCost: usd("3"),
	}
	requireRefused(t, queued().Reroute(option))
	f := blocked()
	require.NoError(t, f.Reroute(option))
	require.Equal(t, StatusQueued, f.Status)
	require.Equal(t, "p2", f.PartnerID)
	require.Empty(t, f.BlockCode+f.BlockReason)
	require.Equal(t, "$-5.00", f.Margin.Format(), "a person may accept a loss")
}

func TestCancel(t *testing.T) {
	t.Parallel()

	f := queued()
	requireInvalid(t, f.Cancel("  ", "", now), "cancelReason")
	requireInvalid(t, f.Cancel(strings.Repeat("x", 2_001), "", now), "cancelReason")
	requireInvalid(t, f.Cancel("late", "-1", now), "fulfillmentCost")
	require.Equal(t, StatusQueued, f.Status, "a refused change changes nothing")
	require.NoError(t, f.OpenIssue("partner_delay"))
	require.NoError(t, f.Cancel(" The buyer changed their mind ", "", now))
	require.Equal(t, StatusCancelled, f.Status)
	require.Equal(t, "The buyer changed their mind", f.CancelReason)
	require.Equal(t, now, *f.CancelledAt)
	require.Equal(t, "$0.00", f.Margin.Format())
	require.Equal(t, "$49.50", f.Total.Format(), "what was ordered stays")
	require.Equal(t, IssueResolved, f.IssueStatus)
	require.Equal(t, SettlementReconciled, f.SettlementStatus)

	requireRefused(t, f.Cancel("again", "", now))
	requireRefused(t, f.Advance())
	requireRefused(t, f.Reroute(Option{}))
	requireRefused(t, f.OpenIssue("partner_delay"))
	requireRefused(t, f.SetIssueStatus(IssueResolved))
	requireRefused(t, f.HandleIssue("1", "", "refund", ""))
	requireRefused(t, f.Ship(Shipment{Status: ShipmentInTransit, Carrier: "DHL"}, now))
	require.NoError(t, f.Settle("3", "0", "disputed", ""), "a partner can send a bill later")
	require.Equal(t, "$-3.00", f.Margin.Format())

	made := queued()
	require.NoError(t, made.Advance())
	require.NoError(t, made.Cancel("wrong size", "12.50", now))
	require.Equal(t, "$-12.50", made.Margin.Format())
	require.Equal(t, SettlementPending, made.SettlementStatus)

	nobody := blocked()
	requireInvalid(t, nobody.Cancel("nobody makes it", "5", now), "fulfillmentCost")
	require.NoError(t, nobody.Cancel("nobody makes it", "0", now))
	require.Empty(t, nobody.BlockCode+nobody.BlockReason)

	gone := queued()
	require.NoError(t, gone.Ship(Shipment{Status: ShipmentInTransit, Carrier: "DHL"}, now))
	requireRefused(t, gone.Cancel("late", "", now))

	require.Equal(t, "$-15.50", OrderMargin(usd("6"), []*Fulfillment{f, made, nobody}).Format(),
		"all cancelled: the shipping goes back too")
	require.Equal(t, "$32.50", OrderMargin(usd("6"), []*Fulfillment{nobody, queued()}).Format())
}

func TestCancelAll(t *testing.T) {
	t.Parallel()

	first, second, third := queued(), blocked(), queued()
	require.NoError(t, third.Cancel("sold out", "4", now))
	parts := []*Fulfillment{first, second, third}
	requireInvalid(t, CancelAll(parts, "", now), "cancelReason")
	require.NoError(t, first.Advance())
	requireRefused(t, CancelAll(parts, "late", now))
	require.Equal(t, StatusRoutingBlocked, second.Status, "all or none")

	first.Status = StatusQueued
	require.NoError(t, CancelAll(parts, "late", now))
	require.Equal(t, OrderCancelled, OrderStatus(parts))
	require.Equal(t, "sold out", third.CancelReason)
	require.Equal(t, "$-4.00", OrderMargin(usd("6"), parts).Format())
	require.Equal(t, "$117.00", OrderRefund(usd("6"), usd("2"), parts).Format(), "2 * 49.50 + 10 + 6 + 2")
	require.Equal(t, "$49.50", OrderRefund(usd("6"), usd("2"), []*Fulfillment{first, queued()}).Format())
	requireRefused(t, CancelAll(parts, "late", now))
	requireRefused(t, MayCorrectBuyer(parts))

	delivered := queued()
	require.NoError(t, delivered.Ship(Shipment{Status: ShipmentInTransit, Carrier: "DHL"}, now))
	require.NoError(t, MayCorrectBuyer(append(parts, delivered)), "a parcel can come back and go again")
	require.NoError(t, delivered.Ship(Shipment{Status: ShipmentDelivered, Carrier: "DHL"}, now))
	requireRefused(t, MayCorrectBuyer(append(parts, delivered)))
}

func TestIssue(t *testing.T) {
	t.Parallel()

	f := queued()
	requireRefused(t, f.SetIssueStatus(IssueResolved))
	requireRefused(t, f.HandleIssue("6", "", "reprint", ""))
	requireInvalid(t, f.OpenIssue("bad mood"), "issueType")
	require.NoError(t, f.OpenIssue("reprint_request"))
	requireRefused(t, f.OpenIssue("address_hold"))
	requireInvalid(t, f.SetIssueStatus("gone"), "issueStatus")

	requireInvalid(t, f.HandleIssue("-6", "", "reprint", ""), "issueCost")
	requireInvalid(t, f.HandleIssue("6", "", "forget", ""), "issueResolution")
	require.NoError(t, f.HandleIssue("6", "", "reprint", " Reprint approved "))
	require.Equal(t, "$20.50", f.Margin.Format())
	require.Equal(t, "Reprint approved", f.IssueNotes)
	requireInvalid(t, f.HandleIssue("0", "", ResolutionRefund, ""), "issueRefund")
	requireInvalid(t, f.HandleIssue("0", "0", ResolutionRefund, ""), "issueRefund")
	require.NoError(t, f.HandleIssue("0", "20.50", ResolutionRefund, ""))
	require.Equal(t, "$6.00", f.Margin.Format())
	require.NoError(t, f.HandleIssue("6", "", "reprint", ""))
	require.Equal(t, "$20.50", f.Margin.Format())

	require.NoError(t, f.SetIssueStatus(IssueResolved))
	requireRefused(t, f.SetIssueStatus(IssueOpen))
	require.NoError(t, f.OpenIssue("address_hold"), "a new issue can follow a resolved one")

	f = queued()
	require.NoError(t, f.Ship(Shipment{Status: ShipmentDeliveryIssue}, now))
	require.NoError(t, f.HandleIssue("2", "", "carrier_claim", ""), "a failed delivery is an issue too")
}

func TestShip(t *testing.T) {
	t.Parallel()

	f := queued()
	requireInvalid(t, f.Ship(Shipment{Status: "lost"}, now), "shipmentStatus")
	requireInvalid(t, f.Ship(Shipment{Status: ShipmentInTransit}, now), "carrier")
	requireRefused(t, blocked().Ship(Shipment{Status: ShipmentInTransit, Carrier: "DHL"}, now))

	require.NoError(t, f.Ship(Shipment{
		Status: ShipmentLabelReady, Carrier: "DHL", TrackingNumber: "WRONG", TrackingURL: "https://dhl.example/WRONG",
	}, now))
	require.Equal(t, StatusQueued, f.Status)
	for _, link := range []string{"javascript:alert(1)", "dhl.example/1", "https://", "ftp://dhl.example/1"} {
		requireInvalid(t, f.Ship(Shipment{Status: ShipmentLabelReady, TrackingURL: link}, now), "trackingUrl")
	}
	require.Equal(t, "WRONG", f.TrackingNumber, "a refused change changes nothing")
	require.NoError(t, f.Ship(Shipment{Status: ShipmentLabelReady, Carrier: " UPS "}, now))
	require.Equal(t, "UPS", f.Carrier)
	require.Empty(t, f.TrackingNumber+f.TrackingURL)

	require.NoError(t, f.Ship(Shipment{Status: ShipmentInTransit, Carrier: "UPS"}, now))
	require.Equal(t, StatusShipped, f.Status)
	require.Equal(t, now, *f.ShippedAt)
	require.Nil(t, f.DeliveredAt)
	requireRefused(t, f.Ship(Shipment{Status: ShipmentAwaitingLabel}, now))

	later := now.Add(48 * time.Hour)
	require.NoError(t, f.Ship(Shipment{Status: ShipmentDelivered, Carrier: "UPS"}, later))
	require.Equal(t, now, *f.ShippedAt)
	require.Equal(t, later, *f.DeliveredAt)
	require.NoError(t, f.Ship(Shipment{
		Status: ShipmentDelivered, Carrier: "UPS", Notes: "Left with a neighbour",
	}, later.Add(time.Hour)))
	require.Equal(t, later, *f.DeliveredAt, "a later note does not change when it arrived")
	require.NoError(t, f.Ship(Shipment{Status: ShipmentDeliveryIssue, Carrier: "UPS"}, later))
	require.Nil(t, f.DeliveredAt)
}

func TestSettle(t *testing.T) {
	t.Parallel()

	f := queued()
	requireInvalid(t, f.Settle("", "5.50", "reconciled", ""), "fulfillmentCost")
	requireInvalid(t, f.Settle("12", "5.505", "reconciled", ""), "shippingCost")
	requireInvalid(t, f.Settle("12", "5.50", "done", ""), "settlementStatus")
	require.Equal(t, "$26.50", f.Margin.Format())
	require.NoError(t, f.Settle("12", "5.50", "reconciled", " Invoice matched "))
	require.Equal(t, "$32.00", f.Margin.Format())
	require.Equal(t, "Invoice matched", f.SettlementNotes)

	b := blocked()
	b.IssueCost = money.Money{}
	require.NoError(t, b.Settle("1", "1", "paid", ""))
	require.False(t, b.Margin.IsKnown(), "the issue cost is unknown")
}

func TestOrderStatus(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		parts []string
		want  string
	}{
		{[]string{"queued"}, OrderQueued},
		{[]string{"queued", "in_production"}, OrderInProduction},
		{[]string{"in_production", "shipped"}, OrderPartiallyShipped},
		{[]string{"queued", "shipped"}, OrderPartiallyShipped},
		{[]string{"shipped", "shipped"}, OrderShipped},
		{[]string{"shipped", "routing_blocked"}, OrderNeedsAttention},
		{[]string{"shipped", "open_issue"}, OrderNeedsAttention},
		{[]string{"cancelled", "cancelled"}, OrderCancelled},
		{[]string{"cancelled", "queued"}, OrderQueued},
		{[]string{"cancelled", "shipped"}, OrderShipped},
		{[]string{"cancelled", "shipped", "queued"}, OrderPartiallyShipped},
		{[]string{"cancelled", "routing_blocked"}, OrderNeedsAttention},
	} {
		var parts []*Fulfillment
		for _, status := range tt.parts {
			part := &Fulfillment{Status: status}
			if status == "open_issue" {
				part = &Fulfillment{Status: StatusShipped, IssueStatus: IssueOpen}
			}
			parts = append(parts, part)
		}
		require.Equal(t, tt.want, OrderStatus(parts), tt.parts)
	}
}
