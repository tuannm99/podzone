package orders

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

// States of a fulfillment.
const (
	StatusQueued         = "queued"
	StatusRoutingBlocked = "routing_blocked"
	StatusInProduction   = "in_production"
	StatusShipped        = "shipped"
	StatusCancelled      = "cancelled"
)

// States of an issue.
const (
	IssueOpen      = "open"
	IssueEscalated = "escalated"
	IssueResolved  = "resolved"
)

// States of a shipment.
const (
	ShipmentAwaitingLabel = "awaiting_label"
	ShipmentLabelReady    = "label_ready"
	ShipmentInTransit     = "in_transit"
	ShipmentDelivered     = "delivered"
	ShipmentDeliveryIssue = "delivery_issue"
)

// A settlement starts as pending. It is reconciled when both sides agree on what is asked for.
const (
	SettlementPending    = "pending"
	SettlementReconciled = "reconciled"
)

// ResolutionMonitor is where the handling of an issue starts.
const ResolutionMonitor = "monitor"

// ResolutionRefund needs an amount for the buyer.
const ResolutionRefund = "refund"

// The values that a person can choose.
var (
	Statuses           = []string{StatusQueued, StatusRoutingBlocked, StatusInProduction, StatusShipped, StatusCancelled}
	IssueTypes         = []string{"artwork_issue", "partner_delay", "address_hold", "reprint_request"}
	IssueStatuses      = []string{IssueOpen, IssueEscalated, IssueResolved}
	IssueResolutions   = []string{ResolutionMonitor, "reprint", ResolutionRefund, "carrier_claim", "address_retry"}
	SettlementStatuses = []string{SettlementPending, SettlementReconciled, "paid", "disputed"}
	ShipmentStatuses   = []string{
		ShipmentAwaitingLabel, ShipmentLabelReady, ShipmentInTransit, ShipmentDelivered, ShipmentDeliveryIssue,
	}
)

// Fulfillment is the work of one partner for an order, with its shipment, its issue and its settlement.
type Fulfillment struct {
	PartnerID   string
	Status      string
	BlockCode   string
	BlockReason string
	Summary     string

	CancelReason string
	CancelledAt  *time.Time

	// Total is the price of its lines after the discount. The buyer does not pay it for cancelled work.
	Total           money.Money
	FulfillmentCost money.Money
	ShippingCost    money.Money
	// IssueCost is what an issue costs the store, and IssueRefund what its buyer gets back. Work from before has none.
	IssueCost   money.Money
	IssueRefund money.Money
	// Margin is unknown while one of the costs is.
	Margin money.Money

	IssueType       string
	IssueStatus     string
	IssueResolution string
	IssueNotes      string

	ShipmentStatus string
	Carrier        string
	TrackingNumber string
	TrackingURL    string
	ShipmentNotes  string
	ShippedAt      *time.Time
	DeliveredAt    *time.Time

	SettlementStatus string
	SettlementNotes  string
}

// NewFulfillment starts the work on one part of an order.
func NewFulfillment(order *Order, part RoutingPart) *Fulfillment {
	f := &Fulfillment{
		Status:           StatusQueued,
		Summary:          part.Summary,
		Total:            money.Zero(order.Currency),
		FulfillmentCost:  part.FulfillmentCost.In(order.Currency),
		ShippingCost:     part.ShippingCost.In(order.Currency),
		IssueCost:        money.Zero(order.Currency),
		IssueRefund:      money.Zero(order.Currency),
		IssueResolution:  ResolutionMonitor,
		ShipmentStatus:   ShipmentAwaitingLabel,
		SettlementStatus: SettlementPending,
	}
	for _, index := range part.Lines {
		f.Total = f.Total.Add(order.Lines[index].Revenue())
	}
	if part.Partner == nil {
		f.Status, f.BlockCode, f.BlockReason = StatusRoutingBlocked, part.BlockCode, part.BlockReason
	} else {
		f.PartnerID = part.Partner.ID
	}
	f.countMargin()
	return f
}

// Advance moves the work one step on: into production, then shipped.
func (f *Fulfillment) Advance() error {
	if f.IsCancelled() {
		return refuseCancelled()
	}
	if f.hasOpenIssue() {
		return refuse("resolve the issue first")
	}
	switch f.Status {
	case StatusRoutingBlocked:
		return refuse("choose a partner first")
	case StatusQueued:
		f.Status = StatusInProduction
	case StatusInProduction:
		f.Status = StatusShipped
	default:
		return refuse("the order was shipped already")
	}
	return nil
}

