package routing

import "github.com/tuannm99/podzone/internal/backoffice/domain/shared"

// PartnerRoutingProfile keeps costs as the text Partner has. They are read as USD.
type PartnerRoutingProfile struct {
	ID                    string
	Code                  string
	Name                  string
	PartnerType           string
	Status                string
	SupportedProductTypes []string
	SupportedRegions      []string
	SLADays               int32
	RoutingPriority       int32
	BaseFulfillmentCost   string
	ShippingCostRules     []PartnerShippingCostRule
}

type PartnerShippingCostRule struct {
	Region string
	Cost   string
}

// RoutingPartnerOption is one partner with what it would cost for all the lines.
type RoutingPartnerOption struct {
	Partner         PartnerRoutingProfile
	Eligible        bool
	Reason          string
	FulfillmentCost shared.Money
	ShippingCost    shared.Money
	Margin          shared.Money
}

type RoutedOrderRecommendation struct {
	ProductTitle string
	ProductType  string
	ShipRegion   string
	// SelectedPartner is empty when no partner can take the whole order. Parts then
	// say how it would be split.
	SelectedPartner   string
	BlockedReasonCode string
	BlockedReason     string
	Summary           string
	Options           []RoutingPartnerOption
	Parts             []RoutingPart
}

func (r *RoutedOrderRecommendation) selected() *RoutingPartnerOption {
	if r.SelectedPartner == "" {
		return nil
	}
	return &r.Options[0]
}
