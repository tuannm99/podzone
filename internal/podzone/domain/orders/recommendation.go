package orders

import "github.com/tuannm99/podzone/internal/podzone/domain/money"

// Partner is what routing knows of a partner. Its costs are in USD, because the record of a partner names
// no currency.
type Partner struct {
	ID                    string
	Name                  string
	Status                string
	SupportedProductTypes []string
	SupportedRegions      []string
	SLADays               int32
	RoutingPriority       int32
	// BaseFulfillmentCost is for one piece. When it is unknown, the base cost of the variant counts.
	BaseFulfillmentCost money.Money
	ShippingCosts       []ShippingCost
}

// ShippingCost is what a partner takes to send an order to a region.
type ShippingCost struct {
	Region string
	Cost   money.Money
}

// Option is one partner with what it would cost for all the lines.
type Option struct {
	Partner  Partner
	Eligible bool
	Reason   string
	// Problem is a block code that says why the partner cannot make the lines, and Detail is the product
	// type or the place it is about. Both are empty for one that can.
	Problem         string
	Detail          string
	FulfillmentCost money.Money
	ShippingCost    money.Money
	Margin          money.Money
}

// Recommendation compares the partners for an order.
type Recommendation struct {
	// SelectedPartner is empty when no partner can take the whole order. Parts then
	// say how it would be split.
	SelectedPartner   string
	BlockedReasonCode string
	BlockedReason     string
	Summary           string
	Options           []Option
	Parts             []RoutingPart
}

func (r *Recommendation) selected() *Option {
	if r.SelectedPartner == "" {
		return nil
	}
	return &r.Options[0]
}