// Cancel ends the work. cost is what the partner still asks for, and empty means nothing.
func (f *Fulfillment) Cancel(reason, cost string, now time.Time) error {
	switch {
	case f.IsCancelled():
		return refuseCancelled()
	case f.Status == StatusShipped:
		return refuse("the order was shipped already; report an issue instead")
	}
	reason, err := cancelReason(reason)
	if err != nil {
		return err
	}
	asked, err := amountOrZero("fulfillmentCost", cost, f.Total.Currency())
	if err != nil {
		return err
	}
	if f.PartnerID == "" && asked != money.Zero(f.Total.Currency()) {
		return wrong("fulfillmentCost", "no partner works on this, so there is no cost")
	}
	f.Status, f.BlockCode, f.BlockReason = StatusCancelled, "", ""
	f.CancelReason, f.CancelledAt = reason, &now
	f.FulfillmentCost, f.ShippingCost = asked, money.Zero(f.Total.Currency())
	if f.hasOpenIssue() {
		f.IssueStatus = IssueResolved
	}
	if asked == money.Zero(f.Total.Currency()) {
		f.SettlementStatus = SettlementReconciled
	}
	f.countMargin()
	return nil
}

func cancelReason(raw string) (string, error) {
	reason := strings.TrimSpace(raw)
	switch {
	case reason == "":
		return "", wrong("cancelReason", "say why it is cancelled")
	case len([]rune(reason)) > maxReasonChars:
		return "", wrong("cancelReason", fmt.Sprintf("the reason takes at most %d characters", maxReasonChars))
	}
	return reason, nil
}

// CancelAll ends the work of an order that no partner has started. With work in production each partner has
// a cost of its own, so a person cancels these one by one.
func CancelAll(parts []*Fulfillment, reason string, now time.Time) error {
	if OrderStatus(parts) == OrderCancelled {
		return refuse("the order was cancelled already")
	}
	for _, part := range parts {
		if part.Status == StatusInProduction || part.Status == StatusShipped {
			return refuse("a partner works on it already; cancel the parts one by one")
		}
	}
	for _, part := range parts {
		if part.IsCancelled() {
			continue
		}
		if err := part.Cancel(reason, "", now); err != nil {
			return err
		}
	}
	return nil
}

// IsCancelled tells whether the work was ended before it was shipped.
func (f *Fulfillment) IsCancelled() bool { return f.Status == StatusCancelled }

func refuseCancelled() error { return refuse("the work was cancelled") }

// Reroute gives blocked work to a partner that a person chose.
func (f *Fulfillment) Reroute(option Option) error {
	if f.Status != StatusRoutingBlocked {
		return refuse("only a blocked order can be given to another partner")
	}
	currency := f.Total.Currency()
	f.Status, f.BlockCode, f.BlockReason = StatusQueued, "", ""
	f.PartnerID = option.Partner.ID
	f.Summary = "Chosen by hand: " + option.Reason
	f.FulfillmentCost = option.FulfillmentCost.In(currency)
	f.ShippingCost = option.ShippingCost.In(currency)
	f.countMargin()
	return nil
}

// OpenIssue reports a problem. The work stops until it is resolved.
func (f *Fulfillment) OpenIssue(issueType string) error {
	if f.IsCancelled() {
		return refuseCancelled()
	}
	if !slices.Contains(IssueTypes, issueType) {
		return wrong("issueType", "this is not a type of issue")
	}
	if f.hasOpenIssue() {
		return refuse("the order has an issue that is not resolved")
	}
	f.IssueType, f.IssueStatus = issueType, IssueOpen
	return nil
}

// SetIssueStatus escalates or resolves the issue.
func (f *Fulfillment) SetIssueStatus(status string) error {
	switch {
	case !slices.Contains(IssueStatuses, status):
		return wrong("issueStatus", "this is not a status of an issue")
	case f.IsCancelled():
		return refuseCancelled()
	case f.IssueType == "":
		return refuse("the order has no issue")
	case f.IssueStatus == IssueResolved && status != IssueResolved:
		return refuse("a resolved issue cannot be reopened; report a new one")
	}
	f.IssueStatus = status
	return nil
}

