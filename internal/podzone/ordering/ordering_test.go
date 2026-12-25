package ordering_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

type object = shoptest.Object

// product returns the variant.
func product(s *shoptest.Shop, title, kind, cost, price string, more object) uuid.UUID {
	s.T.Helper()
	_, variants := s.Product(title, kind, cost, price, more)
	return variants[0]
}

func TestCatalog(t *testing.T) {
	s := shoptest.New(t, "ordering_catalog")
	ctx := context.Background()
	create := func(entity string, v object) error {
		_, err := s.Records.Create(ctx, entity, shoptest.Data(v), s.Admin, nil)
		return err
	}
	off := s.Partner("Off", "1", "1")
	require.NoError(t, s.Move(entities.Partners, off, "deactivate"))
	good := s.Partner("Good", "1", "1")

	tee := object{"storeId": s.Store, "title": " Vintage Tee ", "productType": " T-Shirt ", "currency": "USD"}
	for name, change := range map[string]object{
		"title": {"title": "  "}, "productType": {"productType": ""}, "currency": {"currency": "XYZ"},
		"preferredPartnerId": {"preferredPartnerId": off},
	} {
		bad := object{}
		for k, v := range tee {
			bad[k] = v
		}
		for k, v := range change {
			bad[k] = v
		}
		err := create(entities.Products, bad)
		failure, ok := action.AsError(err)
		require.True(t, ok, "%s: %v", name, err)
		require.Contains(t, failure.FieldErrors, name)
	}
	tee["preferredPartnerId"] = good
	id := s.Add(entities.Products, tee)
	stored := s.Get(entities.Products, id)
	require.Equal(t, "Vintage Tee", stored["title"])
	require.Equal(t, "t-shirt", stored["productType"])
	require.Equal(t, "draft", stored["status"])

	shoptest.RequireError(t, s.Move(entities.Products, id, entities.ActivateProduct), 409, "", "no variant")
	_ = s.Set(entities.Products, id, object{"status": "active"})
	require.Equal(t, "draft", s.Get(entities.Products, id)["status"], "a plain change sets the status")
	if record, err := s.Records.Create(ctx, entities.Products, shoptest.Data(object{
		"storeId": s.Store, "title": "Sold", "productType": "mug", "currency": "USD", "status": "active",
	}), s.Admin, nil); err == nil {
		require.Equal(t, "draft", s.Get(entities.Products, record.ID)["status"], "a new product is sold")
	}
	black := object{"storeId": s.Store, "productId": id, "sku": " tee-b-m ", "color": "Black", "size": "M"}
	first := s.Add(entities.Variants, black)
	require.Equal(t, "TEE-B-M", s.Get(entities.Variants, first)["sku"])
	shoptest.RequireError(t, s.Move(entities.Products, id, entities.ActivateProduct), 409, "", "no price")

	black["sku"] = "other"
	black["color"] = "BLACK"
	shoptest.RequireError(t, create(entities.Variants, black), 422, "color")
	shoptest.RequireError(t, create(entities.Variants, object{
		"storeId": s.Store, "productId": id, "sku": "TEE-b-M", "color": "White",
	}), 409, "sku")
	shoptest.RequireError(t, create(entities.Variants, object{
		"storeId": s.Store, "productId": id, "sku": "x", "retailPrice": json.Number("1.005"),
	}), 422, "retailPrice")
	shoptest.RequireError(t, create(entities.Variants, object{
		"storeId": s.Store, "productId": uuid.New(), "sku": "x",
	}), 422, "productId")

	require.NoError(t, s.Set(entities.Variants, first, object{"retailPrice": json.Number("20.5")}))
	require.NoError(t, s.Move(entities.Products, id, entities.ActivateProduct))
	shoptest.RequireError(t, s.Set(entities.Variants, first, object{"retailPrice": nil}), 409, "")
	shoptest.RequireError(t, s.Move(entities.Variants, first, "archive"), 409, "")
	shoptest.RequireError(t, s.Set(entities.Products, id, object{"currency": "VND"}), 422, "currency")
	record, err := s.Records.Get(ctx, entities.Variants, first, s.Admin)
	require.NoError(t, err)
	_, err = s.Records.Delete(ctx, entities.Variants, first, record.Record.Version, s.Admin, nil)
	shoptest.RequireError(t, err, 409, "")

	// A partner that stops later does not block other edits.
	require.NoError(t, s.Move(entities.Partners, good, "deactivate"))
	require.NoError(t, s.Set(entities.Products, id, object{"title": "Tee", "preferredPartnerId": good}))
	shoptest.RequireError(t, s.Set(entities.Products, id, object{"preferredPartnerId": off}), 422, "preferredPartnerId")

	require.NoError(t, s.Move(entities.Products, id, "withdraw"))
	require.NoError(t, s.Move(entities.Variants, first, "archive"))
	shoptest.RequireError(t, s.Move(entities.Products, id, entities.ActivateProduct), 409, "")
}

