package showcase_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
	"github.com/tuannm99/podzone/internal/podzone/showcase"
)

type object = shoptest.Object

func TestShowcase(t *testing.T) {
	s := shoptest.New(t, "showcase")
	service := &showcase.Service{Records: s.Designs.Records, Photos: s.Designs}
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

	tee, _ := s.Product("tee", "t-shirt", "8", "20.5", object{"description": "Soft"}, "White", "Black")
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
			"id": mug.String(), "title": "mug", "productType": "mug", "currency": "USD", "fromPrice": "9.00", "photoUrl": "",
		},
		object{
			"id": tee.String(), "title": "tee", "productType": "t-shirt", "currency": "USD", "fromPrice": "20.50",
			"photoUrl": "",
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
			object{"color": "Black", "size": "", "price": "20.50"}, object{"color": "White", "size": "", "price": "20.50"},
		},
		"photos": []any{},
	}, product, "no cost and no SKU")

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
