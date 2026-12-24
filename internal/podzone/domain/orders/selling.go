package orders

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

const (
	maxShippingPrices = 300
	// maxBuyerQuantity is less than the team can order: anybody can send this.
	maxBuyerQuantity = 100
)

// ShippingPrice is what a buyer pays for the shipping of one order to a region: a country, "eu", "uk" or
// "worldwide".
type ShippingPrice struct {
	Region string
	Price  money.Money
}

// CheckShippingPrices puts the regions in one form. A region has one price in each currency.
func CheckShippingPrices(prices []ShippingPrice) ([]ShippingPrice, error) {
	const field = "shippingPrices"
	if len(prices) > maxShippingPrices {
		return nil, wrong(field, fmt.Sprintf("takes at most %d prices", maxShippingPrices))
	}
	type key struct{ region, currency string }
	seen := map[key]bool{}
	out := make([]ShippingPrice, 0, len(prices))
	for _, price := range prices {
		price.Region = normalizeLabel(price.Region)
		special := slices.Contains([]string{regionEuropeanUnion, regionUnitedKingdom, regionWorldwide}, price.Region)
		if !special && !IsCountryCode(strings.ToUpper(price.Region)) {
			return nil, wrong(field, "needs a country such as us, or eu, uk or worldwide, for each price")
		}
		if !price.Price.IsKnown() || price.Price.IsNegative() {
			return nil, wrong(field, "needs a price such as 5.00 and a currency for "+price.Region)
		}
		this := key{price.Region, price.Price.Currency()}
		if seen[this] {
			return nil, wrong(field, "has two prices for "+price.Region+" in "+this.currency)
		}
		seen[this] = true
		out = append(out, price)
	}
	return out, nil
}

// ShippingTo is the price for the most exact region that covers the country.
func ShippingTo(country, currency string, prices []ShippingPrice) (money.Money, error) {
	for _, region := range DestinationForCountry(country).regions {
		for _, price := range prices {
			if price.Region == region && price.Price.Currency() == currency {
				return price.Price, nil
			}
		}
	}
	return money.Money{}, wrong("country", "the shop does not ship there")
}

// NormalizeForBuyer is Normalize for a request that a buyer sends: we must be able to reach them, and nobody can
// ask for a whole factory.
func (c Request) NormalizeForBuyer() (Request, error) {
	c, err := c.Normalize()
	if err != nil {
		return c, err
	}
	if c.Buyer.Email == "" {
		return c, wrong("email", "email is required")
	}
	return c, CheckBuyerQuantities(c.Lines)
}

// CheckBuyerQuantities is the limit of pieces for a buyer.
func CheckBuyerQuantities(lines []OrderedVariant) error {
	for i, line := range lines {
		if line.Quantity > maxBuyerQuantity {
			return wrong(fmt.Sprintf("lines.%d.quantity", i), fmt.Sprintf("takes at most %d pieces", maxBuyerQuantity))
		}
	}
	return nil
}
