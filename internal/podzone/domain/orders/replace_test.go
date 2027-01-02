package orders

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func otherPartner() Option {
	return Option{
		Partner: partner("other", "9", "3"), Reason: "eligible", FulfillmentCost: usd("9"), ShippingCost: usd("3"),
	}
}

func TestLinesAgain(t *testing.T) {
	ids := []string{"a", "b"}
	lines := []Line{
		{Title: "tee", Quantity: 3, UnitPrice: usd("20"), Discount: usd("2")},
		{Title: "mug", Quantity: 1, UnitPrice: usd("9"), Discount: usd("0")},
	}
	for name, asked := range map[string][]AskedAgain{
		"none": nil, "foreign": {{"c", 1}}, "twice": {{"a", 1}, {"a", 1}}, "no piece": {{"a", 0}}, "too many": {{"b", 2}},
	} {
		_, _, err := LinesAgain(ids, lines, asked)
		require.Error(t, err, name)
		requireInvalid(t, err, "lines")
	}
	places, again, err := LinesAgain(ids, lines, []AskedAgain{{"b", 1}, {"a", 2}})
	require.NoError(t, err)
	require.Equal(t, []int{1, 0}, places)
	require.Equal(t, 2, again[1].Quantity)
	require.Equal(t, usd("0"), again[1].Revenue())
	require.Equal(t, usd("20"), lines[0].UnitPrice, "the first line stays")
}

func TestPrintAgain(t *testing.T) {
	f := queued()
	_, err := f.PrintAgain(otherPartner())
	requireRefused(t, err)
	require.NoError(t, f.Ship(Shipment{Status: ShipmentDelivered, Carrier: "DHL"}, time.Now()))
	_, err = f.PrintAgain(otherPartner())
	requireRefused(t, err)

	require.NoError(t, f.OpenIssue("artwork_issue"))
	before := OrderMargin(usd("0"), []*Fulfillment{f})
	next, err := f.PrintAgain(otherPartner())
	require.NoError(t, err)
	require.Equal(t, IssueResolved, f.IssueStatus)
	require.Equal(t, ResolutionReprint, f.IssueResolution)
	require.Equal(t, StatusQueued, next.Status)
	require.Equal(t, usd("0"), next.Total)
	require.Equal(t, usd("0").Sub(usd("12")), next.Margin)
	parts := []*Fulfillment{f, next}
	require.Equal(t, before.Sub(usd("12")), OrderMargin(usd("0"), parts))
	require.Equal(t, OrderPartiallyShipped, OrderStatus(parts))
	_, err = f.PrintAgain(otherPartner())
	requireRefused(t, err)

	require.NoError(t, next.Cancel("not needed", "", time.Now()))
	require.Equal(t, usd("0"), OrderRefund(usd("6"), usd("1"), parts), "the buyer paid nothing for it")
	require.Equal(t, OrderShipped, OrderStatus(parts))
}

func TestChangePartner(t *testing.T) {
	now := time.Now()
	_, err := blocked().ChangePartner(otherPartner(), "late", "", now)
	requireRefused(t, err)

	f := queued()
	same := otherPartner()
	same.Partner.ID = f.PartnerID
	_, err = f.ChangePartner(same, "late", "", now)
	requireRefused(t, err)
	require.NoError(t, f.OpenIssue(issuePartnerDelay))
	next, err := f.ChangePartner(otherPartner(), "", "", now)
	require.NoError(t, err)
	require.Nil(t, next, "nobody started, so the same work goes on")
	require.Equal(t, "other", f.PartnerID)
	require.Equal(t, usd("9"), f.FulfillmentCost)
	require.Equal(t, IssueResolved, f.IssueStatus, "another partner is what helps")

	require.NoError(t, f.Advance())
	back := otherPartner()
	back.Partner.ID = "third"
	_, err = f.ChangePartner(back, " ", "", now)
	requireInvalid(t, err, "reason")
	require.Equal(t, StatusInProduction, f.Status)
	require.NoError(t, f.OpenIssue("address_hold"))
	require.NoError(t, f.HandleIssue("1", "4", ResolutionRefund, "asked"))
	shipping, tax, total := usd("6"), usd("1"), f.Total
	refund := OrderRefund(shipping, tax, []*Fulfillment{f})
	require.Equal(t, usd("4"), refund)

	next, err = f.ChangePartner(back, "no ink", "5", now)
	require.NoError(t, err)
	parts := []*Fulfillment{f, next}
	require.True(t, f.IsCancelled())
	require.Equal(t, usd("5"), f.FulfillmentCost)
	require.Equal(t, SettlementPending, f.SettlementStatus, "the first partner is still to be paid")
	require.Equal(t, total, next.Total)
	require.Equal(t, IssueOpen, next.IssueStatus, "the address is still wrong")
	require.Equal(t, refund, OrderRefund(shipping, tax, parts), "what was promised counts once")
	require.NoError(t, MayRefund(shipping, tax, parts))
	require.Equal(t, shipping.Add(total).Sub(usd("4")).Sub(usd("5")).Sub(usd("1")).Sub(usd("12")),
		OrderMargin(shipping, parts))
	require.Equal(t, OrderNeedsAttention, OrderStatus(parts))
	requireRefused(t, f.Ship(Shipment{Status: ShipmentInTransit, Carrier: "DHL"}, now))

	require.NoError(t, next.Cancel("the buyer changed their mind", "", now))
	require.Equal(t, total.Add(shipping).Add(tax), OrderRefund(shipping, tax, parts), "all that was paid, once")

	_, err = next.ChangePartner(otherPartner(), "late", "", now)
	requireRefused(t, err)
	shipped := queued()
	shipped.Status = StatusShipped
	_, err = shipped.ChangePartner(otherPartner(), "late", "", now)
	requireRefused(t, err)
}
