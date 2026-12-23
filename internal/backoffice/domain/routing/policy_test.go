package routing

import (
	"testing"

	"github.com/stretchr/testify/require"

	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
)

func line(t *testing.T, productType string, price string) RoutingLine {
	t.Helper()
	amount, err := shared.ParseAmount(price, "USD")
	require.NoError(t, err)
	return RoutingLine{Line: orderctx.Line{
		Title:       productType,
		ProductType: productType,
		Quantity:    1,
		UnitPrice:   amount,
		Discount:    shared.ZeroMoney("USD"),
	}}
}

func partner(id string, cost string, shipping string, types ...string) PartnerRoutingProfile {
	profile := PartnerRoutingProfile{
		ID:                    id,
		Name:                  "Partner " + id,
		Status:                "active",
		SupportedProductTypes: types,
		BaseFulfillmentCost:   cost,
	}
	if shipping != "" {
		profile.ShippingCostRules = []PartnerShippingCostRule{{Region: "us", Cost: shipping}}
	}
	return profile
}

func TestDestinationRegions(t *testing.T) {
	t.Parallel()

	for country, regions := range map[string][]string{
		"US": {"us", "worldwide"},
		"GB": {"gb", "uk", "worldwide"},
		"DE": {"de", "eu", "worldwide"},
		"NO": {"no", "worldwide"},
	} {
		require.Equal(t, regions, DestinationForCountry(country).regions)
	}
	germany := DestinationForCountry("DE")
	require.True(t, germany.coveredBy(nil), "a partner without regions ships anywhere")
	require.True(t, germany.coveredBy([]string{" EU "}))
	require.False(t, germany.coveredBy([]string{"us", "uk"}))

	legacy := &RoutedOrder{ActivityLog: []RoutedOrderActivity{{Details: ActivityDetails("ship_region", "EU")}}}
	require.True(t, DestinationOf(legacy).coveredBy([]string{"eu"}))
	require.False(t, DestinationOf(legacy).coveredBy([]string{"us"}))
}

func TestShippingPriceMostSpecificRegionWins(t *testing.T) {
	t.Parallel()

	profile := partner("a", "5", "")
	profile.ShippingCostRules = []PartnerShippingCostRule{
		{Region: "worldwide", Cost: "12"},
		{Region: "eu", Cost: "8"},
		{Region: "DE", Cost: "4"},
	}
	require.Equal(t, "$4.00", shippingCost(profile, DestinationForCountry("DE")).Format())
	require.Equal(t, "$8.00", shippingCost(profile, DestinationForCountry("FR")).Format())
	require.Equal(t, "$12.00", shippingCost(profile, DestinationForCountry("US")).Format())
	profile.ShippingCostRules = nil
	require.False(t, shippingCost(profile, DestinationForCountry("US")).IsKnown(), "no price is not free")
}

func TestPartnerWithoutShippingPriceRanksAfterAKnownMargin(t *testing.T) {
	t.Parallel()

	recommendation := Recommend(
		[]RoutingLine{line(t, "t-shirt", "20")},
		DestinationForCountry("US"),
		[]PartnerRoutingProfile{partner("no-price", "5", "", "tshirt"), partner("priced", "9", "4", "T_Shirt")},
	)
	require.Equal(t, "Partner priced", recommendation.SelectedPartner)
	require.Equal(t, "$7.00", recommendation.Options[0].Margin.Format())
	require.False(t, recommendation.Options[1].Margin.IsKnown())
}

func TestPreferredPartnerWinsOnlyATie(t *testing.T) {
	t.Parallel()

	tee := line(t, "t-shirt", "20")
	tee.PreferredPartnerID = "b"
	for _, tt := range []struct{ costA, costB, want string }{
		{"9", "9", "Partner b"},
		{"8", "9", "Partner a"},
		{"unknown", "unknown", "Partner b"},
	} {
		recommendation := Recommend(
			[]RoutingLine{tee},
			DestinationForCountry("US"),
			[]PartnerRoutingProfile{partner("a", tt.costA, "4"), partner("b", tt.costB, "4")},
		)
		require.Equal(t, tt.want, recommendation.SelectedPartner, tt)
	}
}

func TestLossOnTheWholeOrderSplitsIt(t *testing.T) {
	t.Parallel()

	// Together partner a loses money: 30 - 2*14 - 4. Alone only the first line pays.
	parts := PlanRouting(
		[]RoutingLine{line(t, "t-shirt", "25"), line(t, "t-shirt", "5")},
		DestinationForCountry("US"),
		[]PartnerRoutingProfile{partner("a", "14", "4")},
	)
	require.Len(t, parts, 2)
	require.Equal(t, []int{0}, parts[0].Lines)
	require.Equal(t, "a", parts[0].Partner.ID)
	require.Equal(t, "$7.00", parts[0].Margin.Format())
	require.Nil(t, parts[1].Partner)
	require.Equal(t, BlockCodeNegativeMargin, parts[1].BlockCode)
}

func TestBlockedLinesJoinTheirReasons(t *testing.T) {
	t.Parallel()

	parts := PlanRouting(
		[]RoutingLine{line(t, "mug", "10"), line(t, "cap", "10"), line(t, "t-shirt", "5")},
		DestinationForCountry("US"),
		[]PartnerRoutingProfile{partner("a", "14", "4", "tshirt")},
	)
	require.Len(t, parts, 1)
	require.Equal(t, []int{0, 1, 2}, parts[0].Lines)
	require.Equal(t, BlockCodeUnsupportedProduct, parts[0].BlockCode)
	require.Equal(
		t,
		"no partner supports the requested product type; all eligible partners have negative expected margin",
		parts[0].BlockReason,
	)

	parts = PlanRouting([]RoutingLine{line(t, "mug", "10")}, DestinationForCountry("US"), nil)
	require.Equal(t, BlockCodeNoPartner, parts[0].BlockCode)
}

func TestOrderStatus(t *testing.T) {
	t.Parallel()

	for _, tt := range orderStatusCases {
		order := Order{}
		for _, status := range tt.Parts {
			part := RoutedOrder{Status: status}
			if status == "open_issue" {
				part = RoutedOrder{Status: RoutedOrderStatusShipped, ExceptionStatus: RoutedOrderExceptionStatusOpen}
			}
			order.FulfillmentOrders = append(order.FulfillmentOrders, part)
		}
		require.Equal(t, tt.Want, order.Status(), tt.Parts)
	}
}

var orderStatusCases = []struct {
	Parts []string
	Want  string
}{
	{[]string{"queued"}, OrderStatusQueued},
	{[]string{"queued", "in_production"}, OrderStatusInProduction},
	{[]string{"in_production", "shipped"}, OrderStatusPartiallyShipped},
	{[]string{"queued", "shipped"}, OrderStatusPartiallyShipped},
	{[]string{"shipped", "shipped"}, OrderStatusShipped},
	{[]string{"shipped", "routing_blocked"}, OrderStatusNeedsAttention},
	{[]string{"shipped", "open_issue"}, OrderStatusNeedsAttention},
}
