package showcase_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
	"github.com/tuannm99/podzone/internal/podzone/showcase"
)

type object = shoptest.Object

func TestShowcase(t *testing.T) {
	s := shoptest.New(t, "showcase")
	service := &showcase.Service{Records: s.Designs.Records, Databases: s.Router, Photos: s.Designs}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /public/shops/{shop}", service.ServeShop)
	mux.HandleFunc("GET /public/shops/{shop}/products/{id}", service.ServeProduct)
	get := func(tenant uuid.UUID, path string) (int, string, object) {
		r := httptest.NewRequestWithContext(tenantctx.With(t.Context(), tenant), http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var out struct{ Data object }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		return w.Code, w.Body.String(), out.Data
	}

	tee, tees := s.Product("tee", "t-shirt", "8", "20.5", object{"description": "Soft"}, "White", "Black")
	mug, _ := s.Product("mug", "mug", "3", "9", nil)
	draft := s.Add(entities.Products, object{
		"storeId": s.Store, "title": "secret", "productType": "mug", "currency": "USD",
	})
	other := s.Add(entities.Stores, object{"name": "Other", "shopAddress": "other"})
	require.NoError(t, s.Move(entities.Stores, other, "activate"))

	code, _, _ := get(s.Tenant, "/public/shops/tee-shop")
	require.Equal(t, 404, code, "no address")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"shopAddress": " Tee Shop! "}))
	require.Equal(t, "tee-shop", s.Get(entities.Stores, s.Store)["shopAddress"])
	code, _, _ = get(s.Tenant, "/public/shops/tee-shop")
	require.Equal(t, 404, code, "a draft store")
	require.NoError(t, s.Move(entities.Stores, s.Store, "activate"))

	code, body, shop := get(s.Tenant, "/public/shops/Tee-Shop")
	require.Equal(t, 200, code, body)
	require.Equal(t, "Main", shop["name"])
	require.EqualValues(t, 1, shop["pages"])
	require.Equal(t, []any{
		object{
			"id": mug.String(), "title": "mug", "productType": "mug", "currency": "USD", "fromPrice": "9.00", "photo": nil,
		},
		object{
			"id": tee.String(), "title": "tee", "productType": "t-shirt", "currency": "USD", "fromPrice": "20.50",
			"photo": nil,
		},
	}, shop["products"])
	require.NotContains(t, body, "secret")

	_, _, found := get(s.Tenant, "/public/shops/tee-shop?search=TEE")
	require.Len(t, found["products"], 1)
	_, _, beyond := get(s.Tenant, "/public/shops/tee-shop?page=9")
	require.Empty(t, beyond["products"])
	require.NotNil(t, beyond["products"])

	code, body, product := get(s.Tenant, "/public/shops/tee-shop/products/"+tee.String())
	require.Equal(t, 200, code, body)
	require.Equal(t, object{
		"id": tee.String(), "title": "tee", "description": "Soft", "productType": "t-shirt", "currency": "USD",
		"variants": []any{
			object{"id": tees[1].String(), "color": "Black", "size": "", "price": "20.50"},
			object{"id": tees[0].String(), "color": "White", "size": "", "price": "20.50"},
		},
		"photos": []any{}, "sells": false,
	}, product, "no cost and no SKU")

	service.Sells = true
	_, _, shop = get(s.Tenant, "/public/shops/tee-shop")
	require.Equal(t, false, shop["sells"], "no shipping prices")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{
		"shippingPrices": []object{{"region": "us", "currency": "USD", "price": 5}},
	}))
	_, _, shop = get(s.Tenant, "/public/shops/tee-shop")
	require.Equal(t, true, shop["sells"])
	_, _, product = get(s.Tenant, "/public/shops/tee-shop/products/"+tee.String())
	require.Equal(t, true, product["sells"])

	for name, path := range map[string]string{
		"a draft":                    "/public/shops/tee-shop/products/" + draft.String(),
		"a product of another store": "/public/shops/other/products/" + tee.String(),
		"no id":                      "/public/shops/tee-shop/products/x",
		"no such shop":               "/public/shops/nobody",
	} {
		code, _, _ := get(s.Tenant, path)
		require.Equal(t, 404, code, name)
	}
	code, _, _ = get(uuid.Nil, "/public/shops/tee-shop")
	require.Equal(t, 404, code, "no workspace")

	require.NoError(t, s.Move(entities.Stores, s.Store, "deactivate"))
	code, _, _ = get(s.Tenant, "/public/shops/tee-shop")
	require.Equal(t, 404, code, "a store that is closed")
}

