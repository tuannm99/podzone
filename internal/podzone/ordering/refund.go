package ordering

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

// refundData is a payment as it is stored.
type refundData struct {
	StoreID         uuid.UUID `json:"storeId"`
	OrderID         uuid.UUID `json:"orderId"`
	Amount          amount    `json:"amount"`
	Currency        string    `json:"currency"`
	PaidOn          string    `json:"paidOn"`
	Reference       optional  `json:"reference"`
	Status          string    `json:"status"`
	TakenBackReason optional  `json:"takenBackReason"`
	BuyerMail       optional  `json:"buyerMail"`
}

// refundState is what an order says about the money that goes back.
type refundState struct {
	Refunded     amount   `json:"refunded"`
	RefundStatus optional `json:"refundStatus"`
}

// refundChanged is the answer: the payment, and how the order is after it.
type refundChanged struct {
	ID uuid.UUID `json:"id"`
	refundState
}

type payBackInput struct {
	// Amount is what the caller saw and paid. Another one now is refused, so that nothing is paid twice.
	Amount    amount `json:"amount"`
	PaidOn    string `json:"paidOn"`
	Reference string `json:"reference"`
}

// payBack notes that a person paid the buyer all that was open. It moves no money.
func (s service) payBack(ctx context.Context, a *action.Ctx, _ orderData, in payBackInput) (refundChanged, error) {
	return s.noteRefund(ctx, a, a.ID, in, false)
}

// noteRefund notes a payment for the order id. With quiet the buyer gets no mail about it.
func (s service) noteRefund(
	ctx context.Context, a *action.Ctx, id uuid.UUID, in payBackInput, quiet bool,
) (refundChanged, error) {
	var out refundChanged
	err := s.alone(ctx, a, id, func(ctx context.Context) error {
		// Another change may have ended while this one waited for the lock.
		found, err := records.One[orderData](ctx, a.Records, a.RC, entities.Orders, id)
		if err != nil {
			return err
		}
		order := found.Data
		payment, err := orders.NewPayment(in.PaidOn, in.Reference, found.CreatedAt, now())
		if err != nil {
			return err
		}
		said, err := money.ParseAmount(string(in.Amount), order.Currency)
		if err != nil {
			return action.Invalid("amount", "the amount "+err.Error())
		}
		open := orders.RefundOpen(order.Refund.in(order.Currency), order.Refunded.in(order.Currency))
		if order.RefundStatus != orders.RefundOwed {
			return action.Conflict("refund_changed", "Nothing is to pay back for this order now.")
		}
		if same, ok := said.Compare(open); !ok || same != 0 {
			return action.Conflict("refund_changed", "The amount to pay back is "+open.Format()+" now.")
		}
		var mail optional
		if !quiet {
			if mail, err = paidBackMailState(ctx, a, order.StoreID); err != nil {
				return err
			}
		}
		made, err := a.Records.Create(ctx, entities.Refunds, records.Object(refundData{
			StoreID: order.StoreID, OrderID: id, Amount: amountOf(open), Currency: order.Currency,
			PaidOn: payment.PaidOn, Reference: optional(payment.Reference), Status: orders.PaymentPaid,
			BuyerMail: mail,
		}), a.RC, nil)
		if err != nil {
			return err
		}
		out.ID = made.ID
		if mail == orders.MailWaiting {
			if err := paidBackLater(ctx, a, made.ID); err != nil {
				return err
			}
		}
		out.refundState, err = followPayments(ctx, a, id)
		return err
	})
	return out, asError(err)
}

// maxPaidAtOnce keeps a request short. A page of metap has as many records.
const maxPaidAtOnce = 100

type payBackManyInput struct {
	Orders []struct {
		ID     uuid.UUID `json:"id"`
		Amount amount    `json:"amount"`
	} `json:"orders"`
	PaidOn    string `json:"paidOn"`
	Reference string `json:"reference"`
	// Quiet is for payments of long ago: no buyer gets a mail.
	Quiet bool `json:"quiet"`
}

type paidMany struct {
	Orders []paidOne `json:"orders"`
}

type paidOne struct {
	ID uuid.UUID `json:"id"`
	// Error says why this one was refused. It is empty when the payment is noted.
	Error string `json:"error"`
}