// HandleIssue records what an issue costs, what the buyer gets back, and what is done about it. MayRefund has to look
// at the order after it.
func (f *Fulfillment) HandleIssue(cost, refund, resolution, notes string) error {
	if f.IsCancelled() {
		return refuseCancelled()
	}
	if f.IssueType == "" && f.ShipmentStatus != ShipmentDeliveryIssue {
		return refuse("the order has no issue")
	}
	amount, err := knownAmount("issueCost", cost, f.Total.Currency())
	if err != nil {
		return err
	}
	if !slices.Contains(IssueResolutions, resolution) {
		return wrong("issueResolution", "this is not a way to resolve an issue")
	}
	back, err := amountOrZero("issueRefund", refund, f.Total.Currency())
	if err != nil {
		return err
	}
	if resolution == ResolutionRefund && !above0(back) {
		return wrong("issueRefund", "say how much the buyer gets back")
	}
	f.IssueCost, f.IssueRefund = amount, back
	f.IssueResolution, f.IssueNotes = resolution, strings.TrimSpace(notes)
	f.countMargin()
	return nil
}

// Shipment is what a person or a partner says about the parcel. It replaces what was known.
type Shipment struct {
	Status         string
	Carrier        string
	TrackingNumber string
	TrackingURL    string
	Notes          string
}

// Ship records the shipment. A parcel that is on its way makes the work shipped.
func (f *Fulfillment) Ship(shipment Shipment, now time.Time) error {
	carrier := strings.TrimSpace(shipment.Carrier)
	link := strings.TrimSpace(shipment.TrackingURL)
	moving := shipment.Status == ShipmentInTransit || shipment.Status == ShipmentDelivered
	beforeLabel := shipment.Status == ShipmentAwaitingLabel || shipment.Status == ShipmentLabelReady
	switch {
	case f.IsCancelled():
		return refuseCancelled()
	case !slices.Contains(ShipmentStatuses, shipment.Status):
		return wrong("shipmentStatus", "this is not a status of a shipment")
	case f.PartnerID == "" && (moving || shipment.Status == ShipmentLabelReady):
		return refuse("choose a partner before shipping")
	case f.ShippedAt != nil && beforeLabel:
		return refuse("the order was shipped already; its shipment cannot go back to the label")
	case moving && carrier == "":
		return wrong("carrier", "a carrier is required for this status")
	case link != "" && !isWebURL(link):
		return wrong("trackingUrl", "must be a link that starts with http:// or https://")
	}
	f.ShipmentStatus = shipment.Status
	f.Carrier = carrier
	f.TrackingNumber = strings.TrimSpace(shipment.TrackingNumber)
	f.TrackingURL = link
	f.ShipmentNotes = strings.TrimSpace(shipment.Notes)
	if moving {
		f.Status = StatusShipped
		if f.ShippedAt == nil {
			f.ShippedAt = &now
		}
	}
	switch {
	case shipment.Status != ShipmentDelivered:
		f.DeliveredAt = nil
	case f.DeliveredAt == nil:
		f.DeliveredAt = &now
	}
	return nil
}

// Settle records what the partner asks for its work.
func (f *Fulfillment) Settle(fulfillmentCost, shippingCost, status, notes string) error {
	work, err := knownAmount("fulfillmentCost", fulfillmentCost, f.Total.Currency())
	if err != nil {
		return err
	}
	shipping, err := knownAmount("shippingCost", shippingCost, f.Total.Currency())
	if err != nil {
		return err
	}
	if !slices.Contains(SettlementStatuses, status) {
		return wrong("settlementStatus", "this is not a status of a settlement")
	}
	f.FulfillmentCost, f.ShippingCost = work, shipping
	f.SettlementStatus, f.SettlementNotes = status, strings.TrimSpace(notes)
	f.countMargin()
	return nil
}

func (f *Fulfillment) hasOpenIssue() bool {
	return f.IssueStatus == IssueOpen || f.IssueStatus == IssueEscalated
}

func (f *Fulfillment) countMargin() {
	// The shipping that goes back is not in the income of a parcel. See OrderMargin.
	income := f.Total.Sub(least(f.issueRefund(), f.Total))
	if f.IsCancelled() {
		income = money.Zero(f.Total.Currency())
	}
	f.Margin = income.Sub(f.FulfillmentCost).Sub(f.ShippingCost).Sub(f.IssueCost)
}

