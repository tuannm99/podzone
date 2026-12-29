package ordering

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/metap-org/metap/pkg/messaging/sms"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

const (
	jobTell = "fulfillment.tell"
	// tellAfter leaves time to correct a tracking number.
	tellAfter = 2 * time.Minute
)

// Texts sends an SMS. sms.Sender is one.
type Texts interface {
	Send(ctx context.Context, m sms.Message) error
}

// Teller tells buyers by mail that there is an order (PZEP-0079), and by SMS (PZEP-0077) and mail (PZEP-0080)
// that it is on its way, and by mail that it was cancelled (PZEP-0081) and that money was paid back (PZEP-0085).
type Teller struct {
	// Records must check no permissions.
	Records action.Backend
	Sink    action.Sink
	Locker  Locker
	Texts   Texts
	Mails   Mails
}

type tellJob struct {
	ID uuid.UUID `json:"id"`
}

type tellingStore struct {
	Name            string `json:"name"`
	SMSWhenShipped  bool   `json:"smsWhenShipped"`
	MailWhenShipped bool   `json:"mailWhenShipped"`
}

type told struct {
	BuyerSMS optional `json:"buyerSms"`
}

// tellLater asks for the SMS and the mail when this change is what put the work on its way.
func tellLater(ctx context.Context, a *action.Ctx, before *orders.Fulfillment, w *work) error {
	if before.TellsBuyer() || !w.TellsBuyer() || w.data.BuyerSMS != "" && w.data.BuyerMail != "" {
		return nil
	}
	store, err := records.One[tellingStore](ctx, a.Records, a.RC, entities.Stores, w.data.StoreID)
	if err != nil {
		return err
	}
	later := func(kind string, payload any) error {
		event, err := queue.EventAt(a.Tenant, kind, a.ID, payload, time.Now().Add(tellAfter))
		if err != nil {
			return err
		}
		return a.Emit(event)
	}
	if store.Data.SMSWhenShipped && w.data.BuyerSMS == "" {
		w.data.BuyerSMS = orders.SMSWaiting
		if err := later(jobTell, tellJob{a.ID}); err != nil {
			return err
		}
	}
	if store.Data.MailWhenShipped && w.data.BuyerMail == "" {
		w.data.BuyerMail = orders.MailWaiting
		return later(jobShippedMail, mailJob{ID: a.ID, Origin: tenantctx.Origin(ctx)})
	}
	return nil
}

// Jobs are the handlers for metap.
func (t *Teller) Jobs() map[string]queue.Handler {
	return map[string]queue.Handler{
		jobTell: {
			Run:    func(ctx context.Context, asked queue.Job) error { return queue.WaitIfAway(t.run(ctx, asked)) },
			Failed: t.failed, MaxAttempts: 5, Timeout: time.Minute,
		},
		jobMail: {
			Run:    func(ctx context.Context, asked queue.Job) error { return queue.WaitIfAway(t.mail(ctx, asked)) },
			Failed: t.mailFailed, MaxAttempts: 5, Timeout: time.Minute,
		},
		jobShippedMail: {
			Run:    func(ctx context.Context, asked queue.Job) error { return queue.WaitIfAway(t.shippedMail(ctx, asked)) },
			Failed: t.shippedMailFailed, MaxAttempts: 5, Timeout: time.Minute,
		},
		jobCancelledMail: {
			Run:    func(ctx context.Context, asked queue.Job) error { return queue.WaitIfAway(t.cancelledMail(ctx, asked)) },
			Failed: t.cancelledMailFailed, MaxAttempts: 5, Timeout: time.Minute,
		},
		jobPaidBackMail: {
			Run:    func(ctx context.Context, asked queue.Job) error { return queue.WaitIfAway(t.paidBackMail(ctx, asked)) },
			Failed: t.paidBackMailFailed, MaxAttempts: 5, Timeout: time.Minute,
		},
	}
}

