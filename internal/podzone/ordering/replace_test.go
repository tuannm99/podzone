package ordering_test

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/query"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

func TestPrintAgain(t *testing.T) {
	s := shoptest.New(t, "ordering_print_again")
	first, other := s.Partner("Shirts", "9", "4"), s.Partner("Others", "10", "5")
	tee, mug := product(s, "tee", "t-shirt", "8", "20", nil), product(s, "mug", "mug", "3", "9", nil)
	in := s.Order(tee, mug)
	in["lines"].([]object)[0]["quantity"] = 3
	order := s.Place(in)
	part := s.List(entities.Fulfillments, entities.OrderField, order)[0].ID
	lines := map[string]uuid.UUID{}
	for _, line := range s.List(entities.OrderLines, "fulfillmentId", part) {
		lines[shoptest.Plain(t, line.Data)["title"].(string)] = line.ID
		require.Equal(t, false, shoptest.Plain(t, line.Data)["again"], "reports look for it")
	}
	as := func(role, name string, id uuid.UUID, in object) (object, error) {
		return s.Run(s.As(role), entities.Fulfillments, name, id, in)
	}
	run := func(name string, id uuid.UUID, in object) (object, error) { return as(roles.Operator, name, id, in) }
	ask := object{"partnerId": first, "lines": []object{{"lineId": lines["tee"], "quantity": 2}}}

	_, err := run(entities.ActionPrintAgain, part, ask)
	shoptest.RequireError(t, err, 409, "", "it was not sent")
	_, err = run(entities.ActionShip, part, object{"shipmentStatus": "delivered", "carrier": "DHL"})
	require.NoError(t, err)
	_, err = run(entities.ActionPrintAgain, part, ask)
	shoptest.RequireError(t, err, 409, "", "it has no issue")
	_, err = run(entities.ActionOpenIssue, part, object{"issueType": "artwork_issue"})
	require.NoError(t, err)
	for _, role := range []string{roles.Viewer, roles.Designer} {
		_, err = as(role, entities.ActionPrintAgain, part, ask)
		shoptest.RequireError(t, err, 403, "")
	}
	_, err = run(entities.ActionPrintAgain, part, object{"partnerId": first})
	shoptest.RequireError(t, err, 422, "lines")
	_, err = run(entities.ActionPrintAgain, part, object{"partnerId": uuid.New(), "lines": ask["lines"]})
	shoptest.RequireError(t, err, 422, "partnerId")
	_, err = run(entities.ActionPrintAgain, part,
		object{"partnerId": first, "lines": ask["lines"], "newDesign": true})
	shoptest.RequireError(t, err, 409, "", "no design is approved")
	require.Equal(t, "open", s.Get(entities.Fulfillments, part)["issueStatus"], "nothing of it is kept")

	options, err := run(entities.ActionPartnerOptions, part, object{"lines": ask["lines"]})
	require.NoError(t, err)
	best := options["options"].([]any)[0].(object)
	require.Equal(t, first.String(), best["partnerId"])
	require.EqualValues(t, -22, best["margin"], "2 pieces of 9 and one shipment of 4")

	// Two clicks at the same time print once.
	before := s.Get(entities.Orders, order)
	outs, errs := make([]object, 2), make([]error, 2)
	var wait sync.WaitGroup
	for i := range outs {
		wait.Go(func() { outs[i], errs[i] = run(entities.ActionPrintAgain, part, ask) })
	}
	wait.Wait()
	if errs[0] != nil {
		outs[0], errs[0], errs[1] = outs[1], errs[1], errs[0]
	}
	require.NoError(t, errs[0])
	shoptest.RequireError(t, errs[1], 409, "")
	require.Len(t, s.List(entities.Fulfillments, entities.OrderField, order), 2)
	require.Equal(t, "queued", outs[0]["status"])
	require.Equal(t, "partially_shipped", outs[0]["orderStatus"])
	next := uuid.MustParse(outs[0]["id"].(string))
	require.NotEqual(t, part, next)

	got := s.Get(entities.Fulfillments, next)
	require.Equal(t, part.String(), got["replaces"])
	require.Equal(t, "printed_again", got["replaceReason"])
	require.Equal(t, "tee", got["title"])
	require.EqualValues(t, 2, got["pieces"])
	require.EqualValues(t, 0, got["total"])
	require.NotNil(t, got["shipBy"])
	again := s.List(entities.OrderLines, "fulfillmentId", next)
	require.Len(t, again, 1)
	line := shoptest.Plain(t, again[0].Data)
	require.Equal(t, true, line["again"])
	require.EqualValues(t, 2, line["quantity"])
	require.EqualValues(t, 0, line["unitPrice"])
	require.Equal(t, tee.String(), line["variantId"])
	// What the reports count as ordered.
	variant := "variantId"
	most, err := s.Records.Aggregate(t.Context(), entities.OrderLines, query.AggregateSpec{
		GroupBy: &variant, Metrics: []string{"sum:quantity"}, Filters: map[string]string{"again": "false"},
	}, s.As(roles.Operator))
	require.NoError(t, err)
	counted, err := json.Marshal(most)
	require.NoError(t, err)
	require.Contains(t, string(counted), `"sum_quantity":3`)
	require.NotContains(t, string(counted), `"sum_quantity":5`)
	old := s.Get(entities.Fulfillments, part)
	require.Equal(t, "resolved", old["issueStatus"])
	require.Equal(t, "reprint", old["issueResolution"])
	after := s.Get(entities.Orders, order)
	require.InDelta(t, before["margin"].(float64)-22, after["margin"], 0.00001)
	for _, field := range []string{"total", "pieces", "refund", "refundStatus"} {
		require.Equal(t, before[field], after[field], field)
	}

	// Another partner takes over the second print. Nobody hears of a cancellation, and nobody gets money back.
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"mailWhenCancelled": true}))
	_, err = run(entities.ActionAdvance, next, nil)
	require.NoError(t, err)
	out, err := run(entities.ActionChangePartner, next,
		object{"partnerId": other, "reason": "no ink", "fulfillmentCost": 0})
	require.NoError(t, err)
	last := uuid.MustParse(out["id"].(string))
	require.Equal(t, true, shoptest.Plain(t, s.List(entities.OrderLines, "fulfillmentId", last)[0].Data)["again"])
	_, err = run(entities.ActionCancel, last, object{"cancelReason": "the first parcel came after all"})
	require.NoError(t, err)
	after = s.Get(entities.Orders, order)
	require.Nil(t, after["cancelMail"])
	require.Nil(t, after["refundStatus"])
	require.Equal(t, "shipped", after["status"])

	// Without a buyer there is no address.
	_, err = s.Run(s.As(roles.Operator), entities.Orders, entities.ActionForgetBuyer, order, nil)
	require.NoError(t, err)
	_, err = run(entities.ActionOpenIssue, part, object{"issueType": "reprint_request"})
	require.NoError(t, err)
	_, err = run(entities.ActionPrintAgain, part, ask)
	shoptest.RequireError(t, err, 409, "", "the buyer was removed")
}

