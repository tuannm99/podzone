package guard

import (
	"context"
	"maps"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/selling"
)

// Sends is what the service can send to buyers.
type Sends struct{ Texts, Mails bool }

// Store keeps the address of the public page and the shipping prices in one form.
type Store struct {
	action.Backend
	Sends Sends
}

// Create implements action.Backend.
func (g Store) Create(
	ctx context.Context, entity string, data action.Object, rc *permission.RequestContext, reason *string,
) (action.Record, error) {
	data, err := g.form(entity, data)
	if err != nil {
		return action.Record{}, err
	}
	return g.Backend.Create(ctx, entity, data, rc, reason)
}

// Update implements action.Backend.
func (g Store) Update(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	expectedVersion int32,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	data, err := g.form(entity, data)
	if err != nil {
		return action.Record{}, err
	}
	return g.Backend.Update(ctx, entity, id, expectedVersion, data, rc, reason)
}

// Transition implements action.Backend.
func (g Store) Transition(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	move action.Move,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	data, err := g.form(entity, data)
	if err != nil {
		return action.Record{}, err
	}
	return g.Backend.Transition(ctx, entity, id, move, data, rc, reason)
}

func (g Store) form(entity string, in action.Object) (action.Object, error) {
	data, err := storeAddress(entity, in)
	if err != nil || entity != entities.Stores {
		return data, err
	}
	if string(data[entities.SMSWhenShipped]) == "true" && !g.Sends.Texts {
		return nil, invalid(entities.SMSWhenShipped, "SMS is not set up on this server")
	}
	for _, field := range []string{
		entities.MailWhenOrdered, entities.MailWhenShipped, entities.MailWhenCancelled, entities.MailWhenPaidBack,
	} {
		if string(data[field]) == "true" && !g.Sends.Mails {
			return nil, invalid(field, "mail is not set up on this server")
		}
	}
	sent, has := data[entities.ShippingPrices]
	if !has || string(sent) == "null" {
		return data, nil
	}
	prices, err := selling.Read(sent)
	if err != nil {
		return nil, invalid(entities.ShippingPrices, err.Error())
	}
	data = maps.Clone(data)
	data[entities.ShippingPrices] = selling.Write(prices)
	return data, nil
}

// storeAddress makes "Tee Shop" tee-shop, and an empty text null: two stores without one are no conflict.
func storeAddress(entity string, in action.Object) (action.Object, error) {
	if _, sent := in[entities.StoreAddress]; !sent || entity != entities.Stores {
		return in, nil
	}
	data := trimmed(in, entities.StoreAddress)
	written := data[entities.StoreAddress]
	address := Code(text(written))
	switch {
	case address != "":
		data[entities.StoreAddress] = raw(address)
	case string(written) == `""`:
		data[entities.StoreAddress] = raw(nil)
	case text(written) != "":
		return nil, invalid(entities.StoreAddress, "needs a letter from a to z or a digit")
	}
	return data, nil
}
