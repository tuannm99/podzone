package ordering

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

type marginsInput struct {
	Country string `json:"country"`
}

// variantMargin is what one piece of a variant would bring in, sent alone. An amount is null when it is unknown.
type variantMargin struct {
	VariantID string `json:"variantId"`
	// PartnerID is the best partner, also when it makes a loss. It is null when nobody makes the variant, and
	// blockCode says why.
	PartnerID       optional `json:"partnerId"`
	Partner         optional `json:"partner"`
	FulfillmentCost amount   `json:"fulfillmentCost"`
	ShippingCost    amount   `json:"shippingCost"`
	Margin          amount   `json:"margin"`
	BlockCode       optional `json:"blockCode"`
}

type margins struct {
	Currency string          `json:"currency"`
	Variants []variantMargin `json:"variants"`
}

// margins says what each active variant would earn with the partners of today. It changes nothing, and works
// before the product is sold.
func (s service) margins(ctx context.Context, a *action.Ctx, product productData, in marginsInput) (margins, error) {
	country := strings.ToUpper(strings.TrimSpace(in.Country))
	if !orders.IsCountryCode(country) {
		return margins{}, action.Invalid("country", "must be a two-letter code such as US")
	}
	variants, err := records.All[variantData](ctx, a.Records, a.RC, entities.Variants, entities.VariantSKU,
		[2]string{entities.VariantProduct, a.ID.String()}, [2]string{entities.Status, entities.Active})
	if err != nil {
		return margins{}, err
	}
	partners, err := partners(ctx, a)
	if err != nil {
		return margins{}, err
	}
	destination := orders.DestinationForCountry(country)
	out := margins{Currency: product.Currency, Variants: make([]variantMargin, 0, len(variants))}
	for _, variant := range variants {
		line := routingLine(variant.ID, variant.Data, product, 1)
		line.Discount = money.Zero(product.Currency)
		out.Variants = append(out.Variants, marginOf(variant.ID, orders.Recommend(
			[]orders.RoutingLine{line}, destination, partners,
		), product.Currency))
	}
	return out, nil
}

func marginOf(variant uuid.UUID, found *orders.Recommendation, currency string) variantMargin {
	out := variantMargin{VariantID: variant.String()}
	if len(found.Options) == 0 || !found.Options[0].Eligible {
		out.BlockCode = optional(found.BlockedReasonCode)
		return out
	}
	// The best comes first. An order would not choose it by itself when it makes a loss, but it is what a person
	// wants to see here.
	best := found.Options[0]
	out.PartnerID, out.Partner = optional(best.Partner.ID), optional(best.Partner.Name)
	out.FulfillmentCost = amountOf(best.FulfillmentCost.In(currency))
	out.ShippingCost = amountOf(best.ShippingCost.In(currency))
	out.Margin = amountOf(best.Margin)
	return out
}
