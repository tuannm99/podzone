package ordering_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

func TestMargins(t *testing.T) {
	s := shoptest.New(t, "ordering_margins")
	id := s.Add(entities.Products, object{
		"storeId": s.Store, "title": "Tee", "productType": "t-shirt", "currency": "USD",
	})
	variant := func(sku, size string, price any) uuid.UUID {
		return s.Add(entities.Variants, object{
			"storeId": s.Store, "productId": id, "sku": sku, "color": "Black", "size": size, "retailPrice": price,
		})
	}
	m, l := variant("A-M", "M", json.Number("20")), variant("B-L", "L", json.Number("9.5"))
	open := variant("C-XL", "XL", nil)
	archived := variant("D-S", "S", json.Number("20"))
	require.NoError(t, s.Move(entities.Variants, archived, "archive"))

	ask := func(role, country string) []any {
		t.Helper()
		out, err := s.Run(s.As(role), entities.Products, entities.ActionMargins, id, object{"country": country})
		require.NoError(t, err)
		require.Equal(t, "USD", out["currency"])
		return out["variants"].([]any)
	}
	require.Equal(t, "no_partner_profile", ask(roles.Viewer, "US")[0].(object)["blockCode"])

	s.Partner("Dear", "9", "4", "t-shirt")
	cheap := s.Partner("Cheap", "7", "3", "tshirt")
	s.Partner("Mugs", "1", "1", "mug")
	got := ask(roles.Designer, " us ")
	require.Len(t, got, 3, "a draft counts, an archived variant does not")
	for i, want := range []struct {
		id     uuid.UUID
		margin any
	}{{m, 10.0}, {l, -0.5}, {open, nil}} {
		one := got[i].(object)
		require.Equal(t, want.id.String(), one["variantId"])
		require.Equal(t, want.margin, one["margin"])
		require.Nil(t, one["blockCode"])
	}
	require.Equal(t, cheap.String(), got[0].(object)["partnerId"])
	require.EqualValues(t, 7, got[0].(object)["fulfillmentCost"])
	require.EqualValues(t, 3, got[1].(object)["shippingCost"], "a loss has its costs too")

	require.NoError(t, s.Set(entities.Products, id, object{"productType": "poster"}))
	require.Equal(t, "unsupported_product", ask(roles.Viewer, "US")[0].(object)["blockCode"])

	_, err := s.Run(s.As(roles.Viewer), entities.Products, entities.ActionMargins, id, object{"country": "USA"})
	shoptest.RequireError(t, err, 422, "country")
}
