package routing

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
)

const (
	BlockCodeNegativeMargin     = "negative_margin"
	BlockCodeNoPartner          = "no_partner_profile"
	BlockCodeUnsupportedProduct = "unsupported_product"
	BlockCodeUnsupportedRegion  = "unsupported_region"
	BlockCodeInactivePartner    = "inactive_partner"
	BlockCodeNoEligiblePartner  = "no_eligible_partner"
)

// RoutingLine is an order line as routing sees it.
type RoutingLine struct {
	orderctx.Line
	PreferredPartnerID string
}

// RoutingPart is a set of lines that go together. Partner is nil when nobody can
// make them, and the block says why.
type RoutingPart struct {
	Partner         *PartnerRoutingProfile
	Lines           []int
	FulfillmentCost shared.Money
	ShippingCost    shared.Money
	Margin          shared.Money
	BlockCode       string
	BlockReason     string
	Summary         string
}

// PlanRouting divides the lines between partners. One partner takes the whole
// order if it can without a loss. Otherwise each line is routed alone, lines with
// the same partner go together, and lines that nobody can make form one blocked
// part.
func PlanRouting(lines []RoutingLine, destination Destination, partners []PartnerRoutingProfile) []RoutingPart {
	whole := recommend(lines, destination, partners)
	if whole.SelectedPartner != "" || len(lines) == 1 {
		return []RoutingPart{newRoutingPart(whole, allIndexes(lines))}
	}

	parts := make([]RoutingPart, 0, len(lines))
	var blocked RoutingPart
	for index := range lines {
		alone := recommend(lines[index:index+1], destination, partners)
		option := alone.selected()
		if option == nil {
			blocked.Lines = append(blocked.Lines, index)
			if blocked.BlockCode == "" {
				blocked.BlockCode = alone.BlockedReasonCode
			}
			if !strings.Contains(blocked.BlockReason, alone.BlockedReason) {
				blocked.BlockReason = joinNonEmpty("; ", blocked.BlockReason, alone.BlockedReason)
			}
			continue
		}
		part := slices.IndexFunc(parts, func(part RoutingPart) bool { return part.Partner.ID == option.Partner.ID })
		if part < 0 {
			part = len(parts)
			parts = append(parts, RoutingPart{Partner: &option.Partner})
		}
		parts[part].Lines = append(parts[part].Lines, index)
	}
	for index := range parts {
		part := &parts[index]
		selected := make([]RoutingLine, 0, len(part.Lines))
		for _, line := range part.Lines {
			selected = append(selected, lines[line])
		}
		option := evaluatePartner(*part.Partner, selected, destination)
		part.FulfillmentCost = option.FulfillmentCost
		part.ShippingCost = option.ShippingCost
		part.Margin = option.Margin
		part.Summary = fmt.Sprintf(
			"No single partner can make the whole order. %s makes %d of %d lines with expected margin %s.",
			part.Partner.Name, len(part.Lines), len(lines), option.Margin.Format(),
		)
	}
	if len(blocked.Lines) > 0 {
		blocked.Summary = "No active partner can make these lines."
		parts = append(parts, blocked)
	}
	return parts
}

// Recommend compares the partners for all lines together and adds the parts the
// order would be split into.
func Recommend(
	lines []RoutingLine,
	destination Destination,
	partners []PartnerRoutingProfile,
) *RoutedOrderRecommendation {
	recommendation := recommend(lines, destination, partners)
	recommendation.Parts = PlanRouting(lines, destination, partners)
	return recommendation
}

// EvaluatePreferredPartner is for an operator who routes a blocked order by hand.
// It allows a loss, but not a partner that cannot do the work.
func EvaluatePreferredPartner(
	preferred string,
	lines []RoutingLine,
	destination Destination,
	partners []PartnerRoutingProfile,
) (*RoutingPartnerOption, error) {
	for _, partner := range partners {
		if partner.ID != preferred && !strings.EqualFold(partner.Name, preferred) &&
			!strings.EqualFold(partner.Code, preferred) {
			continue
		}
		option := evaluatePartner(partner, lines, destination)
		if !option.Eligible {
			return nil, &shared.PreconditionError{
				Message: fmt.Sprintf("preferred partner %s is not eligible: %s", partner.Name, option.Reason),
			}
		}
		return &option, nil
	}
	return nil, shared.NewFieldError("preferredPartner", "the preferred partner is not an active partner")
}

