package orders

import (
	"slices"
	"strings"
	"time"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

// Why a fulfillment follows another one.
const (
	ReplacePrintedAgain = "printed_again"
	ReplaceOtherPartner = "other_partner"
)

// ReplaceReasons are these.
var ReplaceReasons = []string{ReplacePrintedAgain, ReplaceOtherPartner}

const issuePartnerDelay = "partner_delay"

// AskedAgain is a line of shipped work that is to be printed once more.
type AskedAgain struct {
	LineID   string
	Quantity int
}

// LinesAgain are the lines of a second print: what was asked for, without a price, as the buyer paid already. ids are
// those of lines. The answer has the place of each in lines.
func LinesAgain(ids []string, lines []Line, asked []AskedAgain) ([]int, []Line, error) {
	if len(asked) == 0 {
		return nil, nil, wrong("lines", "choose what to print again")
	}
	places, again := make([]int, 0, len(asked)), make([]Line, 0, len(asked))
	for _, one := range asked {
		at := slices.Index(ids, one.LineID)
		switch {
		case at < 0 || slices.Contains(places, at):
			return nil, nil, wrong("lines", "must be lines of this work, each once")
		case one.Quantity < 1 || one.Quantity > lines[at].Quantity:
			return nil, nil, wrong("lines", "print at least one piece, and no more than were ordered")
		}
		line := lines[at]
		free := money.Zero(line.UnitPrice.Currency())
		line.Quantity, line.UnitPrice, line.Discount = one.Quantity, free, free
		places, again = append(places, at), append(again, line)
	}
	return places, again, nil
}

// MayPrintAgain refuses a second print of work that did not leave, or that has no issue now. So the same issue cannot
// print twice.
func (f *Fulfillment) MayPrintAgain() error {
	switch {
	case f.IsCancelled():
		return refuseCancelled()
	case f.Status != StatusShipped:
		return refuse("the work was not shipped yet")
	case !f.hasOpenIssue():
		return refuse("report an issue first; the last one is resolved")
	}
	return nil
}

// PrintAgain resolves the issue with new work at the partner of option. Its cost is in the new work.
func (f *Fulfillment) PrintAgain(option Option) (*Fulfillment, error) {
	if err := f.MayPrintAgain(); err != nil {
		return nil, err
	}
	f.IssueStatus, f.IssueResolution = IssueResolved, ResolutionReprint
	return f.follower(option, money.Zero(f.Total.Currency())), nil
}

// ChangePartner gives work that was not shipped to another partner. Work that did not start changes in place, and the
// answer is nil. Work that started ends with what its partner asks for, and the answer goes on for the buyer.
func (f *Fulfillment) ChangePartner(option Option, reason, cost string, now time.Time) (*Fulfillment, error) {
	switch {
	case f.IsCancelled():
		return nil, refuseCancelled()
	case f.Status == StatusShipped:
		return nil, refuse("the order was shipped already; print it again instead")
	case f.Status == StatusRoutingBlocked:
		return nil, refuse("the work is blocked; choose a partner for it")
	case f.PartnerID == option.Partner.ID:
		return nil, refuse(option.Partner.Name + " has this work already")
	}
	if f.hasOpenIssue() && f.IssueType == issuePartnerDelay {
		f.IssueStatus = IssueResolved
	}
	if f.Status == StatusQueued {
		f.give(option)
		return nil, nil //nolint:nilnil // The same work goes on.
	}
	if strings.TrimSpace(reason) == "" {
		return nil, wrong("reason", "say why the work goes to another partner")
	}
	next := f.follower(option, f.Total)
	if f.hasOpenIssue() || above0(f.issueRefund()) {
		next.IssueType, next.IssueStatus = f.IssueType, f.IssueStatus
		next.IssueResolution, next.IssueNotes = f.IssueResolution, f.IssueNotes
		next.IssueRefund = f.issueRefund()
		next.countMargin()
	}
	if err := f.Cancel(reason, cost, now); err != nil {
		return nil, err
	}
	f.Total, f.IssueRefund = money.Zero(f.Total.Currency()), money.Zero(f.Total.Currency())
	return next, nil
}

// follower is new work at the partner of option, for which the buyer pays total.
func (f *Fulfillment) follower(option Option, total money.Money) *Fulfillment {
	none := money.Zero(total.Currency())
	next := &Fulfillment{
		Status: StatusQueued, Total: total, IssueCost: none, IssueRefund: none, IssueResolution: ResolutionMonitor,
		ShipmentStatus: ShipmentAwaitingLabel, SettlementStatus: SettlementPending,
	}
	next.give(option)
	return next
}

// give puts the partner and its costs on work that it did not start.
func (f *Fulfillment) give(option Option) {
	currency := f.Total.Currency()
	f.PartnerID = option.Partner.ID
	f.Summary = "Chosen by hand: " + option.Reason
	f.FulfillmentCost = option.FulfillmentCost.In(currency)
	f.ShippingCost = option.ShippingCost.In(currency)
	f.countMargin()
}