func TestPlaceGivesAllLinesToOnePartner(t *testing.T) {
	s := shoptest.New(t, "ordering_place")
	s.Partner("Print Partner A", "9", "4", "t-shirt")
	fast := s.Partner("Fulfill Fast", "7", "2", "tshirt", "poster")
	tee := product(s, "tee", "t-shirt", "8", "20", nil)
	poster := product(s, "poster", "poster", "3", "15", nil)
	in := s.Order(tee, poster)
	in["lines"].([]object)[0]["quantity"] = 2
	in["discount"], in["shippingCharged"], in["tax"] = "5.50", 6, "4"
	in["reference"] = strings.Repeat("9", 91)
	_, err := s.Run(s.As(roles.Operator), entities.Orders, entities.ActionPlace, uuid.Nil, in)
	shoptest.RequireError(t, err, 422, "reference")
	in["reference"] = " #1001 "

	id := s.Place(in)
	order := s.Get(entities.Orders, id)
	require.Equal(t, "#1001", order["reference"])
	require.Equal(t, "queued", order["status"])
	require.Equal(t, "tee + 1 more", order["title"])
	require.EqualValues(t, 3, order["pieces"])
	require.EqualValues(t, 55, order["subtotal"])
	require.InDelta(t, 59.5, order["total"], 0.00001)
	require.InDelta(t, 32.5, order["margin"], 0.00001, "tax is not revenue")
	require.Equal(t, "US", order["country"])
	require.NotContains(t, order, "email")

	parts := s.List(entities.Fulfillments, entities.OrderField, id)
	require.Len(t, parts, 1)
	part := shoptest.Plain(t, parts[0].Data)
	require.Equal(t, fast.String(), part["partnerId"])
	require.InDelta(t, 49.5, part["total"], 0.00001)
	require.EqualValues(t, 21, part["fulfillmentCost"])
	require.EqualValues(t, 2, part["shippingCost"], "shipping counts once")
	require.InDelta(t, 26.5, part["margin"], 0.00001)
	require.Equal(t, "awaiting_label", part["shipmentStatus"])
	require.Equal(t, "pending", part["settlementStatus"])
	for _, line := range s.List(entities.OrderLines, entities.OrderField, id) {
		got := shoptest.Plain(t, line.Data)
		require.Equal(t, parts[0].ID.String(), got["fulfillmentId"])
		require.InDelta(t, map[string]float64{"tee": 4, "poster": 1.5}[got["title"].(string)], got["discount"], 0.00001)
	}

	// A later change of the product does not change the order, and an ordered variant stays.
	require.NoError(t, s.Set(entities.Variants, tee, object{"retailPrice": json.Number("99")}))
	require.InDelta(t, 59.5, s.Get(entities.Orders, id)["total"], 0.00001)
	record, err := s.Records.Get(context.Background(), entities.Variants, tee, s.Admin)
	require.NoError(t, err)
	product := uuid.MustParse(s.Get(entities.Variants, tee)["productId"].(string))
	require.NoError(t, s.Move(entities.Products, product, "withdraw"))
	_, err = s.Records.Delete(
		context.Background(), entities.Variants, tee, record.Record.Version, s.Admin, nil)
	shoptest.RequireError(t, err, 409, "")
}