func TestThePageOfAnOrder(t *testing.T) {
	s := shoptest.New(t, "showcase_order")
	service := &showcase.Service{Records: s.Designs.Records, Databases: s.Router, Photos: s.Designs}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /public/orders/{key}", service.ServeOrder)
	get := func(tenant uuid.UUID, key string) (int, string, object) {
		r := httptest.NewRequestWithContext(
			tenantctx.With(t.Context(), tenant),
			http.MethodGet,
			"/public/orders/"+key,
			nil,
		)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		var out struct{ Data object }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		return w.Code, w.Body.String(), out.Data
	}
	share := func(role string, order uuid.UUID, open bool) (string, error) {
		out, err := s.Run(s.As(role), entities.Orders, entities.ActionShare, order, object{"open": open})
		key, _ := out["shareKey"].(string)
		return key, err
	}
	s.Partner("Secret Printer", "7", "2", "t-shirt")
	_, tees := s.Product("tee", "t-shirt", "8", "20", nil, "White")
	_, mugs := s.Product("mug", "mug", "3", "9", nil)
	in := s.Order(tees[0], mugs[0])
	in["reference"] = "#1001"
	order, other := s.Place(in), s.Place(s.Order(tees[0]))

	_, err := share(roles.Viewer, order, true)
	shoptest.RequireError(t, err, 403, "")
	key, err := share(roles.Operator, order, true)
	require.NoError(t, err)
	require.Len(t, key, 40)
	again, err := share(roles.Operator, order, true)
	require.NoError(t, err)
	require.Equal(t, key, again, "the buyer has this link")
	foreign, err := share(roles.Operator, other, true)
	require.NoError(t, err)
	require.NotEqual(t, key, foreign)

	code, body, page := get(s.Tenant, key)
	require.Equal(t, 200, code, body)
	require.Equal(t, "Main", page["store"])
	require.Equal(t, "#1001", page["reference"])
	require.NotEmpty(t, page["orderedAt"])
	require.Nil(t, page["refund"])
	parcels := page["parcels"].([]any)
	require.Len(t, parcels, 2)
	for _, parcel := range parcels {
		require.Equal(t, "preparing", parcel.(object)["status"], "also when no partner makes it")
	}
	for _, secret := range []string{"Alex", "example.com", "Main St", "Austin", "Secret", "20", "routing", "TEEWHITE"} {
		require.NotContains(t, strings.ReplaceAll(body, page["orderedAt"].(string), ""), secret)
	}

	work := s.List(entities.Fulfillments, "orderId", other)[0].ID
	state := func() object {
		_, _, page := get(s.Tenant, foreign)
		return page["parcels"].([]any)[0].(object)
	}
	run := func(name string, in object) {
		_, err := s.Run(s.As(roles.Operator), entities.Fulfillments, name, work, in)
		require.NoError(t, err)
	}
	run(entities.ActionAdvance, nil)
	require.Equal(t, "making", state()["status"])
	shipment := object{
		"shipmentStatus": "label_ready", "carrier": "USPS", "trackingNumber": "94001",
		"trackingUrl": "https://example.com/94001",
	}
	run(entities.ActionShip, shipment)
	require.Equal(t, "making", state()["status"])
	require.Empty(t, state()["trackingNumber"], "it leads nowhere yet")
	// Somebody can also mark it as sent before the carrier says anything.
	run(entities.ActionAdvance, nil)
	require.Equal(t, "sent", state()["status"])
	require.Nil(t, state()["sentAt"])
	shipment["shipmentStatus"] = "in_transit"
	run(entities.ActionShip, shipment)
	sent := state()
	require.Equal(t, "sent", sent["status"])
	require.Equal(t, "94001", sent["trackingNumber"])
	require.NotEmpty(t, sent["sentAt"])
	require.Equal(t, []any{object{"title": "tee", "color": "White", "size": "", "quantity": 1.0}}, sent["lines"])
	shipment["shipmentStatus"] = "delivered"
	run(entities.ActionShip, shipment)
	require.Equal(t, "delivered", state()["status"])
	require.Equal(t, false, state()["again"])

	// A second print is one more parcel. That another partner then goes on with it is not for the buyer.
	run(entities.ActionOpenIssue, object{"issueType": "artwork_issue"})
	more := func(name string, in object) {
		out, err := s.Run(s.As(roles.Operator), entities.Fulfillments, name, work, in)
		require.NoError(t, err)
		work = uuid.MustParse(out["id"].(string))
	}
	more(entities.ActionPrintAgain, object{
		"partnerId": s.Get(entities.Fulfillments, work)["partnerId"],
		"lines":     []object{{"lineId": s.List(entities.OrderLines, "fulfillmentId", work)[0].ID, "quantity": 1}},
	})
	run(entities.ActionAdvance, nil)
	more(entities.ActionChangePartner, object{"partnerId": s.Partner("Second", "9", "2", "t-shirt"), "reason": "private"})
	_, body, page = get(s.Tenant, foreign)
	require.NotContains(t, body, "private")
	require.Len(t, page["parcels"], 2)
	require.Equal(t, "delivered", state()["status"], "the first parcel keeps its number")
	last := page["parcels"].([]any)[1].(object)
	require.Equal(t, true, last["again"])
	require.Equal(t, "preparing", last["status"])

	_, err = s.Run(
		s.As(roles.Operator),
		entities.Orders,
		entities.ActionCancel,
		order,
		object{"cancelReason": "private"},
	)
	require.NoError(t, err)
	_, body, page = get(s.Tenant, key)
	require.Equal(t, "cancelled", page["parcels"].([]any)[0].(object)["status"])
	require.NotContains(t, body, "private")
	require.Equal(t, object{"status": "owed", "paidOn": nil}, page["refund"])
	today := time.Now().UTC().Format(time.DateOnly)
	_, err = s.Run(s.As(roles.Operator), entities.Orders, entities.ActionPayBack, order, object{
		"amount": s.Get(entities.Orders, order)["refund"], "paidOn": today, "reference": "VCB-77",
	})
	require.NoError(t, err)
	_, body, page = get(s.Tenant, key)
	require.Equal(t, object{"status": "paid", "paidOn": today}, page["refund"], "no sum and no reference")
	require.NotContains(t, body, "VCB-77")

	_, err = share(roles.Operator, order, false)
	require.NoError(t, err)
	fresh, err := share(roles.Operator, order, true)
	require.NoError(t, err)
	require.NotEqual(t, key, fresh, "a closed link stays closed")
	for name, bad := range map[string]string{"closed": key, "id": order.String(), "part": fresh[:39], "text": "x"} {
		code, _, _ := get(s.Tenant, bad)
		require.Equal(t, 404, code, name)
	}
	code, _, _ = get(uuid.Nil, fresh)
	require.Equal(t, 404, code, "no workspace")
}

func TestAddresses(t *testing.T) {
	s := shoptest.New(t, "showcase_addresses")
	shoptest.RequireError(t, s.Set(entities.Stores, s.Store, object{"shopAddress": "!!"}), 422, "shopAddress")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"shopAddress": "tees"}))
	other := s.Add(entities.Stores, object{"name": "Other", "shopAddress": ""})
	third := s.Add(entities.Stores, object{"name": "Third", "shopAddress": " "})
	require.Nil(t, s.Get(entities.Stores, other)["shopAddress"])
	require.Error(t, s.Set(entities.Stores, third, object{"shopAddress": "TEES"}), "taken")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"shopAddress": ""}))
	require.NoError(t, s.Set(entities.Stores, third, object{"shopAddress": "TEES"}))
}