func (t *Teller) run(ctx context.Context, asked queue.Job) error {
	a, work, err := t.waiting(ctx, asked)
	if err != nil || work == nil {
		return err
	}
	store, err := records.One[tellingStore](ctx, a.Records, a.RC, entities.Stores, work.Data.StoreID)
	if err != nil {
		return err
	}
	shipped := work.Data.fulfillment()
	if !shipped.TellsBuyer() || !store.Data.SMSWhenShipped {
		// Somebody took it back in the meantime. The next time it is sent the buyer hears of it.
		return mark(ctx, t, a, work.Data.OrderID, told{})
	}
	contacts, err := records.All[contactData](ctx, a.Records, a.RC, entities.OrderContacts, "",
		[2]string{entities.OrderField, work.Data.OrderID.String()})
	if err != nil {
		return err
	}
	number := ""
	if len(contacts) > 0 {
		number = orders.SMSNumber(contacts[0].Data.Phone, work.Data.Country)
	}
	if number == "" {
		return mark(ctx, t, a, work.Data.OrderID, told{orders.SMSNoNumber})
	}
	err = t.Texts.Send(ctx, sms.Message{
		Tenant: a.Tenant, To: number, Text: shipped.ShippedSMS(store.Data.Name, work.Data.Country),
		Key: "shipped:" + a.ID.String(),
	})
	switch {
	case errors.Is(err, sms.ErrBadNumber), errors.Is(err, sms.ErrCountry):
		return mark(ctx, t, a, work.Data.OrderID, told{orders.SMSNoNumber})
	case errors.Is(err, sms.ErrNotConfigured), errors.Is(err, sms.ErrBadText):
		return queue.Permanent(err)
	case err != nil:
		return err
	}
	return mark(ctx, t, a, work.Data.OrderID, told{orders.SMSSent})
}

// waiting is the work that the job is about, or nil when the buyer was told.
func (t *Teller) waiting(
	ctx context.Context, asked queue.Job,
) (*action.Ctx, *records.Stored[fulfillmentData], error) {
	var in tellJob
	if err := asked.Decode(&in); err != nil {
		return nil, nil, err
	}
	a, err := t.context(asked.Tenant, entities.Fulfillments, in.ID)
	if err != nil {
		return nil, nil, err
	}
	work, err := records.One[fulfillmentData](ctx, a.Records, a.RC, entities.Fulfillments, in.ID)
	if err != nil || work.Data.BuyerSMS != orders.SMSWaiting {
		return a, nil, err
	}
	return a, &work, nil
}

func (t *Teller) failed(ctx context.Context, asked queue.Job, _ error) error {
	a, work, err := t.waiting(ctx, asked)
	if err != nil || work == nil {
		return err
	}
	return mark(ctx, t, a, work.Data.OrderID, told{orders.SMSFailed})
}

// mark notes on the record of a what became of a message about the order. It waits for its turn, so that a person who
// changes the order at this moment is not refused.
func mark[T told | mailed | cancelMailed](
	ctx context.Context, t *Teller, a *action.Ctx, order uuid.UUID, state T,
) error {
	return markIf(ctx, t, a, order, state, func(context.Context) error { return nil })
}

// markIf does so unless check, which runs while nobody else changes the order, has an error.
func markIf[T told | mailed | cancelMailed](
	ctx context.Context, t *Teller, a *action.Ctx, order uuid.UUID, state T, check func(ctx context.Context) error,
) error {
	return a.Step(ctx, "note the message", func(ctx context.Context) error {
		return t.Locker.WithKeyLock(ctx, a.Tenant, orderLock(order), func(ctx context.Context) error {
			if err := check(ctx); err != nil {
				return err
			}
			now, err := records.One[T](ctx, a.Records, a.RC, a.Entity, a.ID)
			if err != nil {
				return err
			}
			return update(ctx, a, a.Entity, a.ID, now.Version, records.Object(now.Data), records.Object(state))
		})
	})
}

func (t *Teller) context(workspace uuid.UUID, entity string, id uuid.UUID) (*action.Ctx, error) {
	unit, err := action.NewUnit(t.Sink, system(workspace))
	if err != nil {
		return nil, err
	}
	return &action.Ctx{Unit: unit, Entity: entity, ID: id, Records: t.Records}, nil
}
