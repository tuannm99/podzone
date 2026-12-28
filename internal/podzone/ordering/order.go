package ordering

import (
	"context"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

type orderChanged struct {
	ID     uuid.UUID `json:"id"`
	Status string    `json:"status"`
}

func partsOf(ctx context.Context, a *action.Ctx, order uuid.UUID) ([]records.Stored[fulfillmentData], error) {
	return records.All[fulfillmentData](ctx, a.Records, a.RC, entities.Fulfillments, "",
		[2]string{entities.OrderField, order.String()})
}

// cancelOrder cancels all fulfillments of an order.
func (s service) cancelOrder(ctx context.Context, a *action.Ctx, _ orderData, in struct {
	CancelReason string `json:"cancelReason"`
},
) (orderChanged, error) {
	out := orderChanged{ID: a.ID}
	err := s.alone(ctx, a, a.ID, func(ctx context.Context) error {
		parts, err := partsOf(ctx, a, a.ID)
		if err != nil {
			return err
		}
		work := make([]*orders.Fulfillment, 0, len(parts))
		for _, part := range parts {
			work = append(work, part.Data.fulfillment())
		}
		if err := orders.CancelAll(work, in.CancelReason, now()); err != nil {
			return err
		}
		for i, part := range parts {
			before := records.Object(part.Data.with(part.Data.fulfillment()))
			after := records.Object(part.Data.with(work[i]))
			if err := update(ctx, a, entities.Fulfillments, part.ID, part.Version, before, after); err != nil {
				return err
			}
		}
		out.Status, err = followOrder(ctx, a, a.ID, true)
		return err
	})
	return out, asError(err)
}

type contactInput struct {
	CustomerName string `json:"customerName"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	AddressLine1 string `json:"addressLine1"`
	AddressLine2 string `json:"addressLine2"`
	City         string `json:"city"`
	Region       string `json:"region"`
	PostalCode   string `json:"postalCode"`
}

// changeContact replaces the name, the contact and the address of the buyer. The country stays, because it
// decides which partner makes the order.
func (s service) changeContact(
	ctx context.Context, a *action.Ctx, _ orderData, in contactInput,
) (orderChanged, error) {
	out := orderChanged{ID: a.ID}
	err := s.alone(ctx, a, a.ID, func(ctx context.Context) error {
		var order orderData
		// Another change may have ended while this one waited for the lock.
		if err := a.LoadRecord(ctx, &order); err != nil {
			return err
		}
		out.Status = order.Status
		buyer, address, err := orders.CheckBuyer(
			orders.Buyer{Name: in.CustomerName, Email: in.Email, Phone: in.Phone},
			orders.Address{
				Line1: in.AddressLine1, Line2: in.AddressLine2, City: in.City, Region: in.Region,
				PostalCode: in.PostalCode, Country: order.Country,
			},
		)
		if err != nil {
			return err
		}
		parts, err := partsOf(ctx, a, a.ID)
		if err != nil {
			return err
		}
		work := make([]*orders.Fulfillment, 0, len(parts))
		for _, part := range parts {
			work = append(work, part.Data.fulfillment())
		}
		if err := orders.MayCorrectBuyer(work); err != nil {
			return err
		}
		if err := replaceContact(ctx, a, buyer, address); err != nil {
			return err
		}
		return rename(ctx, a, order.CustomerName, buyer.Name, parts)
	})
	return out, asError(err)
}

func replaceContact(ctx context.Context, a *action.Ctx, buyer orders.Buyer, address orders.Address) error {
	contacts, err := records.All[contactData](ctx, a.Records, a.RC, entities.OrderContacts, "",
		[2]string{entities.OrderField, a.ID.String()})
	if err != nil {
		return err
	}
	for _, contact := range contacts {
		changed := contact.Data
		changed.Email, changed.Phone = buyer.Email, buyer.Phone
		changed.AddressLine1, changed.AddressLine2 = address.Line1, address.Line2
		changed.City, changed.Region, changed.PostalCode = address.City, address.Region, address.PostalCode
		if err := update(ctx, a, entities.OrderContacts, contact.ID, contact.Version,
			records.Object(contact.Data), records.Object(changed)); err != nil {
			return err
		}
	}
	return nil
}

type named struct {
	CustomerName string `json:"customerName"`
}

// rename changes the name of the buyer on the order and on the copies in its fulfillments.
func rename(
	ctx context.Context, a *action.Ctx, before, after string, parts []records.Stored[fulfillmentData],
) error {
	from, to := records.Object(named{before}), records.Object(named{after})
	if err := update(ctx, a, entities.Orders, a.ID, a.Current.Version, from, to); err != nil {
		return err
	}
	return renameParts(ctx, a, before, after, parts)
}

func renameParts(
	ctx context.Context, a *action.Ctx, before, after string, parts []records.Stored[fulfillmentData],
) error {
	from, to := records.Object(named{before}), records.Object(named{after})
	for _, part := range parts {
		if err := update(ctx, a, entities.Fulfillments, part.ID, part.Version, from, to); err != nil {
			return err
		}
	}
	return nil
}