// payBackMany does payBack for each order, in a transaction of its own. One that is refused does not stop the others.
func (s service) payBackMany(ctx context.Context, a *action.Ctx, in payBackManyInput) (paidMany, error) {
	if len(in.Orders) == 0 || len(in.Orders) > maxPaidAtOnce {
		return paidMany{}, action.Invalid("orders", "name 1 to 100 orders")
	}
	out := paidMany{Orders: make([]paidOne, 0, len(in.Orders))}
	for _, order := range in.Orders {
		one := paidOne{ID: order.ID}
		_, err := s.noteRefund(ctx, a, order.ID, payBackInput{
			Amount: order.Amount, PaidOn: in.PaidOn, Reference: in.Reference,
		}, in.Quiet)
		if err != nil {
			refused, ok := action.AsError(err)
			if !ok {
				return out, err
			}
			one.Error = sayWhy(refused)
		}
		out.Orders = append(out.Orders, one)
	}
	return out, nil
}

// sayWhy is a refusal in one line. One about a field has its text there.
func sayWhy(refused *action.Error) string {
	for _, field := range slices.Sorted(maps.Keys(refused.FieldErrors)) {
		return field + " " + strings.Join(refused.FieldErrors[field], ", ")
	}
	return cmp.Or(refused.Message, "This order is gone, or you may not change it.")
}

type takeBackInput struct {
	Reason string `json:"reason"`
}

// takeBack says that a payment was noted by mistake. It stays to be seen, and the order owes the money again.
func (s service) takeBack(
	ctx context.Context, a *action.Ctx, first refundData, in takeBackInput,
) (refundChanged, error) {
	out := refundChanged{ID: a.ID}
	err := s.alone(ctx, a, first.OrderID, func(ctx context.Context) error {
		var payment refundData
		if err := a.LoadRecord(ctx, &payment); err != nil {
			return err
		}
		reason, err := orders.WhyTakenBack(in.Reason)
		if err != nil {
			return err
		}
		if payment.Status != orders.PaymentPaid {
			return action.Conflict("refund_changed", "This payment was taken back already.")
		}
		before := records.Object(payment)
		payment.Status, payment.TakenBackReason = orders.PaymentTakenBack, optional(reason)
		if err := update(
			ctx, a, entities.Refunds, a.ID, a.Current.Version, before, records.Object(payment),
		); err != nil {
			return err
		}
		out.refundState, err = followPayments(ctx, a, payment.OrderID)
		return err
	})
	return out, asError(err)
}

// mayChangeRefund looks at an order that gets a new refund. Only the amount for an issue can break these rules.
func mayChangeRefund(order orderData, refund money.Money, parts []*orders.Fulfillment) error {
	currency := order.Currency
	if err := orders.MayRefund(order.ShippingCharged.in(currency), order.Tax.in(currency), parts); err != nil {
		return err
	}
	if less, ok := refund.Compare(order.Refunded.in(currency)); ok && less < 0 {
		return &orders.RefusedError{
			Message: "the buyer was paid back " + order.Refunded.in(currency).Format() + "; take that payment back first",
		}
	}
	more, ok := refund.Compare(order.Refund.in(currency))
	if ok && more > 0 && order.CustomerName == orders.Removed {
		return &orders.RefusedError{Message: "the buyer was removed, so nobody could be paid"}
	}
	return nil
}

// followPayments gives an order the sum of the payments that count, and the state that follows from it.
func followPayments(ctx context.Context, a *action.Ctx, id uuid.UUID) (refundState, error) {
	order, err := records.One[orderData](ctx, a.Records, a.RC, entities.Orders, id)
	if err != nil {
		return refundState{}, err
	}
	paid, err := records.All[refundData](ctx, a.Records, a.RC, entities.Refunds, "",
		[2]string{entities.OrderField, id.String()}, [2]string{entities.Status, orders.PaymentPaid})
	if err != nil {
		return refundState{}, err
	}
	currency := order.Data.Currency
	sum := money.Zero(currency)
	for _, payment := range paid {
		sum = sum.Add(payment.Data.Amount.in(currency))
	}
	before := refundState{amountOf(order.Data.Refunded.in(currency)), order.Data.RefundStatus}
	after := refundState{amountOf(sum), optional(orders.RefundStatus(order.Data.Refund.in(currency), sum))}
	return after, update(
		ctx, a, entities.Orders, id, order.Version, records.Object(before), records.Object(after),
	)
}
