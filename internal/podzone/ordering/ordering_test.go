package ordering_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/db/migrate"
	"github.com/metap-org/metap/pkg/metadata"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/permission/policypg"
	"github.com/metap-org/metap/pkg/query"
	"github.com/metap-org/metap/pkg/secrets"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/tenant-manager/provision"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/guard"
	"github.com/tuannm99/podzone/internal/podzone/migrations"
	"github.com/tuannm99/podzone/internal/podzone/ordering"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/pkg/testkit"
)

type object = map[string]any

// shop is a workspace with one store, as the service serves it.
type shop struct {
	t       *testing.T
	tenant  uuid.UUID
	store   uuid.UUID
	records action.Backend
	actions *action.Registry
	admin   *permission.RequestContext
}

func newShop(t *testing.T, database string) *shop {
	t.Helper()
	ctx := context.Background()
	testkit.EnsurePostgresDB(t, database)
	dsn := testkit.PostgresDSNWithDB(t, database)
	require.NoError(t, provision.ProductMigrations(migrate.Product{Name: "podzone", FS: migrations.FS})(ctx, dsn))
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	registry := metadata.NewMetadataRegistry()
	require.NoError(t, registry.RegisterAllSubmitted())
	var current atomic.Pointer[metadata.MetadataRegistry]
	current.Store(registry)
	router := tenancy.NewSingleDatabaseRouter(pool, secrets.EnvStore{})
	service := action.NewService(router, &current,
		permission.NewPermissionService(policypg.NewPostgresPolicyStore(router)))

	s := &shop{t: t, tenant: uuid.New(), records: guard.All(service), actions: action.NewRegistry()}
	deps := action.Deps{Records: service, Sink: action.NewSink(router)}
	require.NoError(t, ordering.Register(s.actions, deps, router))
	for _, entity := range registry.Definitions() {
		for _, declared := range entity.Actions {
			require.True(
				t,
				s.actions.Has(entity.Name, declared.Name),
				"%s.%s has no handler",
				entity.Name,
				declared.Name,
			)
		}
	}
	s.admin = &permission.RequestContext{
		TenantID: s.tenant.String(), UserID: uuid.NewString(), Roles: []string{"admin"}, HasRoles: true,
	}
	s.store = s.add(entities.Stores, object{"name": "Main"})
	return s
}

func (s *shop) as(role string) *permission.RequestContext {
	return &permission.RequestContext{
		TenantID: s.tenant.String(), UserID: uuid.NewString(), Roles: []string{roles.Member}, HasRoles: true,
		ScopedRoles: []permission.ScopedRole{{
			Role: role, ScopeType: entities.ScopeStore, ScopeID: s.store.String(),
		}},
	}
}

func data(v any) action.Object {
	out, err := action.ToObject(v, nil)
	if err != nil {
		panic(err)
	}
	return out
}

func (s *shop) add(entity string, v object) uuid.UUID {
	s.t.Helper()
	record, err := s.records.Create(context.Background(), entity, data(v), s.admin, nil)
	require.NoError(s.t, err)
	return record.ID
}

func (s *shop) move(entity string, id uuid.UUID, to string) error {
	record, err := s.records.Get(context.Background(), entity, id, s.admin)
	require.NoError(s.t, err)
	_, err = s.records.Transition(context.Background(), entity, id,
		action.Move{Action: to, ExpectedVersion: record.Record.Version}, nil, s.admin, nil)
	return err
}

func (s *shop) set(entity string, id uuid.UUID, v object) error {
	record, err := s.records.Get(context.Background(), entity, id, s.admin)
	require.NoError(s.t, err)
	_, err = s.records.Update(context.Background(), entity, id, record.Record.Version, data(v), s.admin, nil)
	return err
}

func (s *shop) get(entity string, id uuid.UUID) object {
	s.t.Helper()
	got, err := s.records.Get(context.Background(), entity, id, s.admin)
	require.NoError(s.t, err)
	return plain(s.t, got.Record.Data)
}