func recommend(
	lines []RoutingLine,
	destination Destination,
	partners []PartnerRoutingProfile,
) *RoutedOrderRecommendation {
	options := make([]RoutingPartnerOption, 0, len(partners))
	for _, partner := range partners {
		options = append(options, evaluatePartner(partner, lines, destination))
	}
	preferredID := sharedPreferredPartner(lines)
	slices.SortStableFunc(options, func(left, right RoutingPartnerOption) int {
		return compareOptions(left, right, preferredID)
	})

	copied := make([]orderctx.Line, 0, len(lines))
	for _, line := range lines {
		copied = append(copied, line.Line)
	}
	recommendation := &RoutedOrderRecommendation{
		ProductTitle: SummarizeTitle(copied),
		ProductType:  strings.Join(productTypes(lines), ", "),
		ShipRegion:   destination.label,
		Options:      options,
	}
	if len(options) > 0 && options[0].rank() <= rankUnknownMargin {
		best := options[0]
		recommendation.SelectedPartner = best.Partner.Name
		recommendation.Summary = summarizeSelection(best, preferredID)
		return recommendation
	}
	recommendation.BlockedReasonCode, recommendation.BlockedReason = blockReason(options)
	recommendation.Summary = fmt.Sprintf(
		"No partner selected for %s to %s: %s.",
		orFallback(recommendation.ProductType, "the products"),
		orFallback(destination.label, "the address"),
		recommendation.BlockedReason,
	)
	return recommendation
}

func newRoutingPart(recommendation *RoutedOrderRecommendation, indexes []int) RoutingPart {
	part := RoutingPart{
		Lines:       indexes,
		BlockCode:   recommendation.BlockedReasonCode,
		BlockReason: recommendation.BlockedReason,
		Summary:     recommendation.Summary,
	}
	if option := recommendation.selected(); option != nil {
		part.Partner = &option.Partner
		part.FulfillmentCost = option.FulfillmentCost
		part.ShippingCost = option.ShippingCost
		part.Margin = option.Margin
	}
	return part
}

// evaluatePartner prices all lines at one partner. Shipping counts once.
func evaluatePartner(
	partner PartnerRoutingProfile,
	lines []RoutingLine,
	destination Destination,
) RoutingPartnerOption {
	option := RoutingPartnerOption{Partner: partner}
	option.Eligible, option.Reason = partnerEligibility(partner, lines, destination)
	option.ShippingCost = shippingCost(partner, destination)
	if len(lines) == 0 {
		return option
	}

	currency := lines[0].UnitPrice.Currency()
	revenue := shared.ZeroMoney(currency)
	for index, line := range lines {
		cost := partnerCost(partner.BaseFulfillmentCost)
		if strings.TrimSpace(partner.BaseFulfillmentCost) == "" {
			cost = line.UnitBaseCost
		}
		cost = cost.MulInt(line.Quantity)
		if index == 0 {
			option.FulfillmentCost = cost
		} else {
			option.FulfillmentCost = option.FulfillmentCost.Add(cost)
		}
		revenue = revenue.Add(line.Revenue())
	}
	option.Margin = revenue.Sub(option.FulfillmentCost).Sub(option.ShippingCost)
	switch {
	case !option.Margin.IsKnown():
		option.Reason += "; expected margin unavailable"
	case option.Margin.IsNegative():
		option.Reason += "; negative expected margin " + option.Margin.Format()
	default:
		option.Reason += "; expected margin " + option.Margin.Format()
	}
	return option
}

const (
	reasonInactive      = "partner is inactive"
	reasonNoProduct     = "does not support "
	reasonNoDestination = "does not ship to "
)

func partnerEligibility(
	partner PartnerRoutingProfile,
	lines []RoutingLine,
	destination Destination,
) (bool, string) {
	if partner.Status != "active" {
		return false, reasonInactive
	}
	if len(partner.SupportedProductTypes) > 0 {
		for _, productType := range productTypes(lines) {
			if !slices.ContainsFunc(partner.SupportedProductTypes, func(supported string) bool {
				return sameProductType(supported, productType)
			}) {
				return false, reasonNoProduct + productType
			}
		}
	}
	if !destination.coveredBy(partner.SupportedRegions) {
		return false, reasonNoDestination + destination.label
	}
	return true, fmt.Sprintf("eligible with priority %d and %d-day SLA", partner.RoutingPriority, partner.SLADays)
}

const (
	rankProfitable = iota
	rankUnknownMargin
	rankNegativeMargin
	rankIneligible
)

