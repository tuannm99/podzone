package ordering

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
)

type recommendInput struct {
	StoreID  uuid.UUID   `json:"storeId"`
	Country  string      `json:"country"`
	Lines    []lineInput `json:"lines"`
	Discount amount      `json:"discount"`
}

// option is one partner with what it would cost. An amount is null when it is unknown. problem is a block code
// and detail what it is about, so that a page can say it in the language of the reader. reason says it in English.
type option struct {
	PartnerID       string   `json:"partnerId"`
	Partner         string   `json:"partner"`
	Eligible        bool     `json:"eligible"`
	Reason          string   `json:"reason"`
	Problem         optional `json:"problem"`
	Detail          optional `json:"detail"`
	SLADays         int32    `json:"slaDays"`
	RoutingPriority int32    `json:"routingPriority"`
	FulfillmentCost amount   `json:"fulfillmentCost"`
	ShippingCost    amount   `json:"shippingCost"`
	Margin          amount   `json:"margin"`
}

// part is what one partner would make. partnerId is null for the lines that nobody can make.
type part struct {
	PartnerID   optional `json:"partnerId"`
	Partner     optional `json:"partner"`
	Lines       []int    `json:"lines"`
	Margin      amount   `json:"margin"`
	BlockCode   optional `json:"blockCode"`
	BlockReason optional `json:"blockReason"`
	Summary     string   `json:"summary"`
}

type recommendation struct {
	Currency string   `json:"currency"`
	Subtotal amount   `json:"subtotal"`
	Summary  string   `json:"summary"`
	Options  []option `json:"options"`
	Parts    []part   `json:"parts"`
}

// recommend says what place would do, and changes nothing.
func (s service) recommend(ctx context.Context, a *action.Ctx, in recommendInput) (recommendation, error) {
	country := strings.ToUpper(strings.TrimSpace(in.Country))
	if !orders.IsCountryCode(country) {
		return recommendation{}, action.Invalid("country", "must be a two-letter code such as US")
	}
	lines, err := orders.CheckLines(ordered(in.Lines))
	if err != nil {
		return recommendation{}, asError(err)
	}
	currency, routed, _, err := variantLines(ctx, a, in.StoreID, lines)
	if err != nil {
		return recommendation{}, err
	}
	order, err := orders.New(orders.Request{Discount: string(in.Discount)}, currency, plain(routed))
	if err != nil {
		return recommendation{}, asError(err)
	}
	for i := range routed {
		routed[i].Line = order.Lines[i]
	}
	partners, err := partners(ctx, a)
	if err != nil {
		return recommendation{}, err
	}
	found := orders.Recommend(routed, orders.DestinationForCountry(country), partners)
	out := recommendation{
		Currency: currency, Subtotal: amountOf(order.Subtotal()), Summary: found.Summary,
		Options: options(found.Options, currency), Parts: []part{},
	}
	for _, p := range found.Parts {
		one := part{
			Lines: p.Lines, Margin: amountOf(p.Margin),
			BlockCode: optional(p.BlockCode), BlockReason: optional(p.BlockReason), Summary: p.Summary,
		}
		if p.Partner != nil {
			one.PartnerID, one.Partner = optional(p.Partner.ID), optional(p.Partner.Name)
		}
		out.Parts = append(out.Parts, one)
	}
	return out, nil
}

// options leaves out a cost in another currency, because nothing is converted.
func options(found []orders.Option, currency string) []option {
	out := make([]option, 0, len(found))
	for _, o := range found {
		out = append(out, option{
			PartnerID: o.Partner.ID, Partner: o.Partner.Name, Eligible: o.Eligible, Reason: o.Reason,
			Problem: optional(o.Problem), Detail: optional(o.Detail),
			SLADays: o.Partner.SLADays, RoutingPriority: o.Partner.RoutingPriority,
			FulfillmentCost: amountOf(o.FulfillmentCost.In(currency)),
			ShippingCost:    amountOf(o.ShippingCost.In(currency)),
			Margin:          amountOf(o.Margin),
		})
	}
	return out
}

// partnerOptions compares the partners for a fulfillment, for the one who routes it by hand.
func (s service) partnerOptions(ctx context.Context, a *action.Ctx) (any, error) {
	var in struct {
		// Lines are those of a second print. Empty means the work as it is.
		Lines []againInput `json:"lines"`
	}
	if err := a.Decode(&in); err != nil {
		return nil, err
	}
	var data fulfillmentData
	if err := a.LoadRecord(ctx, &data); err != nil {
		return nil, err
	}
	lines, partners, err := routing(ctx, a, data)
	if err != nil {
		return nil, err
	}
	if len(in.Lines) > 0 {
		stored, err := storedLines(ctx, a)
		if err != nil {
			return nil, err
		}
		if _, lines, err = linesAgain(stored, data.Currency, in.Lines); err != nil {
			return nil, asError(err)
		}
	}
	found := orders.Recommend(lines, orders.DestinationForCountry(data.Country), partners)
	return map[string]any{"currency": data.Currency, "options": options(found.Options, data.Currency)}, nil
}

func routing(
	ctx context.Context, a *action.Ctx, data fulfillmentData,
) ([]orders.RoutingLine, []orders.Partner, error) {
	lines, err := linesOf(ctx, a, "fulfillmentId", a.ID, data.Currency)
	if err != nil {
		return nil, nil, err
	}
	routed := make([]orders.RoutingLine, 0, len(lines))
	for _, line := range lines {
		routed = append(routed, orders.RoutingLine{Line: line})
	}
	partners, err := partners(ctx, a)
	return routed, partners, err
}

// reroute gives blocked work to a partner.
func reroute(ctx context.Context, a *action.Ctx, work *work, in struct {
	PartnerID string `json:"partnerId"`
},
) error {
	lines, partners, err := routing(ctx, a, work.data)
	if err != nil {
		return err
	}
	option, err := orders.EvaluatePartner(
		in.PartnerID, lines, orders.DestinationForCountry(work.data.Country), partners,
	)
	if err != nil {
		return err
	}
	if err := work.Reroute(*option); err != nil {
		return err
	}
	// A date that a person set stays: it may be a promise to the buyer.
	if work.data.ShipBy == nil {
		work.data.ShipBy = orders.DueBy(now(), option.Partner.SLADays)
	}
	return nil
}