func TestPlaceSplitsAndBlocksOnlyWhatNobodyMakes(t *testing.T) {
	s := shoptest.New(t, "ordering_split")
	a := s.Partner("Print Partner A", "9", "4", "hoodie", "tote")
	s.Partner("Fulfill Fast", "7", "2", "poster")
	in := s.Order(
		product(s, "hoodie", "hoodie", "", "45", nil), product(s, "mug", "mug", "4", "12", nil),
		product(s, "poster", "poster", "3", "15", nil), product(s, "tote", "tote", "5", "25", nil),
	)

	preview, err := s.Run(s.As(roles.Operator), entities.Orders, entities.ActionRecommend, uuid.Nil, object{
		"storeId": s.Store, "country": "US", "lines": in["lines"],
	})
	require.NoError(t, err)
	require.Len(t, preview["parts"], 3)
	require.Len(t, preview["options"], 2)
	for _, one := range preview["options"].([]any) {
		require.Equal(t, "unsupported_product", one.(object)["problem"])
		require.Contains(t, []any{"mug", "hoodie", "poster"}, one.(object)["detail"])
		require.EqualValues(t, 3, one.(object)["slaDays"])
	}
	require.Equal(t, "unsupported_product", preview["parts"].([]any)[2].(object)["blockCode"])

	id := s.Place(in)
	order := s.Get(entities.Orders, id)
	require.Equal(t, "needs_attention", order["status"])
	require.Nil(t, order["margin"])
	var blocked uuid.UUID
	statuses := map[string]int{}
	for _, record := range s.List(entities.Fulfillments, entities.OrderField, id) {
		part := shoptest.Plain(t, record.Data)
		statuses[part["status"].(string)]++
		if part["status"] == "routing_blocked" {
			blocked = record.ID
			require.Nil(t, part["partnerId"])
			require.Equal(t, "unsupported_product", part["blockCode"])
			require.Equal(t, "mug", part["title"])
			require.Nil(t, part["margin"])
		}
		if part["partnerId"] == a.String() {
			require.EqualValues(t, 48, part["margin"], "70 - 2*9 - one shipment of 4")
		}
	}
	require.Equal(t, map[string]int{"queued": 2, "routing_blocked": 1}, statuses)

	operator := s.As(roles.Operator)
	act := func(name string, in object) (object, error) {
		return s.Run(operator, entities.Fulfillments, name, blocked, in)
	}
	_, err = act(entities.ActionAdvance, nil)
	shoptest.RequireError(t, err, 409, "")
	_, err = act(entities.ActionReroute, object{"partnerId": a})
	shoptest.RequireError(t, err, 409, "", "the partner does not make mugs")
	mugs := s.Partner("Mugs", "14", "1", "mug")
	found, err := act(entities.ActionPartnerOptions, nil)
	require.NoError(t, err)
	best := found["options"].([]any)[0].(object)
	require.Equal(t, mugs.String(), best["partnerId"])
	require.EqualValues(t, -3, best["margin"])
	out, err := act(entities.ActionReroute, object{"partnerId": mugs})
	require.NoError(t, err, "a person may accept a loss")
	require.Equal(t, "queued", out["orderStatus"])
	require.EqualValues(t, 48+6-3, s.Get(entities.Orders, id)["margin"])
}

func TestARepeatedRequestReturnsTheFirstOrder(t *testing.T) {
	s := shoptest.New(t, "ordering_repeat")
	s.Partner("Fulfill Fast", "7", "2")
	in := s.Order(product(s, "tee", "t-shirt", "8", "20", nil))
	in["shippingCharged"] = "5"

	ids := make([]string, 4)
	var wait sync.WaitGroup
	for i := range ids {
		wait.Go(func() {
			out, err := s.Run(s.As(roles.Operator), entities.Orders, entities.ActionPlace, uuid.Nil, in)
			if err != nil {
				ids[i] = err.Error()
				return
			}
			ids[i] = out["id"].(string)
		})
	}
	wait.Wait()
	require.Equal(t, []string{ids[0], ids[0], ids[0], ids[0]}, ids)
	require.Len(t, s.List(entities.Orders, entities.StoreField, s.Store), 1)

	in["shippingCharged"], in["customerName"] = " 5.00", " Alex POD "
	require.Equal(t, ids[0], s.Place(in).String())
	// The first answer counts, also when it could not be ordered any more.
	variant := in["lines"].([]object)[0]["variantId"]
	require.NoError(t, s.Move(entities.Products,
		uuid.MustParse(s.Get(entities.Variants, uuid.MustParse(fmt.Sprint(variant)))["productId"].(string)), "withdraw"))
	require.Equal(t, ids[0], s.Place(in).String())
	in["phone"] = "556"
	_, err := s.Run(s.As(roles.Operator), entities.Orders, entities.ActionPlace, uuid.Nil, in)
	shoptest.RequireError(t, err, 409, "")
}

