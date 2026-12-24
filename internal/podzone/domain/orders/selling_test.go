package orders

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

func price(t *testing.T, region, amount, currency string) ShippingPrice {
	t.Helper()
	m, err := money.Parse(amount, currency)
	require.NoError(t, err)
	return ShippingPrice{Region: region, Price: m}
}

func TestTheMostExactRegionHasThePrice(t *testing.T) {
	prices, err := CheckShippingPrices([]ShippingPrice{
		price(t, "Worldwide", "20", "USD"), price(t, " EU ", "9", "USD"), price(t, "DE", "5", "USD"),
		price(t, "eu", "8", "EUR"), price(t, "uk", "7", "USD"),
	})
	require.NoError(t, err)
	for country, want := range map[string]string{"DE": "5.00", "FR": "9.00", "GB": "7.00", "VN": "20.00"} {
		got, err := ShippingTo(country, "USD", prices)
		require.NoError(t, err)
		require.Equal(t, want, got.Amount(), country)
	}
	_, err = ShippingTo("US", "EUR", prices)
	require.Error(t, err)
}

func TestWrongShippingPricesAreRefused(t *testing.T) {
	for name, prices := range map[string][]ShippingPrice{
		"no region":      {price(t, "", "1", "USD")},
		"unknown region": {price(t, "mars", "1", "USD")},
		"no price":       {{Region: "us"}},
		"negative":       {price(t, "us", "-1", "USD")},
		"twice":          {price(t, "us", "1", "USD"), price(t, "US", "2", "USD")},
		"too many":       make([]ShippingPrice, maxShippingPrices+1),
	} {
		_, err := CheckShippingPrices(prices)
		require.Error(t, err, name)
	}
}

func TestABuyerNeedsAnEmailAndHasALimit(t *testing.T) {
	request := Request{
		ID: "1", Buyer: Buyer{Name: "Alex", Email: "alex@example.com"},
		Address: Address{Line1: "1 Main St", City: "Austin", Country: "us"},
		Lines:   []OrderedVariant{{VariantID: "a", Quantity: maxBuyerQuantity}},
	}
	_, err := request.NormalizeForBuyer()
	require.NoError(t, err)

	request.Lines[0].Quantity++
	_, err = request.NormalizeForBuyer()
	require.ErrorContains(t, err, "at most")

	request.Lines[0].Quantity, request.Buyer.Email = 1, ""
	_, err = request.NormalizeForBuyer()
	require.ErrorContains(t, err, "email is required")

	request.ID = ""
	_, err = request.NormalizeForBuyer()
	require.Error(t, err)
}
