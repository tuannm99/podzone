package ordering

import (
	"context"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/metap-org/metap/pkg/messaging/outmail"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

const jobShippedMail = "fulfillment.mail"

// shippedMail tells the buyer that the work is on its way. See PZEP-0080.
func (t *Teller) shippedMail(ctx context.Context, asked queue.Job) error {
	a, in, work, err := t.unmailedWork(ctx, asked)
	if err != nil || work == nil {
		return err
	}
	store, err := records.One[tellingStore](ctx, a.Records, a.RC, entities.Stores, work.Data.StoreID)
	if err != nil {
		return err
	}
	orderID := work.Data.OrderID
	shipped := work.Data.fulfillment()
	if !shipped.TellsBuyer() || !store.Data.MailWhenShipped {
		// Somebody took it back in the meantime. The next time it is sent the buyer hears of it.
		return mark(ctx, t, a, orderID, mailed{})
	}
	order, err := records.One[mailedOrder](ctx, a.Records, a.RC, entities.Orders, orderID)
	if err != nil {
		return err
	}
	parts, err := records.All[struct {
		Status string `json:"status"`
	}](ctx, a.Records, a.RC, entities.Fulfillments, "", [2]string{entities.OrderField, orderID.String()})
	if err != nil {
		return err
	}
	parcels := 0
	for _, part := range parts {
		if part.Data.Status != orders.StatusCancelled {
			parcels++
		}
	}
	subject, text := shipped.ShippedMail(store.Data.Name, work.Data.Country, parcels, pageOf(in.Origin, order.Data))
	state, err := t.send(ctx, a, orderID, outmail.Message{
		Subject: subject, Text: text, Key: "shipped:" + a.ID.String(),
	})
	if err != nil {
		return err
	}
	return mark(ctx, t, a, orderID, mailed{state})
}

// unmailedWork is the work that the job is about, or nil when the buyer has the mail.
func (t *Teller) unmailedWork(
	ctx context.Context, asked queue.Job,
) (*action.Ctx, mailJob, *records.Stored[fulfillmentData], error) {
	var in mailJob
	if err := asked.Decode(&in); err != nil {
		return nil, in, nil, err
	}
	a, err := t.context(asked.Tenant, entities.Fulfillments, in.ID)
	if err != nil {
		return nil, in, nil, err
	}
	work, err := records.One[fulfillmentData](ctx, a.Records, a.RC, entities.Fulfillments, in.ID)
	if err != nil || work.Data.BuyerMail != orders.MailWaiting {
		return a, in, nil, err
	}
	return a, in, &work, nil
}

func (t *Teller) shippedMailFailed(ctx context.Context, asked queue.Job, _ error) error {
	a, _, work, err := t.unmailedWork(ctx, asked)
	if err != nil || work == nil {
		return err
	}
	return mark(ctx, t, a, work.Data.OrderID, mailed{orders.MailFailed})
}

// pageOf is the page of the order for its buyer, or empty when nobody can open it.
func pageOf(origin string, order mailedOrder) string {
	if origin == "" || order.ShareKey == "" {
		return ""
	}
	return origin + "/order/" + string(order.ShareKey)
}

// send sends m to the buyer of the order, and says what became of it. An error is for another try.
func (t *Teller) send(ctx context.Context, a *action.Ctx, order uuid.UUID, m outmail.Message) (optional, error) {
	contacts, err := records.All[contactData](ctx, a.Records, a.RC, entities.OrderContacts, "",
		[2]string{entities.OrderField, order.String()})
	if err != nil {
		return "", err
	}
	if len(contacts) == 0 || contacts[0].Data.Email == "" {
		return orders.MailNoAddress, nil
	}
	m.Tenant, m.To = a.Tenant, contacts[0].Data.Email
	return mailState(t.Mails.Send(ctx, m))
}
