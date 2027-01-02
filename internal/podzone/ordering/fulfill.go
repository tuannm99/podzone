package ordering

import (
	"bytes"
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

// work is the fulfillment that an action changes: its rules, and the record around them.
type work struct {
	*orders.Fulfillment
	data fulfillmentData

	// next is new work that goes on for this one, with what is written for it. It is zero for most actions.
	next       uuid.UUID
	nextStatus string
	made       []action.New
	moved      []action.Change
}

type changed struct {
	ID          uuid.UUID `json:"id"`
	Status      string    `json:"status"`
	OrderStatus string    `json:"orderStatus"`
}

// change makes an action that changes one fulfillment. The order follows in the same transaction, and
// one change at a time touches an order, so its status is that of all its fulfillments.
func change[In any](
	s service, name string, fn func(ctx context.Context, a *action.Ctx, work *work, in In) error,
) action.Action {
	return action.OnRecord(entities.Fulfillments, name,
		func(ctx context.Context, a *action.Ctx, first fulfillmentData, in In) (changed, error) {
			var out changed
			err := s.alone(ctx, a, first.OrderID, func(ctx context.Context) error {
				var err error
				out, err = apply(ctx, a, in, fn)
				return err
			})
			return out, asError(err)
		})
}

// alone runs fn in one transaction, while nobody else changes the order or its fulfillments.
func (s service) alone(
	ctx context.Context, a *action.Ctx, order uuid.UUID, fn func(ctx context.Context) error,
) error {
	return a.Step(ctx, a.Name, func(ctx context.Context) error {
		return s.locker.WithKeyLock(ctx, a.Tenant, orderLock(order), fn)
	})
}

func orderLock(order uuid.UUID) string { return "podzone:order:" + order.String() }

func apply[In any](
	ctx context.Context, a *action.Ctx, in In, fn func(context.Context, *action.Ctx, *work, In) error,
) (changed, error) {
	var data fulfillmentData
	// Another change may have ended while this one waited for the lock.
	if err := a.LoadRecord(ctx, &data); err != nil {
		return changed{}, err
	}
	w := &work{Fulfillment: data.fulfillment(), data: data}
	before := records.Object(data.with(w.Fulfillment))
	if err := fn(ctx, a, w, in); err != nil {
		return changed{}, err
	}
	if w.Status == orders.StatusShipped && w.data.DaysToShip == nil && data.Status != w.Status {
		took, late := orders.Timing(a.Current.CreatedAt, now(), w.data.ShipBy)
		w.data.DaysToShip, w.data.DaysLate = &took, late
	}
	if err := tellLater(ctx, a, data.fulfillment(), w); err != nil {
		return changed{}, err
	}
	after := records.Object(w.data.with(w.Fulfillment))
	if err := update(ctx, a, entities.Fulfillments, a.ID, a.Current.Version, before, after); err != nil {
		return changed{}, err
	}
	out := changed{ID: a.ID, Status: w.Status}
	cancelled := w.IsCancelled() && data.Status != w.Status
	if w.next != uuid.Nil {
		if err := records.ChangeAll(ctx, a.Records, a.RC, w.made, w.moved); err != nil {
			return changed{}, err
		}
		out.ID, out.Status, cancelled = w.next, w.nextStatus, false
	}
	if cancelled {
		again, err := isAgain(ctx, a)
		if err != nil {
			return changed{}, err
		}
		cancelled = !again
	}
	var err error
	out.OrderStatus, err = followOrder(ctx, a, data.OrderID, cancelled)
	return out, err
}

// followOrder gives the order the status and the amounts that follow from its fulfillments. cancelled says that one of
// these was cancelled just now, which the buyer may hear of.
func followOrder(ctx context.Context, a *action.Ctx, id uuid.UUID, cancelled bool) (string, error) {
	got, err := a.Records.Get(ctx, entities.Orders, id, a.RC)
	if err != nil {
		return "", err
	}
	order, err := records.Read[orderData](got.Record)
	if err != nil {
		return "", err
	}
	parts, err := partsOf(ctx, a, id)
	if err != nil {
		return "", err
	}
	work := make([]*orders.Fulfillment, 0, len(parts))
	for _, part := range parts {
		work = append(work, part.Data.fulfillment())
	}
	currency := order.Data.Currency
	type followed struct {
		Status string `json:"status"`
		Margin amount `json:"margin"`
		Refund amount `json:"refund"`
		// RefundStatus follows from the refund and what was paid of it.
		RefundStatus optional `json:"refundStatus"`
		cancelMailed
	}
	before := followed{
		order.Data.Status, amountOf(order.Data.Margin.in(currency)), amountOf(order.Data.Refund.in(currency)),
		order.Data.RefundStatus,
		cancelMailed{order.Data.CancelMail},
	}
	shipping, tax := order.Data.ShippingCharged.in(currency), order.Data.Tax.in(currency)
	refund := orders.OrderRefund(shipping, tax, work)
	if err := mayChangeRefund(order.Data, refund, work); err != nil {
		return "", err
	}
	after := followed{
		orders.OrderStatus(work),
		amountOf(orders.OrderMargin(shipping, work)),
		amountOf(refund),
		optional(orders.RefundStatus(refund, order.Data.Refunded.in(currency))),
		before.cancelMailed,
	}
	if cancelled {
		after.CancelMail, err = cancelledLater(ctx, a, id, order.Data.StoreID, before.CancelMail)
		if err != nil {
			return "", err
		}
	}
	return after.Status, update(
		ctx,
		a,
		entities.Orders,
		id,
		order.Version,
		records.Object(before),
		records.Object(after),
	)
}

// update writes the fields that changed. The history of a record then names these only.
func update(
	ctx context.Context, a *action.Ctx, entity string, id uuid.UUID, version int32, before, after action.Object,
) error {
	changes := difference(before, after)
	if len(changes) == 0 {
		return nil
	}
	_, err := a.Records.Update(ctx, entity, id, version, changes, a.RC, nil)
	return err
}

// difference has the fields that are to change.
func difference(before, after action.Object) action.Object {
	changes := action.Object{}
	for field, value := range after {
		if !bytes.Equal(before[field], value) {
			changes[field] = value
		}
	}
	return changes
}

func advance(_ context.Context, _ *action.Ctx, work *work, _ action.None) error {
	return work.Advance()
}

func openIssue(_ context.Context, _ *action.Ctx, work *work, in struct {
	IssueType string `json:"issueType"`
},
) error {
	return work.OpenIssue(in.IssueType)
}

func setIssueStatus(_ context.Context, _ *action.Ctx, work *work, in struct {
	IssueStatus string `json:"issueStatus"`
},
) error {
	return work.SetIssueStatus(in.IssueStatus)
}

func handleIssue(_ context.Context, _ *action.Ctx, work *work, in struct {
	IssueCost       amount `json:"issueCost"`
	IssueRefund     amount `json:"issueRefund"`
	IssueResolution string `json:"issueResolution"`
	IssueNotes      string `json:"issueNotes"`
},
) error {
	return work.HandleIssue(string(in.IssueCost), string(in.IssueRefund), in.IssueResolution, in.IssueNotes)
}

func ship(_ context.Context, _ *action.Ctx, work *work, in struct {
	ShipmentStatus string `json:"shipmentStatus"`
	Carrier        string `json:"carrier"`
	TrackingNumber string `json:"trackingNumber"`
	TrackingURL    string `json:"trackingUrl"`
	ShipmentNotes  string `json:"shipmentNotes"`
},
) error {
	return work.Ship(orders.Shipment{
		Status: in.ShipmentStatus, Carrier: in.Carrier, TrackingNumber: in.TrackingNumber,
		TrackingURL: in.TrackingURL, Notes: in.ShipmentNotes,
	}, now())
}

func settle(_ context.Context, _ *action.Ctx, work *work, in struct {
	FulfillmentCost  amount `json:"fulfillmentCost"`
	ShippingCost     amount `json:"shippingCost"`
	SettlementStatus string `json:"settlementStatus"`
	SettlementNotes  string `json:"settlementNotes"`
	// From is the status that the caller saw. Work that has another one now is left alone, so that an old
	// page cannot pay twice. Empty means any.
	From string `json:"from"`
},
) error {
	if in.From != "" && in.From != work.SettlementStatus {
		return action.Conflict("settlement_changed", "The settlement is "+work.SettlementStatus+" now.")
	}
	return work.Settle(
		string(in.FulfillmentCost), string(in.ShippingCost), in.SettlementStatus, in.SettlementNotes,
	)
}

// plan says who does the work and until when. It replaces all three.
func plan(_ context.Context, _ *action.Ctx, work *work, in struct {
	Assignee       string     `json:"assignee"`
	ShipBy         *time.Time `json:"shipBy"`
	ResolveIssueBy *time.Time `json:"resolveIssueBy"`
},
) error {
	if work.IsCancelled() {
		return &orders.RefusedError{Message: "the work was cancelled"}
	}
	work.data.Assignee = optional(strings.TrimSpace(in.Assignee))
	work.data.ShipBy, work.data.ResolveIssueBy = in.ShipBy, in.ResolveIssueBy
	return nil
}

func cancel(_ context.Context, _ *action.Ctx, work *work, in struct {
	CancelReason    string `json:"cancelReason"`
	FulfillmentCost amount `json:"fulfillmentCost"`
},
) error {
	return work.Cancel(in.CancelReason, string(in.FulfillmentCost), now())
}

func now() time.Time { return time.Now().UTC().Truncate(time.Second) }
