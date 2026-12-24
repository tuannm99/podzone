// Package selling reads and writes the shipping prices of a store as they are stored.
package selling

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
)

type stored struct {
	Region   string `json:"region"`
	Currency string `json:"currency"`
	// Price is a number, or the same as text.
	Price json.RawMessage `json:"price"`
}

// Read checks the prices. A store without any has none.
func Read(raw json.RawMessage) ([]orders.ShippingPrice, error) {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	var in []stored
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, errors.New("must be a list of a region, a currency and a price")
	}
	prices := make([]orders.ShippingPrice, 0, len(in))
	for _, one := range in {
		// An amount that does not fit the currency is unknown, and the check refuses it.
		price, _ := money.Parse(strings.Trim(string(one.Price), `"`), strings.ToUpper(strings.TrimSpace(one.Currency)))
		prices = append(prices, orders.ShippingPrice{Region: one.Region, Price: price})
	}
	return orders.CheckShippingPrices(prices)
}

// Write is the form that Read takes.
func Write(prices []orders.ShippingPrice) json.RawMessage {
	out := make([]stored, 0, len(prices))
	for _, one := range prices {
		out = append(out, stored{one.Region, one.Price.Currency(), json.RawMessage(one.Price.Amount())})
	}
	raw, _ := json.Marshal(out)
	return raw
}