func TestPlaceRefusesWhatCannotBeOrdered(t *testing.T) {
	s := shoptest.New(t, "ordering_refuse")
	s.Partner("Fulfill Fast", "7", "2")
	tee := product(s, "tee", "t-shirt", "8", "20", nil)
	euro := product(s, "euro", "t-shirt", "8", "20", object{"currency": "EUR"})
	draft := product(s, "draft", "t-shirt", "8", "20", nil)
	require.NoError(t, s.Move(entities.Products,
		uuid.MustParse(s.Get(entities.Variants, draft)["productId"].(string)), "withdraw"))
	other := s.Add(entities.Stores, object{"name": "Other"})

	for name, tt := range map[string]struct {
		in    object
		field string
	}{
		"draft":         {s.Order(draft), "lines.0.variantId"},
		"unknown":       {s.Order(tee, uuid.New()), "lines.1.variantId"},
		"twice":         {s.Order(tee, tee), "lines.1.variantId"},
		"two currency":  {s.Order(tee, euro), "lines"},
		"no line":       {s.Order(), "lines"},
		"other store":   {with(s.Order(tee), "storeId", other), "lines.0.variantId"},
		"big discount":  {with(s.Order(tee), "discount", "20.01"), "discount"},
		"bad email":     {with(s.Order(tee), "email", "Alex"), "email"},
		"not a country": {with(s.Order(tee), "country", "UK"), "country"},
	} {
		_, err := s.Run(s.Admin, entities.Orders, entities.ActionPlace, uuid.Nil, tt.in)
		shoptest.RequireError(t, err, 422, tt.field, name)
	}
	_, err := s.Run(s.Admin, entities.Orders, entities.ActionPlace, uuid.Nil, with(s.Order(tee), "price", 1))
	shoptest.RequireError(t, err, 400, "", "an unknown field")
	require.Empty(t, s.List(entities.Orders, entities.StoreField, s.Store))
	require.Empty(t, s.List(entities.OrderContacts, entities.StoreField, s.Store))
}

func with(in object, field string, value any) object {
	in[field] = value
	return in
}

func TestOnlyThoseWhoWorkOnOrdersChangeThemAndSeeTheBuyer(t *testing.T) {
	s := shoptest.New(t, "ordering_people")
	ctx := context.Background()
	s.Partner("Fulfill Fast", "7", "2")
	tee := product(s, "tee", "t-shirt", "8", "20", nil)
	id := s.Place(s.Order(tee))
	part := s.List(entities.Fulfillments, entities.OrderField, id)[0]
	contact := s.List(entities.OrderContacts, entities.OrderField, id)[0]

	for role, may := range map[string]bool{
		roles.StoreManager: true, roles.Operator: true, roles.Designer: false, roles.Viewer: false,
	} {
		who := s.As(role)
		_, err := s.Records.Get(ctx, entities.Orders, id, who)
		require.NoError(t, err, role)
		_, err = s.Records.Get(ctx, entities.OrderContacts, contact.ID, who)
		require.Equal(t, may, err == nil, "%s reads the contact: %v", role, err)
		_, err = s.Run(who, entities.Orders, entities.ActionPlace, uuid.Nil, s.Order(tee))
		require.Equal(t, may, err == nil, "%s places an order: %v", role, err)
		_, err = s.Run(who, entities.Fulfillments, entities.ActionPlan, part.ID, object{"assignee": role})
		require.Equal(t, may, err == nil, "%s changes a fulfillment: %v", role, err)
	}
	stranger := s.As(roles.Operator)
	stranger.ScopedRoles[0].ScopeID = uuid.NewString()
	_, err := s.Run(stranger, entities.Orders, entities.ActionPlace, uuid.Nil, s.Order(tee))
	require.Error(t, err, "an operator of another store places an order")
	_, err = s.Run(stranger, entities.Fulfillments, entities.ActionAdvance, part.ID, nil)
	require.Error(t, err, "an operator of another store changes a fulfillment")

	// Not even an admin writes an order past the rules.
	_, err = s.Records.Update(ctx, entities.Fulfillments, part.ID, part.Version,
		shoptest.Data(object{"status": "shipped"}), s.Admin, nil)
	shoptest.RequireError(t, err, 403, "")
	_, err = s.Records.Create(ctx, entities.Orders, shoptest.Data(object{"title": "x"}), s.Admin, nil)
	shoptest.RequireError(t, err, 403, "")
	_, err = s.Records.Delete(ctx, entities.Orders, id, 1, s.Admin, nil)
	shoptest.RequireError(t, err, 403, "")
}

