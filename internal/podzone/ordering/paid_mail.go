package ordering

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/metap-org/metap/pkg/messaging/outmail"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

const jobPaidBackMail = "refund.mail"

type payingStore struct {
	Name             string `json:"name"`
	MailWhenPaidBack bool   `json:"mailWhenPaidBack"`
}

// paidBackMailState is how the mail about a new payment begins: waiting, or empty when the store sends none.
func paidBackMailState(ctx context.Context, a *action.Ctx, storeID uuid.UUID) (optional, error) {
	store, err := records.One[payingStore](ctx, a.Records, a.RC, entities.Stores, storeID)
	if err != nil || !store.Data.MailWhenPaidBack {
		return "", err
	}
	return orders.MailWaiting, nil
}

// paidBackLater asks for the mail about a payment.
func paidBackLater(ctx context.Context, a *action.Ctx, payment uuid.UUID) error {
	job := mailJob{ID: payment, Origin: tenantctx.Origin(ctx)}
	event, err := queue.EventAt(a.Tenant, jobPaidBackMail, payment, job, time.Now().Add(tellAfter))
	if err != nil {
		return err
	}
	return a.Emit(event)
}

// paidBackMail tells the buyer that money was paid back. See PZEP-0085.
func (t *Teller) paidBackMail(ctx context.Context, asked queue.Job) error {
	a, in, payment, err := t.unmailedPayment(ctx, asked)
	if err != nil || payment == nil {
		return err
	}
	paid := payment.Data
	store, err := records.One[payingStore](ctx, a.Records, a.RC, entities.Stores, paid.StoreID)
	if err != nil {
		return err
	}
	if paid.Status != orders.PaymentPaid || !store.Data.MailWhenPaidBack {
		// Taken back, or turned off, in the meantime.
		return mark(ctx, t, a, paid.OrderID, mailed{})
	}
	order, err := records.One[mailedOrder](ctx, a.Records, a.RC, entities.Orders, paid.OrderID)
	if err != nil {
		return err
	}
	subject, text := orders.PaidBackMail(store.Data.Name, order.Data.Country,
		paid.Amount.in(paid.Currency), paid.PaidOn, pageOf(in.Origin, order.Data))
	state, err := t.send(ctx, a, paid.OrderID, outmail.Message{
		Subject: subject, Text: text, Key: "paid_back:" + a.ID.String(),
	})
	if err != nil {
		return err
	}
	return mark(ctx, t, a, paid.OrderID, mailed{state})
}

// unmailedPayment is the payment that the job is about, or nil when the buyer has the mail.
func (t *Teller) unmailedPayment(
	ctx context.Context, asked queue.Job,
) (*action.Ctx, mailJob, *records.Stored[refundData], error) {
	var in mailJob
	if err := asked.Decode(&in); err != nil {
		return nil, in, nil, err
	}
	a, err := t.context(asked.Tenant, entities.Refunds, in.ID)
	if err != nil {
		return nil, in, nil, err
	}
	payment, err := records.One[refundData](ctx, a.Records, a.RC, entities.Refunds, in.ID)
	if err != nil || payment.Data.BuyerMail != orders.MailWaiting {
		return a, in, nil, err
	}
	return a, in, &payment, nil
}

func (t *Teller) paidBackMailFailed(ctx context.Context, asked queue.Job, _ error) error {
	a, _, payment, err := t.unmailedPayment(ctx, asked)
	if err != nil || payment == nil {
		return err
	}
	return mark(ctx, t, a, payment.Data.OrderID, mailed{orders.MailFailed})
}
