package ordering

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/metap-org/metap/pkg/messaging/sms"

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

// Teller tells buyers by SMS that their order is on its way. See PZEP-0077.
type Teller struct {
	// Records must check no permissions.
	Records action.Backend
	Sink    action.Sink
	Locker  Locker
	Texts   Texts
}

type tellJob struct {
	ID uuid.UUID `json:"id"`
}

type tellingStore struct {
	Name           string `json:"name"`
	SMSWhenShipped bool   `json:"smsWhenShipped"`
}

type told struct {
	BuyerSMS optional `json:"buyerSms"`
}

// tellLater asks for the SMS when this change is what put the work on its way.
func tellLater(ctx context.Context, a *action.Ctx, before *orders.Fulfillment, w *work) error {
	if before.TellsBuyer() || !w.TellsBuyer() || w.data.BuyerSMS != "" {
		return nil
	}
	store, err := records.One[tellingStore](ctx, a.Records, a.RC, entities.Stores, w.data.StoreID)
	if err != nil || !store.Data.SMSWhenShipped {
		return err
	}
	event, err := queue.EventAt(a.Tenant, jobTell, a.ID, tellJob{a.ID}, time.Now().Add(tellAfter))
	if err != nil {
		return err
	}
	w.data.BuyerSMS = orders.SMSWaiting
	return a.Emit(event)
}

// Jobs are the handlers for metap.
func (t *Teller) Jobs() map[string]queue.Handler {
	return map[string]queue.Handler{jobTell: {
		Run:    func(ctx context.Context, asked queue.Job) error { return queue.WaitIfAway(t.run(ctx, asked)) },
		Failed: t.failed, MaxAttempts: 5, Timeout: time.Minute,
	}}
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
		return t.mark(ctx, a, "")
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
		return t.mark(ctx, a, orders.SMSNoNumber)
	}
	err = t.Texts.Send(ctx, sms.Message{
		Tenant: a.Tenant, To: number, Text: shipped.ShippedSMS(store.Data.Name, work.Data.Country),
		Key: "shipped:" + a.ID.String(),
	})
	switch {
	case errors.Is(err, sms.ErrBadNumber), errors.Is(err, sms.ErrCountry):
		return t.mark(ctx, a, orders.SMSNoNumber)
	case errors.Is(err, sms.ErrNotConfigured), errors.Is(err, sms.ErrBadText):
		return queue.Permanent(err)
	case err != nil:
		return err
	}
	return t.mark(ctx, a, orders.SMSSent)
}

// waiting is the work that the job is about, or nil when the buyer was told.
func (t *Teller) waiting(
	ctx context.Context, asked queue.Job,
) (*action.Ctx, *records.Stored[fulfillmentData], error) {
	var in tellJob
	if err := asked.Decode(&in); err != nil {
		return nil, nil, err
	}
	unit, err := action.NewUnit(t.Sink, system(asked.Tenant))
	if err != nil {
		return nil, nil, err
	}
	a := &action.Ctx{Unit: unit, Entity: entities.Fulfillments, ID: in.ID, Records: t.Records}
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
	return t.mark(ctx, a, orders.SMSFailed)
}

// mark waits for its turn, so that a person who changes the work at this moment is not refused.
func (t *Teller) mark(ctx context.Context, a *action.Ctx, state optional) error {
	return a.Step(ctx, "note the SMS", func(ctx context.Context) error {
		first, err := records.One[fulfillmentData](ctx, a.Records, a.RC, entities.Fulfillments, a.ID)
		if err != nil {
			return err
		}
		return t.Locker.WithKeyLock(ctx, a.Tenant, orderLock(first.Data.OrderID), func(ctx context.Context) error {
			now, err := records.One[told](ctx, a.Records, a.RC, entities.Fulfillments, a.ID)
			if err != nil {
				return err
			}
			return update(ctx, a, entities.Fulfillments, a.ID, now.Version,
				records.Object(now.Data), records.Object(told{state}))
		})
	})
}
