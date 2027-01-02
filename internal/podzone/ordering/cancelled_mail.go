package ordering

import (
	"context"
	"errors"
	"fmt"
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

const jobCancelledMail = "order.cancelled"

var errMoreCancelled = errors.New("more of the order was cancelled while the mail went out")

type cancelledStore struct {
	Name              string `json:"name"`
	MailWhenCancelled bool   `json:"mailWhenCancelled"`
}

type cancelledOrder struct {
	mailedOrder
	Status   string `json:"status"`
	Refund   amount `json:"refund"`
	Refunded amount `json:"refunded"`
	cancelMailed
}

type cancelMailed struct {
	CancelMail optional `json:"cancelMail"`
}

// cancelledLater asks for the mail about what was just cancelled. One that waits already will tell of this too.
func cancelledLater(
	ctx context.Context, a *action.Ctx, id, storeID uuid.UUID, state optional,
) (optional, error) {
	if state == orders.MailWaiting {
		return state, nil
	}
	store, err := records.One[cancelledStore](ctx, a.Records, a.RC, entities.Stores, storeID)
	if err != nil || !store.Data.MailWhenCancelled {
		return state, err
	}
	job := mailJob{ID: id, Origin: tenantctx.Origin(ctx)}
	event, err := queue.EventAt(a.Tenant, jobCancelledMail, id, job, time.Now().Add(tellAfter))
	if err != nil {
		return state, err
	}
	return orders.MailWaiting, a.Emit(event)
}

// cancelledMail tells the buyer what was cancelled. See PZEP-0081.
func (t *Teller) cancelledMail(ctx context.Context, asked queue.Job) error {
	var in mailJob
	if err := asked.Decode(&in); err != nil {
		return err
	}
	a, err := t.context(asked.Tenant, entities.Orders, in.ID)
	if err != nil {
		return err
	}
	// Before the order, so that a mail never says less than what is counted here.
	count, err := countCancelled(ctx, a)
	if err != nil {
		return err
	}
	order, err := records.One[cancelledOrder](ctx, a.Records, a.RC, entities.Orders, in.ID)
	if err != nil || order.Data.CancelMail != orders.MailWaiting {
		return err
	}
	store, err := records.One[cancelledStore](ctx, a.Records, a.RC, entities.Stores, order.Data.StoreID)
	if err != nil {
		return err
	}
	if !store.Data.MailWhenCancelled {
		return mark(ctx, t, a, in.ID, cancelMailed{})
	}
	subject, text := orders.CancelledMail(store.Data.Name, order.Data.Country,
		order.Data.Status == orders.StatusCancelled,
		orders.RefundOpen(order.Data.Refund.in(order.Data.Currency), order.Data.Refunded.in(order.Data.Currency)),
		pageOf(in.Origin, order.Data.mailedOrder))
	state, err := t.send(ctx, a, in.ID, outmail.Message{
		Subject: subject, Text: text, Key: fmt.Sprintf("cancelled:%s:%d", in.ID, count),
	})
	if err != nil {
		return err
	}
	return markIf(ctx, t, a, in.ID, cancelMailed{state}, func(ctx context.Context) error {
		if now, err := countCancelled(ctx, a); err != nil || now != count {
			return errors.Join(err, errMoreCancelled)
		}
		return nil
	})
}

// countCancelled counts the fulfillments of the order of a that are cancelled.
func countCancelled(ctx context.Context, a *action.Ctx) (int, error) {
	parts, err := partsOf(ctx, a, a.ID)
	count, others := 0, handedOver(parts)
	for _, part := range parts {
		if part.Data.Status == orders.StatusCancelled && !others[part.ID] {
			count++
		}
	}
	return count, err
}

func (t *Teller) cancelledMailFailed(ctx context.Context, asked queue.Job, _ error) error {
	var in mailJob
	if err := asked.Decode(&in); err != nil {
		return err
	}
	a, err := t.context(asked.Tenant, entities.Orders, in.ID)
	if err != nil {
		return err
	}
	order, err := records.One[cancelMailed](ctx, a.Records, a.RC, entities.Orders, in.ID)
	if err != nil || order.Data.CancelMail != orders.MailWaiting {
		return err
	}
	return mark(ctx, t, a, in.ID, cancelMailed{orders.MailFailed})
}
