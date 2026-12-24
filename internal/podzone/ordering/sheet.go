package ordering

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

// maxSheet is how much work one sheet has.
const maxSheet = 50

// PrintFile is what a partner prints on one side of a product.
type PrintFile struct {
	Side string `json:"side"`
	// URL needs no account, and ends after some days.
	URL string `json:"url"`
}

// Printer finds the print files of revisions of designs. media.Service is one.
type Printer interface {
	PrintFiles(ctx context.Context, a *action.Ctx, revision uuid.UUID) ([]PrintFile, error)
}

type sheetInput struct {
	IDs []uuid.UUID `json:"ids"`
}

type sheetOutput struct {
	Work []sheetWork `json:"work"`
}

type sheetWork struct {
	ID           uuid.UUID    `json:"id"`
	OrderID      uuid.UUID    `json:"orderId"`
	PartnerID    string       `json:"partnerId"`
	ShipBy       *time.Time   `json:"shipBy"`
	CustomerName string       `json:"customerName"`
	Address      sheetAddress `json:"address"`
	Lines        []sheetLine  `json:"lines"`
}

// sheetAddress leaves out the email, which no partner needs.
type sheetAddress struct {
	Line1      string `json:"line1"`
	Line2      string `json:"line2"`
	City       string `json:"city"`
	Region     string `json:"region"`
	PostalCode string `json:"postalCode"`
	Country    string `json:"country"`
	Phone      string `json:"phone"`
}

type sheetLine struct {
	SKU      string      `json:"sku"`
	Title    string      `json:"title"`
	Color    string      `json:"color"`
	Size     string      `json:"size"`
	Quantity int         `json:"quantity"`
	Files    []PrintFile `json:"files"`
}

// sheet is what a partner needs to make and send the work, in the order that was asked for. The work may be
// of several stores, as the partner sends one parcel for each anyway.
func (s service) sheet(ctx context.Context, a *action.Ctx, in sheetInput) (sheetOutput, error) {
	out := sheetOutput{Work: []sheetWork{}}
	if len(in.IDs) == 0 || len(in.IDs) > maxSheet {
		return out, action.Invalid("ids", fmt.Sprintf("choose 1 to %d fulfillments", maxSheet))
	}
	found, err := records.ByID[fulfillmentData](ctx, a.Records, a.RC, entities.Fulfillments, in.IDs)
	if err != nil {
		return out, err
	}
	files := map[uuid.UUID][]PrintFile{}
	for _, id := range in.IDs {
		data, ok := found[id]
		if !ok {
			return out, action.NotFound("there is no such work")
		}
		if data.Status == orders.StatusRoutingBlocked || data.Status == orders.StatusCancelled {
			return out, action.Conflict("rule_refused", data.Title+" is blocked or cancelled, so nobody makes it")
		}
		work, err := s.sheetOf(ctx, a, id, data, files)
		if err != nil {
			return out, err
		}
		out.Work = append(out.Work, work)
	}
	return out, nil
}

// sheetOf reads one fulfillment. files remembers those of a design that several of them print.
func (s service) sheetOf(
	ctx context.Context, a *action.Ctx, id uuid.UUID, data fulfillmentData, files map[uuid.UUID][]PrintFile,
) (sheetWork, error) {
	work := sheetWork{
		ID: id, OrderID: data.OrderID, PartnerID: string(data.PartnerID), ShipBy: data.ShipBy,
		CustomerName: data.CustomerName, Lines: []sheetLine{},
	}
	contacts, err := records.All[contactData](ctx, a.Records, a.RC, entities.OrderContacts, "",
		[2]string{entities.OrderField, data.OrderID.String()})
	if err != nil {
		return work, err
	}
	if len(contacts) == 0 {
		return work, action.Forbidden("you cannot see where the order goes")
	}
	c := contacts[0].Data
	work.Address = sheetAddress{
		Line1: c.AddressLine1, Line2: c.AddressLine2, City: c.City, Region: c.Region, PostalCode: c.PostalCode,
		Country: data.Country, Phone: c.Phone,
	}
	lines, err := records.All[lineData](ctx, a.Records, a.RC, entities.OrderLines, "position",
		[2]string{"fulfillmentId", id.String()})
	if err != nil {
		return work, err
	}
	for _, line := range lines {
		d := line.Data
		row := sheetLine{
			SKU: d.SKU, Title: d.Title, Color: d.Color, Size: d.Size, Quantity: d.Quantity, Files: []PrintFile{},
		}
		if d.RevisionID != nil {
			made, known := files[*d.RevisionID]
			if !known {
				if made, err = s.printer.PrintFiles(ctx, a, *d.RevisionID); err != nil {
					return work, err
				}
				files[*d.RevisionID] = made
			}
			row.Files = slices.Concat(row.Files, made)
		}
		work.Lines = append(work.Lines, row)
	}
	return work, nil
}