func (o RoutingPartnerOption) rank() int {
	switch {
	case !o.Eligible:
		return rankIneligible
	case !o.Margin.IsKnown():
		return rankUnknownMargin
	case o.Margin.IsNegative():
		return rankNegativeMargin
	default:
		return rankProfitable
	}
}

// compareOptions puts the better partner first. The preferred partner of the
// products wins over one with the same, or an unknown, margin.
func compareOptions(left, right RoutingPartnerOption, preferredID string) int {
	if result := cmp.Compare(left.rank(), right.rank()); result != 0 {
		return result
	}
	if result, ok := right.Margin.Compare(left.Margin); ok && result != 0 {
		return result
	}
	if preferredID != "" && left.Partner.ID != right.Partner.ID {
		switch preferredID {
		case left.Partner.ID:
			return -1
		case right.Partner.ID:
			return 1
		}
	}
	return cmp.Or(
		cmp.Compare(left.Partner.SLADays, right.Partner.SLADays),
		cmp.Compare(right.Partner.RoutingPriority, left.Partner.RoutingPriority),
		cmp.Compare(strings.ToLower(left.Partner.Name), strings.ToLower(right.Partner.Name)),
	)
}

func blockReason(options []RoutingPartnerOption) (string, string) {
	if len(options) == 0 {
		return BlockCodeNoPartner, "no active partner profile is available for routing"
	}
	if options[0].Eligible {
		return BlockCodeNegativeMargin, "all eligible partners have negative expected margin"
	}
	for _, cause := range []struct{ prefix, code, reason string }{
		{reasonNoProduct, BlockCodeUnsupportedProduct, "no partner supports the requested product type"},
		{reasonNoDestination, BlockCodeUnsupportedRegion, "no partner serves the requested shipping region"},
		{reasonInactive, BlockCodeInactivePartner, "matching partners are inactive"},
	} {
		for _, option := range options {
			if strings.HasPrefix(option.Reason, cause.prefix) {
				return cause.code, cause.reason
			}
		}
	}
	return BlockCodeNoEligiblePartner, "no eligible partner matched the routing request"
}

func summarizeSelection(option RoutingPartnerOption, preferredID string) string {
	subject := "Recommended " + option.Partner.Name
	switch {
	case preferredID == option.Partner.ID && preferredID != "":
		subject = "Preferred partner " + option.Partner.Name + " selected"
	case preferredID != "":
		subject += " over the preferred partner"
	}
	margin := "expected margin " + option.Margin.Format()
	if !option.Margin.IsKnown() {
		margin = "capability match (expected margin is unavailable)"
	}
	return fmt.Sprintf(
		"%s based on %s, %d-day SLA and routing priority %d.",
		subject, margin, option.Partner.SLADays, option.Partner.RoutingPriority,
	)
}

// shippingCost is unknown when the partner has no price for the destination. It is
// not free.
func shippingCost(partner PartnerRoutingProfile, destination Destination) shared.Money {
	for _, region := range destination.regions {
		for _, rule := range partner.ShippingCostRules {
			if normalizeLabel(rule.Region) == region {
				return partnerCost(rule.Cost)
			}
		}
	}
	return shared.Money{}
}

func partnerCost(raw string) shared.Money {
	cost, err := shared.ParseMoney(raw, shared.CurrencyUSD)
	if err != nil {
		return shared.Money{}
	}
	return cost
}

// sharedPreferredPartner is the preferred partner if all lines have the same one.
func sharedPreferredPartner(lines []RoutingLine) string {
	preferred := ""
	for index, line := range lines {
		if index > 0 && line.PreferredPartnerID != preferred {
			return ""
		}
		preferred = line.PreferredPartnerID
	}
	return preferred
}

func productTypes(lines []RoutingLine) []string {
	types := make([]string, 0, len(lines))
	for _, line := range lines {
		if line.ProductType != "" && !slices.Contains(types, line.ProductType) {
			types = append(types, line.ProductType)
		}
	}
	return types
}

// SummarizeTitle names a set of lines in lists: the first title and the number of
// the others.
func SummarizeTitle(lines []orderctx.Line) string {
	switch len(lines) {
	case 0:
		return ""
	case 1:
		return lines[0].Title
	default:
		return fmt.Sprintf("%s + %d more", lines[0].Title, len(lines)-1)
	}
}

func allIndexes(lines []RoutingLine) []int {
	indexes := make([]int, len(lines))
	for index := range lines {
		indexes[index] = index
	}
	return indexes
}

func orFallback(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func joinNonEmpty(separator string, values ...string) string {
	return strings.Join(slices.DeleteFunc(values, func(value string) bool { return value == "" }), separator)
}