func plain(t *testing.T, v any) object {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	var out object
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func (s *shop) list(entity, field string, id uuid.UUID) []action.Record {
	s.t.Helper()
	list, err := s.records.List(context.Background(), entity, query.ListInput{
		Limit: 100, Filters: [][2]string{{field, id.String()}},
	}, s.admin)
	require.NoError(s.t, err)
	return list.Data
}

// product makes an active product with one variant.
func (s *shop) product(title, kind, cost, price string, more object) uuid.UUID {
	s.t.Helper()
	product := object{"storeId": s.store, "title": title, "productType": kind, "currency": "USD"}
	for field, value := range more {
		product[field] = value
	}
	id := s.add(entities.Products, product)
	variant := object{"storeId": s.store, "productId": id, "sku": title, "retailPrice": json.Number(price)}
	if cost != "" {
		variant["baseCost"] = json.Number(cost)
	}
	v := s.add(entities.Variants, variant)
	require.NoError(s.t, s.move(entities.Products, id, entities.ActivateProduct))
	return v
}

func (s *shop) partner(name, cost string, shipping string, types ...string) uuid.UUID {
	s.t.Helper()
	return s.add(entities.Partners, object{
		"name": name, "partnerType": "print_on_demand", "baseFulfillmentCost": json.Number(cost),
		"supportedProductTypes": types, "slaDays": 3,
		"shippingCostRules": []object{{"region": "us", "cost": json.Number(shipping)}},
	})
}

func (s *shop) run(who *permission.RequestContext, entity, name string, id uuid.UUID, in object) (object, error) {
	out, err := s.actions.Invoke(context.Background(), action.Call{
		Entity: entity, Name: name, ID: id, Input: data(in), RC: who,
	})
	if err != nil {
		return nil, err
	}
	return plain(s.t, out), nil
}

func (s *shop) order(variants ...uuid.UUID) object {
	lines := []object{}
	for _, id := range variants {
		lines = append(lines, object{"variantId": id, "quantity": 1})
	}
	return object{
		"storeId": s.store, "requestId": uuid.NewString(), "customerName": "Alex POD",
		"email": "alex@example.com", "phone": "555", "addressLine1": "1 Main St", "city": "Austin",
		"country": "us", "lines": lines,
	}
}

func (s *shop) place(in object) uuid.UUID {
	s.t.Helper()
	out, err := s.run(s.as(roles.Operator), entities.Orders, entities.ActionPlace, uuid.Nil, in)
	require.NoError(s.t, err)
	return uuid.MustParse(out["id"].(string))
}

func requireError(t *testing.T, err error, status int, field string, args ...any) {
	t.Helper()
	failure, ok := action.AsError(err)
	require.True(t, ok, "%v %v", err, args)
	require.EqualValues(t, status, failure.Status, "%v %v", failure, args)
	if field != "" {
		require.Contains(t, failure.FieldErrors, field, args...)
	}
}

func TestCatalog(t *testing.T) {
	s := newShop(t, "ordering_catalog")
	ctx := context.Background()
	create := func(entity string, v object) error {
		_, err := s.records.Create(ctx, entity, data(v), s.admin, nil)
		return err
	}
	off := s.partner("Off", "1", "1")
	require.NoError(t, s.move(entities.Partners, off, "deactivate"))
	good := s.partner("Good", "1", "1")

	tee := object{"storeId": s.store, "title": " Vintage Tee ", "productType": " T-Shirt ", "currency": "USD"}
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
	id := s.add(entities.Products, tee)
	stored := s.get(entities.Products, id)
	require.Equal(t, "Vintage Tee", stored["title"])
	require.Equal(t, "t-shirt", stored["productType"])
	require.Equal(t, "draft", stored["status"])

	requireError(t, s.move(entities.Products, id, entities.ActivateProduct), 409, "", "no variant")
	_ = s.set(entities.Products, id, object{"status": "active"})
	require.Equal(t, "draft", s.get(entities.Products, id)["status"], "a plain change sets the status")
	if record, err := s.records.Create(ctx, entities.Products, data(object{
		"storeId": s.store, "title": "Sold", "productType": "mug", "currency": "USD", "status": "active",
	}), s.admin, nil); err == nil {
		require.Equal(t, "draft", s.get(entities.Products, record.ID)["status"], "a new product is sold")
	}
	black := object{"storeId": s.store, "productId": id, "sku": " tee-b-m ", "color": "Black", "size": "M"}
	first := s.add(entities.Variants, black)
	require.Equal(t, "TEE-B-M", s.get(entities.Variants, first)["sku"])
	requireError(t, s.move(entities.Products, id, entities.ActivateProduct), 409, "", "no price")

	black["sku"] = "other"
	black["color"] = "BLACK"
	requireError(t, create(entities.Variants, black), 422, "color")
	requireError(t, create(entities.Variants, object{
		"storeId": s.store, "productId": id, "sku": "TEE-b-M", "color": "White",
	}), 409, "sku")
	requireError(t, create(entities.Variants, object{
		"storeId": s.store, "productId": id, "sku": "x", "retailPrice": json.Number("1.005"),
	}), 422, "retailPrice")
	requireError(t, create(entities.Variants, object{
		"storeId": s.store, "productId": uuid.New(), "sku": "x",
	}), 422, "productId")

	require.NoError(t, s.set(entities.Variants, first, object{"retailPrice": json.Number("20.5")}))
	require.NoError(t, s.move(entities.Products, id, entities.ActivateProduct))
	requireError(t, s.set(entities.Variants, first, object{"retailPrice": nil}), 409, "")
	requireError(t, s.move(entities.Variants, first, "archive"), 409, "")
	requireError(t, s.set(entities.Products, id, object{"currency": "VND"}), 422, "currency")
	record, err := s.records.Get(ctx, entities.Variants, first, s.admin)
	require.NoError(t, err)
	_, err = s.records.Delete(ctx, entities.Variants, first, record.Record.Version, s.admin, nil)
	requireError(t, err, 409, "")

	// A partner that stops later does not block other edits.
	require.NoError(t, s.move(entities.Partners, good, "deactivate"))
	require.NoError(t, s.set(entities.Products, id, object{"title": "Tee", "preferredPartnerId": good}))
	requireError(t, s.set(entities.Products, id, object{"preferredPartnerId": off}), 422, "preferredPartnerId")

	require.NoError(t, s.move(entities.Products, id, "withdraw"))
	require.NoError(t, s.move(entities.Variants, first, "archive"))
	requireError(t, s.move(entities.Products, id, entities.ActivateProduct), 409, "")
}

func TestPlaceGivesAllLinesToOnePartner(t *testing.T) {
	s := newShop(t, "ordering_place")
	s.partner("Print Partner A", "9", "4", "t-shirt")
	fast := s.partner("Fulfill Fast", "7", "2", "tshirt", "poster")
	tee := s.product("tee", "t-shirt", "8", "20", nil)
	poster := s.product("poster", "poster", "3", "15", nil)
	in := s.order(tee, poster)
	in["lines"].([]object)[0]["quantity"] = 2
	in["discount"], in["shippingCharged"], in["tax"] = "5.50", 6, "4"

	id := s.place(in)
	order := s.get(entities.Orders, id)
	require.Equal(t, "queued", order["status"])
	require.Equal(t, "tee + 1 more", order["title"])
	require.EqualValues(t, 3, order["pieces"])
	require.EqualValues(t, 55, order["subtotal"])
	require.InDelta(t, 59.5, order["total"], 0.00001)
	require.InDelta(t, 32.5, order["margin"], 0.00001, "tax is not revenue")
	require.Equal(t, "US", order["country"])
	require.NotContains(t, order, "email")

	parts := s.list(entities.Fulfillments, entities.OrderField, id)
	require.Len(t, parts, 1)
	part := plain(t, parts[0].Data)
	require.Equal(t, fast.String(), part["partnerId"])
	require.InDelta(t, 49.5, part["total"], 0.00001)
	require.EqualValues(t, 21, part["fulfillmentCost"])
	require.EqualValues(t, 2, part["shippingCost"], "shipping counts once")
	require.InDelta(t, 26.5, part["margin"], 0.00001)
	require.Equal(t, "awaiting_label", part["shipmentStatus"])
	require.Equal(t, "pending", part["settlementStatus"])
	for _, line := range s.list(entities.OrderLines, entities.OrderField, id) {
		got := plain(t, line.Data)
		require.Equal(t, parts[0].ID.String(), got["fulfillmentId"])
		require.InDelta(t, map[string]float64{"tee": 4, "poster": 1.5}[got["title"].(string)], got["discount"], 0.00001)
	}

	// A later change of the product does not change the order, and an ordered variant stays.
	require.NoError(t, s.set(entities.Variants, tee, object{"retailPrice": json.Number("99")}))
	require.InDelta(t, 59.5, s.get(entities.Orders, id)["total"], 0.00001)
	record, err := s.records.Get(context.Background(), entities.Variants, tee, s.admin)
	require.NoError(t, err)
	product := uuid.MustParse(s.get(entities.Variants, tee)["productId"].(string))
	require.NoError(t, s.move(entities.Products, product, "withdraw"))
	_, err = s.records.Delete(
		context.Background(), entities.Variants, tee, record.Record.Version, s.admin, nil)
	requireError(t, err, 409, "")
}

func TestPlaceSplitsAndBlocksOnlyWhatNobodyMakes(t *testing.T) {
	s := newShop(t, "ordering_split")
	a := s.partner("Print Partner A", "9", "4", "hoodie", "tote")
	s.partner("Fulfill Fast", "7", "2", "poster")
	in := s.order(
		s.product("hoodie", "hoodie", "", "45", nil), s.product("mug", "mug", "4", "12", nil),
		s.product("poster", "poster", "3", "15", nil), s.product("tote", "tote", "5", "25", nil),
	)

	preview, err := s.run(s.as(roles.Operator), entities.Orders, entities.ActionRecommend, uuid.Nil, object{
		"storeId": s.store, "country": "US", "lines": in["lines"],
	})
	require.NoError(t, err)
	require.Len(t, preview["parts"], 3)
	require.Len(t, preview["options"], 2)

	id := s.place(in)
	order := s.get(entities.Orders, id)
	require.Equal(t, "needs_attention", order["status"])
	require.Nil(t, order["margin"])
	var blocked uuid.UUID
	statuses := map[string]int{}
	for _, record := range s.list(entities.Fulfillments, entities.OrderField, id) {
		part := plain(t, record.Data)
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

	operator := s.as(roles.Operator)
	act := func(name string, in object) (object, error) {
		return s.run(operator, entities.Fulfillments, name, blocked, in)
	}
	_, err = act(entities.ActionAdvance, nil)
	requireError(t, err, 409, "")
	_, err = act(entities.ActionReroute, object{"partnerId": a})
	requireError(t, err, 409, "", "the partner does not make mugs")
	mugs := s.partner("Mugs", "14", "1", "mug")
	found, err := act(entities.ActionPartnerOptions, nil)
	require.NoError(t, err)
	best := found["options"].([]any)[0].(object)
	require.Equal(t, mugs.String(), best["partnerId"])
	require.EqualValues(t, -3, best["margin"])
	out, err := act(entities.ActionReroute, object{"partnerId": mugs})
	require.NoError(t, err, "a person may accept a loss")
	require.Equal(t, "queued", out["orderStatus"])
	require.EqualValues(t, 48+6-3, s.get(entities.Orders, id)["margin"])
}

func TestARepeatedRequestReturnsTheFirstOrder(t *testing.T) {
	s := newShop(t, "ordering_repeat")
	s.partner("Fulfill Fast", "7", "2")
	in := s.order(s.product("tee", "t-shirt", "8", "20", nil))
	in["shippingCharged"] = "5"

	ids := make([]string, 4)
	var wait sync.WaitGroup
	for i := range ids {
		wait.Go(func() {
			out, err := s.run(s.as(roles.Operator), entities.Orders, entities.ActionPlace, uuid.Nil, in)
			if err != nil {
				ids[i] = err.Error()
				return
			}
			ids[i] = out["id"].(string)
		})
	}
	wait.Wait()
	require.Equal(t, []string{ids[0], ids[0], ids[0], ids[0]}, ids)
	require.Len(t, s.list(entities.Orders, entities.StoreField, s.store), 1)

	in["shippingCharged"], in["customerName"] = " 5.00", " Alex POD "
	require.Equal(t, ids[0], s.place(in).String())
	in["phone"] = "556"
	_, err := s.run(s.as(roles.Operator), entities.Orders, entities.ActionPlace, uuid.Nil, in)
	requireError(t, err, 409, "")
}

func TestPlaceRefusesWhatCannotBeOrdered(t *testing.T) {
	s := newShop(t, "ordering_refuse")
	s.partner("Fulfill Fast", "7", "2")
	tee := s.product("tee", "t-shirt", "8", "20", nil)
	euro := s.product("euro", "t-shirt", "8", "20", object{"currency": "EUR"})
	draft := s.product("draft", "t-shirt", "8", "20", nil)
	require.NoError(t, s.move(entities.Products,
		uuid.MustParse(s.get(entities.Variants, draft)["productId"].(string)), "withdraw"))
	other := s.add(entities.Stores, object{"name": "Other"})

	for name, tt := range map[string]struct {
		in    object
		field string
	}{
		"draft":         {s.order(draft), "lines.0.variantId"},
		"unknown":       {s.order(tee, uuid.New()), "lines.1.variantId"},
		"twice":         {s.order(tee, tee), "lines.1.variantId"},
		"two currency":  {s.order(tee, euro), "lines"},
		"no line":       {s.order(), "lines"},
		"other store":   {with(s.order(tee), "storeId", other), "lines.0.variantId"},
		"big discount":  {with(s.order(tee), "discount", "20.01"), "discount"},
		"bad email":     {with(s.order(tee), "email", "Alex"), "email"},
		"not a country": {with(s.order(tee), "country", "UK"), "country"},
	} {
		_, err := s.run(s.admin, entities.Orders, entities.ActionPlace, uuid.Nil, tt.in)
		requireError(t, err, 422, tt.field, name)
	}
	_, err := s.run(s.admin, entities.Orders, entities.ActionPlace, uuid.Nil, with(s.order(tee), "price", 1))
	requireError(t, err, 400, "", "an unknown field")
	require.Empty(t, s.list(entities.Orders, entities.StoreField, s.store))
	require.Empty(t, s.list(entities.OrderContacts, entities.StoreField, s.store))
}

func with(in object, field string, value any) object {
	in[field] = value
	return in
}

func TestOnlyThoseWhoWorkOnOrdersChangeThemAndSeeTheBuyer(t *testing.T) {
	s := newShop(t, "ordering_people")
	ctx := context.Background()
	s.partner("Fulfill Fast", "7", "2")
	tee := s.product("tee", "t-shirt", "8", "20", nil)
	id := s.place(s.order(tee))
	part := s.list(entities.Fulfillments, entities.OrderField, id)[0]
	contact := s.list(entities.OrderContacts, entities.OrderField, id)[0]

	for role, may := range map[string]bool{
		roles.StoreManager: true, roles.Operator: true, roles.Designer: false, roles.Viewer: false,
	} {
		who := s.as(role)
		_, err := s.records.Get(ctx, entities.Orders, id, who)
		require.NoError(t, err, role)
		_, err = s.records.Get(ctx, entities.OrderContacts, contact.ID, who)
		require.Equal(t, may, err == nil, "%s reads the contact: %v", role, err)
		_, err = s.run(who, entities.Orders, entities.ActionPlace, uuid.Nil, s.order(tee))
		require.Equal(t, may, err == nil, "%s places an order: %v", role, err)
		_, err = s.run(who, entities.Fulfillments, entities.ActionPlan, part.ID, object{"assignee": role})
		require.Equal(t, may, err == nil, "%s changes a fulfillment: %v", role, err)
	}
	stranger := s.as(roles.Operator)
	stranger.ScopedRoles[0].ScopeID = uuid.NewString()
	_, err := s.run(stranger, entities.Orders, entities.ActionPlace, uuid.Nil, s.order(tee))
	require.Error(t, err, "an operator of another store places an order")
	_, err = s.run(stranger, entities.Fulfillments, entities.ActionAdvance, part.ID, nil)
	require.Error(t, err, "an operator of another store changes a fulfillment")

	// Not even an admin writes an order past the rules.
	_, err = s.records.Update(ctx, entities.Fulfillments, part.ID, part.Version,
		data(object{"status": "shipped"}), s.admin, nil)
	requireError(t, err, 403, "")
	_, err = s.records.Create(ctx, entities.Orders, data(object{"title": "x"}), s.admin, nil)
	requireError(t, err, 403, "")
	_, err = s.records.Delete(ctx, entities.Orders, id, 1, s.admin, nil)
	requireError(t, err, 403, "")
}

func TestTheWorkOnAnOrder(t *testing.T) {
	s := newShop(t, "ordering_work")
	s.partner("Tees", "7", "2", "t-shirt")
	s.partner("Posters", "3", "2", "poster")
	id := s.place(s.order(s.product("tee", "t-shirt", "", "20", nil), s.product("poster", "poster", "", "15", nil)))
	var tee, poster uuid.UUID
	for _, record := range s.list(entities.Fulfillments, entities.OrderField, id) {
		if plain(t, record.Data)["title"] == "tee" {
			tee = record.ID
		} else {
			poster = record.ID
		}
	}
	operator := s.as(roles.Operator)
	act := func(id uuid.UUID, name string, in object) string {
		t.Helper()
		out, err := s.run(operator, entities.Fulfillments, name, id, in)
		require.NoError(t, err)
		return fmt.Sprint(out["status"], " ", out["orderStatus"])
	}
	refuse := func(status int, field string, id uuid.UUID, name string, in object) {
		t.Helper()
		_, err := s.run(operator, entities.Fulfillments, name, id, in)
		requireError(t, err, status, field)
	}

	require.Equal(t, "in_production in_production", act(tee, entities.ActionAdvance, nil))
	act(tee, entities.ActionPlan, object{"assignee": " Kim ", "shipBy": "2026-12-30T00:00:00Z"})
	require.Equal(t, "Kim", s.get(entities.Fulfillments, tee)["assignee"])
	refuse(400, "", tee, entities.ActionPlan, object{"shipBy": "tomorrow"})

	require.Equal(t, "in_production needs_attention",
		act(tee, entities.ActionOpenIssue, object{"issueType": "reprint_request"}))
	refuse(409, "", tee, entities.ActionAdvance, nil)
	act(tee, entities.ActionHandleIssue, object{
		"issueCost": 6, "issueResolution": "reprint", "issueNotes": "Reprint approved",
	})
	require.EqualValues(t, 20-7-2-6, s.get(entities.Fulfillments, tee)["margin"])
	require.Equal(t, "in_production in_production",
		act(tee, entities.ActionSetIssueStatus, object{"issueStatus": "resolved"}))

	refuse(422, "carrier", tee, entities.ActionShip, object{"shipmentStatus": "in_transit"})
	require.Equal(t, "shipped partially_shipped", act(tee, entities.ActionShip, object{
		"shipmentStatus": "in_transit", "carrier": "DHL", "trackingNumber": "T1",
		"trackingUrl": "https://dhl.example/T1",
	}))
	require.NotNil(t, s.get(entities.Fulfillments, tee)["shippedAt"])
	require.Equal(t, "shipped partially_shipped", act(tee, entities.ActionShip, object{
		"shipmentStatus": "delivered", "carrier": "DHL",
	}))
	require.Nil(t, s.get(entities.Fulfillments, tee)["trackingNumber"], "a shipment is replaced as a whole")

	refuse(422, "shippingCost", tee, entities.ActionSettle, object{
		"fulfillmentCost": "8", "settlementStatus": "reconciled",
	})
	act(tee, entities.ActionSettle, object{
		"fulfillmentCost": "8", "shippingCost": "2.50", "settlementStatus": "reconciled",
	})
	require.InDelta(t, 3.5, s.get(entities.Fulfillments, tee)["margin"], 0.00001)
	require.InDelta(t, 3.5+10, s.get(entities.Orders, id)["margin"], 0.00001)

	// Two people at once: the order has the status of both changes.
	var wait sync.WaitGroup
	failures := make([]error, 2)
	for i, name := range []string{entities.ActionAdvance, entities.ActionAdvance} {
		wait.Go(func() { _, failures[i] = s.run(operator, entities.Fulfillments, name, poster, nil) })
	}
	wait.Wait()
	require.NoError(t, failures[0])
	require.NoError(t, failures[1])
	require.Equal(t, "shipped", s.get(entities.Orders, id)["status"])
}