func TestTheWorkOnAnOrder(t *testing.T) {
	s := shoptest.New(t, "ordering_work")
	s.Partner("Tees", "7", "2", "t-shirt")
	s.Partner("Posters", "3", "2", "poster")
	id := s.Place(s.Order(product(s, "tee", "t-shirt", "", "20", nil), product(s, "poster", "poster", "", "15", nil)))
	var tee, poster uuid.UUID
	for _, record := range s.List(entities.Fulfillments, entities.OrderField, id) {
		if shoptest.Plain(t, record.Data)["title"] == "tee" {
			tee = record.ID
		} else {
			poster = record.ID
		}
	}
	operator := s.As(roles.Operator)
	act := func(id uuid.UUID, name string, in object) string {
		t.Helper()
		out, err := s.Run(operator, entities.Fulfillments, name, id, in)
		require.NoError(t, err)
		return fmt.Sprint(out["status"], " ", out["orderStatus"])
	}
	refuse := func(status int, field string, id uuid.UUID, name string, in object) {
		t.Helper()
		_, err := s.Run(operator, entities.Fulfillments, name, id, in)
		shoptest.RequireError(t, err, status, field)
	}

	require.Equal(t, "in_production in_production", act(tee, entities.ActionAdvance, nil))
	due, err := time.Parse(time.RFC3339, s.Get(entities.Fulfillments, tee)["shipBy"].(string))
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(3*24*time.Hour), due, time.Minute, "the partner promises 3 days")
	act(tee, entities.ActionPlan, object{"assignee": " Kim ", "shipBy": "2026-12-30T00:00:00Z"})
	require.Equal(t, "Kim", s.Get(entities.Fulfillments, tee)["assignee"])
	refuse(400, "", tee, entities.ActionPlan, object{"shipBy": "tomorrow"})

	require.Equal(t, "in_production needs_attention",
		act(tee, entities.ActionOpenIssue, object{"issueType": "reprint_request"}))
	refuse(409, "", tee, entities.ActionAdvance, nil)
	act(tee, entities.ActionHandleIssue, object{
		"issueCost": 6, "issueResolution": "reprint", "issueNotes": "Reprint approved",
	})
	require.EqualValues(t, 20-7-2-6, s.Get(entities.Fulfillments, tee)["margin"])
	require.Equal(t, "in_production in_production",
		act(tee, entities.ActionSetIssueStatus, object{"issueStatus": "resolved"}))

	refuse(422, "carrier", tee, entities.ActionShip, object{"shipmentStatus": "in_transit"})
	require.Equal(t, "shipped partially_shipped", act(tee, entities.ActionShip, object{
		"shipmentStatus": "in_transit", "carrier": "DHL", "trackingNumber": "T1",
		"trackingUrl": "https://dhl.example/T1",
	}))
	require.NotNil(t, s.Get(entities.Fulfillments, tee)["shippedAt"])
	require.EqualValues(t, 0, s.Get(entities.Fulfillments, tee)["daysToShip"])
	require.Nil(t, s.Get(entities.Fulfillments, tee)["daysLate"])
	require.Equal(t, "shipped partially_shipped", act(tee, entities.ActionShip, object{
		"shipmentStatus": "delivered", "carrier": "DHL",
	}))
	require.Nil(t, s.Get(entities.Fulfillments, tee)["trackingNumber"], "a shipment is replaced as a whole")

	refuse(422, "shippingCost", tee, entities.ActionSettle, object{
		"fulfillmentCost": "8", "settlementStatus": "reconciled",
	})
	act(tee, entities.ActionSettle, object{
		"fulfillmentCost": "8", "shippingCost": "2.50", "settlementStatus": "reconciled",
	})
	require.InDelta(t, 3.5, s.Get(entities.Fulfillments, tee)["margin"], 0.00001)
	require.InDelta(t, 3.5+10, s.Get(entities.Orders, id)["margin"], 0.00001)

	// Paid once, also when two old pages ask for it.
	pay := object{"fulfillmentCost": "8", "shippingCost": "3", "settlementStatus": "paid", "from": "reconciled"}
	act(tee, entities.ActionSettle, pay)
	_, err = s.Run(operator, entities.Fulfillments, entities.ActionSettle, tee, pay)
	require.ErrorContains(t, err, "The settlement is paid now.")

	act(poster, entities.ActionPlan, object{"shipBy": "2020-01-01T00:00:00Z"})

	// Two people at once: the order has the status of both changes.
	var wait sync.WaitGroup
	failures := make([]error, 2)
	for i, name := range []string{entities.ActionAdvance, entities.ActionAdvance} {
		wait.Go(func() { _, failures[i] = s.Run(operator, entities.Fulfillments, name, poster, nil) })
	}
	wait.Wait()
	require.NoError(t, failures[0])
	require.NoError(t, failures[1])
	require.Equal(t, "shipped", s.Get(entities.Orders, id)["status"])
	require.Greater(t, s.Get(entities.Fulfillments, poster)["daysLate"], 2000.0)
}