func TestChangePartner(t *testing.T) {
	s := shoptest.New(t, "ordering_other_partner")
	first, other := s.Partner("Shirts", "7", "2", "t-shirt"), s.Partner("Others", "9", "4", "t-shirt")
	mugs := s.Partner("Mugs", "1", "1", "mug")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"mailWhenCancelled": true}))
	in := s.Order(product(s, "tee", "t-shirt", "8", "20", nil))
	in["shippingCharged"] = "6"
	order := s.Place(in)
	part := s.List(entities.Fulfillments, entities.OrderField, order)[0].ID
	line := s.List(entities.OrderLines, entities.OrderField, order)[0].ID
	as := func(role string, id uuid.UUID, in object) (object, error) {
		return s.Run(s.As(role), entities.Fulfillments, entities.ActionChangePartner, id, in)
	}
	run := func(name string, id uuid.UUID, in object) {
		t.Helper()
		_, err := s.Run(s.As(roles.Operator), entities.Fulfillments, name, id, in)
		require.NoError(t, err)
	}
	for _, role := range []string{roles.Viewer, roles.Designer} {
		_, err := as(role, part, object{"partnerId": other})
		shoptest.RequireError(t, err, 403, "")
	}
	stranger := s.As(roles.Operator)
	stranger.ScopedRoles[0].ScopeID = uuid.NewString()
	_, err := s.Run(stranger, entities.Fulfillments, entities.ActionChangePartner, part, object{"partnerId": other})
	require.Error(t, err, "an operator of another store")
	_, err = as(roles.Operator, part, object{"partnerId": mugs})
	shoptest.RequireError(t, err, 409, "", "it makes no shirts")
	_, err = as(roles.Operator, part, object{"partnerId": first})
	shoptest.RequireError(t, err, 409, "", "it has the work")

	// Nobody started, so it is the same work.
	due := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	run(entities.ActionPlan, part, object{"assignee": "Kim", "shipBy": due})
	out, err := as(roles.Operator, part, object{"partnerId": other})
	require.NoError(t, err)
	require.Equal(t, part.String(), out["id"])
	got := s.Get(entities.Fulfillments, part)
	require.Equal(t, other.String(), got["partnerId"])
	require.EqualValues(t, 9, got["fulfillmentCost"])
	require.EqualValues(t, 20+6-9-4, s.Get(entities.Orders, order)["margin"])

	run(entities.ActionAdvance, part, nil)
	_, err = as(roles.Operator, part, object{"partnerId": first})
	shoptest.RequireError(t, err, 422, "reason")
	before := s.Get(entities.Orders, order)
	out, err = as(roles.Operator, part, object{"partnerId": first, "reason": "no ink", "fulfillmentCost": 3})
	require.NoError(t, err)
	require.Equal(t, "queued", out["status"])
	require.Equal(t, "queued", out["orderStatus"])
	next := uuid.MustParse(out["id"].(string))
	old, got := s.Get(entities.Fulfillments, part), s.Get(entities.Fulfillments, next)
	require.Equal(t, "cancelled", old["status"])
	require.Equal(t, "no ink", old["cancelReason"])
	require.EqualValues(t, 3, old["fulfillmentCost"])
	require.EqualValues(t, 0, old["total"])
	require.Equal(t, part.String(), got["replaces"])
	require.Equal(t, "other_partner", got["replaceReason"])
	require.EqualValues(t, 20, got["total"])
	require.Equal(t, "Kim", got["assignee"])
	kept, err := time.Parse(time.RFC3339, got["shipBy"].(string))
	require.NoError(t, err)
	require.WithinDuration(t, due, kept, 0, "the promise to the buyer stays")
	require.Equal(t, next.String(), s.Get(entities.OrderLines, line)["fulfillmentId"])
	require.Len(t, s.List(entities.OrderLines, entities.OrderField, order), 1)
	after := s.Get(entities.Orders, order)
	for _, field := range []string{"total", "pieces", "refund", "refundStatus", "cancelMail"} {
		require.Equal(t, before[field], after[field], field)
	}
	require.EqualValues(t, 20+6-3-7-2, after["margin"])
	s.Later()
	require.Empty(t, s.Mails.Sent)

	// Both are settled on their own, and a late number of the first partner is refused.
	for _, id := range []uuid.UUID{part, next} {
		run(entities.ActionSettle, id, object{"fulfillmentCost": 3, "shippingCost": 1, "settlementStatus": "paid"})
	}
	_, err = s.Run(s.As(roles.Operator), entities.Fulfillments, entities.ActionShip, part,
		object{"shipmentStatus": "in_transit", "carrier": "DHL"})
	shoptest.RequireError(t, err, 409, "")

	// When the buyer gives up, all of the price goes back once, and the mail goes out once.
	_, err = s.Run(s.As(roles.Operator), entities.Orders, entities.ActionCancel, order, object{"cancelReason": "no need"})
	require.NoError(t, err)
	require.EqualValues(t, 26, s.Get(entities.Orders, order)["refund"])
	s.Later()
	require.Len(t, s.Mails.Sent, 1)
	require.Contains(t, s.Mails.Sent[0].Text, "$26.00")
}
