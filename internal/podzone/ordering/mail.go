package ordering

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/metap-org/metap/pkg/messaging/outmail"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

const jobMail = "order.mail"

// Mails sends a mail. outmail.Sender is one.
type Mails interface {
	Send(ctx context.Context, m outmail.Message) error
}

type mailJob struct {
	ID uuid.UUID `json:"id"`
	// Origin is where the buyer ordered, such as https://acme.example.com.
	Origin string `json:"origin"`
	// Again makes it another mail than the first one, when a person asks for it.
	Again *uuid.UUID `json:"again,omitempty"`
}

// key lets metap send each mail once, however often its job runs.
func (j mailJob) key() string {
	key := "ordered:" + j.ID.String()
	if j.Again != nil {
		key += ":" + j.Again.String()
	}
	return key
}

type mailingStore struct {
	Name            string `json:"name"`
	MailWhenOrdered bool   `json:"mailWhenOrdered"`
}

type mailedOrder struct {
	StoreID  uuid.UUID `json:"storeId"`
	Country  string    `json:"country"`
	Currency string    `json:"currency"`
	Total    amount    `json:"total"`
	ShareKey optional  `json:"shareKey"`
	mailed
}

type mailed struct {
	BuyerMail optional `json:"buyerMail"`
}

// askForMail asks for the mail about a new order. See PZEP-0079.
func askForMail(a *action.Ctx, job mailJob) error {
	event, err := queue.Event(a.Tenant, jobMail, job.ID, job)
	if err != nil {
		return err
	}
	return a.Emit(event)
}

// mailAgain is for a person who has corrected the address, or whose buyer cannot find the mail.
func (s service) mailAgain(ctx context.Context, a *action.Ctx, _ orderData, _ action.None) (mailed, error) {
	out := mailed{orders.MailWaiting}
	err := s.alone(ctx, a, a.ID, func(ctx context.Context) error {
		// Another change may have ended while this one waited for the lock.
		var order mailedOrder
		if err := a.LoadRecord(ctx, &order); err != nil {
			return err
		}
		store, err := records.One[mailingStore](ctx, a.Records, a.RC, entities.Stores, order.StoreID)
		if err != nil {
			return err
		}
		origin := tenantctx.Origin(ctx)
		refuse := func(why string) error { return action.Conflict("rule_refused", why) }
		switch {
		case order.BuyerMail == "":
			return refuse("The buyer of this order got no mail, so there is none to send again.")
		case order.BuyerMail == orders.MailWaiting:
			return refuse("The mail goes out soon.")
		case order.ShareKey == "":
			return refuse("The page for the buyer is closed.")
		case !store.Data.MailWhenOrdered:
			return refuse("The store does not send mails to buyers.")
		case origin == "":
			return refuse("Send it at the address of the workspace. The link needs it.")
		}
		if err := update(ctx, a, entities.Orders, a.ID, a.Current.Version,
			records.Object(order.mailed), records.Object(out)); err != nil {
			return err
		}
		again := uuid.New()
		return askForMail(a, mailJob{ID: a.ID, Origin: origin, Again: &again})
	})
	return out, asError(err)
}

func (t *Teller) mail(ctx context.Context, asked queue.Job) error {
	a, in, order, err := t.unmailed(ctx, asked)
	if err != nil || order == nil {
		return err
	}
	store, err := records.One[mailingStore](ctx, a.Records, a.RC, entities.Stores, order.Data.StoreID)
	if err != nil {
		return err
	}
	if !store.Data.MailWhenOrdered || order.Data.ShareKey == "" {
		// Turned off, or the page is closed, in the meantime.
		return mark(ctx, t, a, in.ID, mailed{})
	}
	contacts, err := records.All[contactData](ctx, a.Records, a.RC, entities.OrderContacts, "",
		[2]string{entities.OrderField, in.ID.String()})
	if err != nil {
		return err
	}
	if len(contacts) == 0 || contacts[0].Data.Email == "" {
		return mark(ctx, t, a, in.ID, mailed{orders.MailNoAddress})
	}
	subject, text := orders.OrderedMail(store.Data.Name, order.Data.Country,
		order.Data.Total.in(order.Data.Currency), in.Origin+"/order/"+string(order.Data.ShareKey))
	err = t.Mails.Send(ctx, outmail.Message{
		Tenant: a.Tenant, To: contacts[0].Data.Email, Subject: subject, Text: text, Key: in.key(),
	})
	switch {
	case errors.Is(err, outmail.ErrBadRecipient):
		return mark(ctx, t, a, in.ID, mailed{orders.MailNoAddress})
	case errors.Is(err, outmail.ErrNotConfigured):
		return queue.Permanent(err)
	case err != nil:
		return err
	}
	return mark(ctx, t, a, in.ID, mailed{orders.MailSent})
}

// unmailed is the order that the job is about, or nil when the buyer has the mail.
func (t *Teller) unmailed(
	ctx context.Context, asked queue.Job,
) (*action.Ctx, mailJob, *records.Stored[mailedOrder], error) {
	var in mailJob
	if err := asked.Decode(&in); err != nil {
		return nil, in, nil, err
	}
	a, err := t.context(asked.Tenant, entities.Orders, in.ID)
	if err != nil {
		return nil, in, nil, err
	}
	order, err := records.One[mailedOrder](ctx, a.Records, a.RC, entities.Orders, in.ID)
	if err != nil || order.Data.BuyerMail != orders.MailWaiting {
		return a, in, nil, err
	}
	return a, in, &order, nil
}

func (t *Teller) mailFailed(ctx context.Context, asked queue.Job, _ error) error {
	a, in, order, err := t.unmailed(ctx, asked)
	if err != nil || order == nil {
		return err
	}
	return mark(ctx, t, a, in.ID, mailed{orders.MailFailed})
}