func (f *Fulfillment) issueRefund() money.Money {
	if !f.IssueRefund.IsKnown() {
		return money.Zero(f.Total.Currency())
	}
	return f.IssueRefund
}

// States of an order. They follow from its fulfillments.
const (
	OrderNeedsAttention   = "needs_attention"
	OrderQueued           = "queued"
	OrderInProduction     = "in_production"
	OrderPartiallyShipped = "partially_shipped"
	OrderShipped          = "shipped"
	OrderCancelled        = "cancelled"
)

// OrderStatuses lists the states of an order.
var OrderStatuses = []string{
	OrderNeedsAttention, OrderQueued, OrderInProduction, OrderPartiallyShipped, OrderShipped, OrderCancelled,
}

// OrderStatus is the status of an order with these fulfillments. Cancelled ones do not count while there
// are others.
func OrderStatus(parts []*Fulfillment) string {
	shipped, inProduction, cancelled := 0, 0, 0
	for _, part := range parts {
		switch {
		case part.Status == StatusRoutingBlocked || part.hasOpenIssue():
			return OrderNeedsAttention
		case part.IsCancelled():
			cancelled++
		case part.Status == StatusShipped:
			shipped++
		case part.Status == StatusInProduction:
			inProduction++
		}
	}
	switch {
	case cancelled > 0 && cancelled == len(parts):
		return OrderCancelled
	case shipped > 0 && shipped+cancelled == len(parts):
		return OrderShipped
	case shipped > 0:
		return OrderPartiallyShipped
	case inProduction > 0:
		return OrderInProduction
	default:
		return OrderQueued
	}
}

// OrderMargin adds the shipping the buyer paid to the margins of the fulfillments. Tax is not revenue.
// The shipping of a cancelled order goes back to the buyer, and issues can give a part of it back. One unknown margin
// makes it unknown.
func OrderMargin(shippingCharged money.Money, parts []*Fulfillment) money.Money {
	margin := shippingCharged.Sub(least(refundBeyondPrice(shippingCharged.Currency(), parts), shippingCharged))
	if OrderStatus(parts) == OrderCancelled {
		margin = money.Zero(shippingCharged.Currency())
	}
	for _, part := range parts {
		margin = margin.Add(part.Margin)
	}
	return margin
}

// OrderRefund is what goes back to the buyer: the price of the cancelled lines, what was promised for issues, and the
// shipping and the tax when nothing is left. The tax of single lines is not known.
func OrderRefund(shippingCharged, tax money.Money, parts []*Fulfillment) money.Money {
	refund := refundBeyondPrice(shippingCharged.Currency(), parts)
	if OrderStatus(parts) == OrderCancelled {
		refund = shippingCharged.Add(tax)
	}
	for _, part := range parts {
		if part.IsCancelled() {
			refund = refund.Add(part.Total)
		} else {
			refund = refund.Add(least(part.issueRefund(), part.Total))
		}
	}
	return refund
}

// MayRefund refuses more for the issues of an order than the buyer paid. Each parcel has its price, and all share the
// shipping and the tax. So no cancellation that comes later can bring the refund above the total.
func MayRefund(shippingCharged, tax money.Money, parts []*Fulfillment) error {
	beyond := refundBeyondPrice(shippingCharged.Currency(), parts)
	if more, ok := beyond.Compare(shippingCharged.Add(tax)); ok && more > 0 {
		return wrong("issueRefund", "is more than the buyer paid")
	}
	return nil
}

// refundBeyondPrice is what the issues give back above the prices of their parcels.
func refundBeyondPrice(currency string, parts []*Fulfillment) money.Money {
	beyond := money.Zero(currency)
	for _, part := range parts {
		beyond = beyond.Add(part.issueRefund().Sub(least(part.issueRefund(), part.Total)))
	}
	return beyond
}

func least(a, b money.Money) money.Money {
	if order, ok := a.Compare(b); ok && order > 0 {
		return b
	}
	return a
}

func knownAmount(field, raw, currency string) (money.Money, error) {
	amount, err := money.ParseAmount(raw, currency)
	if err != nil {
		return money.Money{}, wrong(field, "the amount "+err.Error())
	}
	return amount, nil
}

func isWebURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https")
}
