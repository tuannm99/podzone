package ordering

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

// New work in the same order: a second print for the buyer, and work that another partner goes on with. See PZEP-0089.

type againInput struct {
	LineID   string `json:"lineId"`
	Quantity int    `json:"quantity"`
}

func asked(lines []againInput) []orders.AskedAgain {
	out := make([]orders.AskedAgain, 0, len(lines))
	for _, line := range lines {
		out = append(out, orders.AskedAgain(line))
	}
	return out
}

// storedLines are the lines of the work of a.
func storedLines(ctx context.Context, a *action.Ctx) ([]records.Stored[lineData], error) {
	return records.All[lineData](ctx, a.Records, a.RC, entities.OrderLines, "position",
		[2]string{"fulfillmentId", a.ID.String()})
}

// linesAgain are the stored lines of a second print, and the same as routing sees them.
func linesAgain(
	stored []records.Stored[lineData], currency string, in []againInput,
) ([]lineData, []orders.RoutingLine, error) {
	ids, lines := make([]string, 0, len(stored)), make([]orders.Line, 0, len(stored))
	for _, line := range stored {
		ids, lines = append(ids, line.ID.String()), append(lines, line.Data.line(currency))
	}
	places, again, err := orders.LinesAgain(ids, lines, asked(in))
	if err != nil {
		return nil, nil, err
	}
	data, routed := make([]lineData, 0, len(again)), make([]orders.RoutingLine, 0, len(again))
	for i, line := range again {
		one := stored[places[i]].Data
		one.Quantity, one.UnitPrice, one.Discount = line.Quantity, amountOf(line.UnitPrice), amountOf(line.Discount)
		one.Again = true
		data, routed = append(data, one), append(routed, orders.RoutingLine{Line: line})
	}
	return data, routed, nil
}

// printAgain makes work that prints lines of shipped work once more. The buyer pays nothing for it.
func printAgain(ctx context.Context, a *action.Ctx, work *work, in struct {
	Lines     []againInput `json:"lines"`
	PartnerID string       `json:"partnerId"`
	// NewDesign prints what is approved now, for a design that was wrong.
	NewDesign bool `json:"newDesign"`
},
) error {
	if err := work.MayPrintAgain(); err != nil {
		return err
	}
	if work.data.CustomerName == orders.Removed {
		return &orders.RefusedError{Message: "the buyer was removed, so there is no address to send it to"}
	}
	stored, err := storedLines(ctx, a)
	if err != nil {
		return err
	}
	lines, routed, err := linesAgain(stored, work.data.Currency, in.Lines)
	if err != nil {
		return err
	}
	if in.NewDesign {
		if err := takeApproved(ctx, a, lines); err != nil {
			return err
		}
	}
	partners, err := partners(ctx, a)
	if err != nil {
		return err
	}
	option, err := orders.EvaluatePartner(
		in.PartnerID, routed, orders.DestinationForCountry(work.data.Country), partners)
	if err != nil {
		return err
	}
	next, err := work.PrintAgain(*option)
	if err != nil {
		return err
	}
	data := follow(a.ID, work.data, next, orders.ReplacePrintedAgain)
	data.Title, data.Pieces = orders.SummarizeTitle(plain(routed)), pieces(plain(routed))
	data.ShipBy = orders.DueBy(now(), option.Partner.SLADays)
	work.goesOn(data)
	for _, line := range lines {
		line.FulfillmentID = work.next
		work.made = append(work.made, action.New{
			Entity: entities.OrderLines, ID: action.NewID(), Data: records.Object(line),
		})
	}
	return nil
}

// takeApproved puts the designs that are approved now on lines.
func takeApproved(ctx context.Context, a *action.Ctx, lines []lineData) error {
	ids := make([]uuid.UUID, 0, len(lines))
	for _, line := range lines {
		ids = append(ids, line.VariantID)
	}
	variants, err := records.ByID[variantData](ctx, a.Records, a.RC, entities.Variants, ids)
	if err != nil {
		return err
	}
	productOf := make(map[string]uuid.UUID, len(variants))
	for id, variant := range variants {
		productOf[id.String()] = variant.ProductID
	}
	designs, err := approvedDesigns(ctx, a, productOf)
	if err != nil {
		return err
	}
	for i := range lines {
		design, approved := designs[lines[i].VariantID.String()]
		if !approved {
			return &orders.RefusedError{Message: lines[i].Title + " has no approved design"}
		}
		lines[i].RevisionID = &design
	}
	return nil
}

// changePartner gives work to another partner. The buyer hears nothing of it.
func changePartner(ctx context.Context, a *action.Ctx, work *work, in struct {
	PartnerID       string `json:"partnerId"`
	Reason          string `json:"reason"`
	FulfillmentCost amount `json:"fulfillmentCost"`
},
) error {
	lines, partners, err := routing(ctx, a, work.data)
	if err != nil {
		return err
	}
	option, err := orders.EvaluatePartner(
		in.PartnerID, lines, orders.DestinationForCountry(work.data.Country), partners)
	if err != nil {
		return err
	}
	next, err := work.ChangePartner(*option, in.Reason, string(in.FulfillmentCost), now())
	var invalid *orders.InvalidError
	if errors.As(err, &invalid) && invalid.Field == "cancelReason" {
		invalid.Field = "reason"
	}
	if err != nil {
		return err
	}
	// A date that a person set stays: it may be a promise to the buyer.
	due := work.data.ShipBy
	if due == nil {
		due = orders.DueBy(now(), option.Partner.SLADays)
	}
	if next == nil {
		work.data.ShipBy = due
		return nil
	}
	data := follow(a.ID, work.data, next, orders.ReplaceOtherPartner)
	data.Assignee, data.ShipBy, data.ResolveIssueBy = work.data.Assignee, due, work.data.ResolveIssueBy
	work.goesOn(data)
	stored, err := storedLines(ctx, a)
	if err != nil {
		return err
	}
	for _, line := range stored {
		work.moved = append(work.moved, action.Change{
			Entity: entities.OrderLines, ID: line.ID, Version: line.Version,
			Data: records.Object(struct {
				FulfillmentID uuid.UUID `json:"fulfillmentId"`
			}{work.next}),
		})
	}
	return nil
}

// follow is the record of next, which goes on for the work id.
func follow(id uuid.UUID, before fulfillmentData, next *orders.Fulfillment, why string) fulfillmentData {
	return fulfillmentData{
		StoreID: before.StoreID, OrderID: before.OrderID, Title: before.Title, CustomerName: before.CustomerName,
		Country: before.Country, Pieces: before.Pieces, Currency: before.Currency,
		Replaces: &id, ReplaceReason: optional(why),
	}.with(next)
}

// goesOn says that the record data follows the work.
func (w *work) goesOn(data fulfillmentData) {
	w.next, w.nextStatus = action.NewID(), data.Status
	w.made = append(w.made, action.New{Entity: entities.Fulfillments, ID: w.next, Data: records.Object(data)})
}

// handedOver are the parts that another partner goes on with. For the buyer they were never cancelled.
func handedOver(parts []records.Stored[fulfillmentData]) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, part := range parts {
		if part.Data.Replaces != nil && part.Data.ReplaceReason == orders.ReplaceOtherPartner {
			out[*part.Data.Replaces] = true
		}
	}
	return out
}

// isAgain tells whether the work of a is a second print, which costs the buyer nothing.
func isAgain(ctx context.Context, a *action.Ctx) (bool, error) {
	lines, err := storedLines(ctx, a)
	return len(lines) > 0 && lines[0].Data.Again, err
}
