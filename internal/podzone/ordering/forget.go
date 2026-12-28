package ordering

import (
	"context"

	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

// forgetBuyer removes who ordered and where it went, once that is no longer needed. The products, the money
// and the country stay for the books. Nothing is deleted, because metap keeps the data of a deleted record.
func (s service) forgetBuyer(ctx context.Context, a *action.Ctx, _ orderData, _ action.None) (orderChanged, error) {
	out := orderChanged{ID: a.ID}
	err := s.alone(ctx, a, a.ID, func(ctx context.Context) error {
		var order struct {
			orderData
			sharedOrder
		}
		// Another change may have ended while this one waited for the lock.
		if err := a.LoadRecord(ctx, &order); err != nil {
			return err
		}
		out.Status = order.Status
		if order.RefundStatus == orders.RefundOwed {
			return action.Conflict("refund_owed", "The buyer still gets money back. Note the payment first.")
		}
		parts, err := partsOf(ctx, a, a.ID)
		if err != nil {
			return err
		}
		for _, part := range parts {
			if err := part.Data.fulfillment().MayForgetBuyer(); err != nil {
				return err
			}
		}
		nobody := orders.Buyer{Name: orders.Removed}
		nowhere := orders.Address{Line1: orders.Removed, City: orders.Removed}
		if err := replaceContact(ctx, a, nobody, nowhere); err != nil {
			return err
		}
		if err := removeNotes(ctx, a); err != nil {
			return err
		}
		type personal struct {
			CustomerName string `json:"customerName"`
			sharedOrder
		}
		if err := update(ctx, a, entities.Orders, a.ID, a.Current.Version,
			records.Object(personal{order.CustomerName, order.sharedOrder}),
			records.Object(personal{CustomerName: orders.Removed})); err != nil {
			return err
		}
		return renameParts(ctx, a, order.CustomerName, orders.Removed, parts)
	})
	return out, asError(err)
}

// removeNotes takes the text out of the notes, as people write addresses there.
func removeNotes(ctx context.Context, a *action.Ctx) error {
	type noteData struct {
		Text string `json:"text"`
	}
	notes, err := records.All[noteData](ctx, a.Records, a.RC, entities.OrderNotes, "",
		[2]string{entities.OrderField, a.ID.String()})
	if err != nil {
		return err
	}
	for _, note := range notes {
		if err := update(ctx, a, entities.OrderNotes, note.ID, note.Version,
			records.Object(note.Data), records.Object(noteData{orders.Removed})); err != nil {
			return err
		}
	}
	return nil
}
