package ordering_test

import (
	"context"
	"maps"
	"testing"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

func TestCancel(t *testing.T) {
	s := shoptest.New(t, "ordering_cancel")
	s.Partner("Shirts", "9", "4", "t-shirt")
	s.Partner("Posters", "7", "2", "poster")
	tee, poster := product(s, "tee", "t-shirt", "8", "20", nil), product(s, "poster", "poster", "3", "15", nil)
	operator := s.As(roles.Operator)
	run := func(entity, name string, id uuid.UUID, in object) (object, error) {
		return s.Run(operator, entity, name, id, in)
	}
	place := func(variants ...uuid.UUID) (uuid.UUID, []uuid.UUID) {
		in := s.Order(variants...)
		in["shippingCharged"] = "6"
		id := s.Place(in)
		var parts []uuid.UUID
		for _, part := range s.List(entities.Fulfillments, entities.OrderField, id) {
			parts = append(parts, part.ID)
		}
		return id, parts
	}

	order, parts := place(tee, poster)
	require.Len(t, parts, 2)
	_, err := run(entities.Fulfillments, entities.ActionAdvance, parts[0], nil)
	require.NoError(t, err)
	_, err = run(entities.Orders, entities.ActionCancel, order, object{"cancelReason": "late"})
	shoptest.RequireError(t, err, 409, "")
	require.Equal(t, "queued", s.Get(entities.Fulfillments, parts[1])["status"], "all or none")

	_, err = run(entities.Fulfillments, entities.ActionCancel, parts[0], object{"cancelReason": " "})
	shoptest.RequireError(t, err, 422, "cancelReason")
	misprint := object{"cancelReason": "misprint", "fulfillmentCost": 5}
	out, err := run(entities.Fulfillments, entities.ActionCancel, parts[0], misprint)
	require.NoError(t, err)
	require.Equal(t, "cancelled", out["status"])
	require.Equal(t, "queued", out["orderStatus"], "the other part goes on")
	made := s.Get(entities.Fulfillments, parts[0])
	require.Equal(t, made["total"], s.Get(entities.Orders, order)["refund"])
	require.EqualValues(t, -5, made["margin"])
	require.Equal(t, "misprint", made["cancelReason"])
	require.NotNil(t, made["cancelledAt"])
	_, err = run(entities.Fulfillments, entities.ActionPlan, parts[0], object{"assignee": "Kim"})
	shoptest.RequireError(t, err, 409, "")

	out, err = run(entities.Orders, entities.ActionCancel, order, object{"cancelReason": "the buyer changed their mind"})
	require.NoError(t, err)
	require.Equal(t, "cancelled", out["status"])
	stored := s.Get(entities.Orders, order)
	require.Equal(t, "cancelled", stored["status"])
	require.EqualValues(t, -5, stored["margin"], "the shipping goes back to the buyer too")
	require.EqualValues(t, 41, stored["refund"])
	require.EqualValues(t, 41, stored["total"], "what was ordered stays")
	require.Equal(t, "misprint", s.Get(entities.Fulfillments, parts[0])["cancelReason"])

	order, _ = place(tee)
	for _, role := range []string{roles.Designer, roles.Viewer} {
		_, err = s.Run(s.As(role), entities.Orders, entities.ActionCancel, order, object{"cancelReason": "x"})
		shoptest.RequireError(t, err, 403, "", role)
	}
}

func TestChangeContact(t *testing.T) {
	s := shoptest.New(t, "ordering_contact")
	s.Partner("Shirts", "9", "4")
	order := s.Place(s.Order(product(s, "tee", "t-shirt", "8", "20", nil)))
	operator := s.As(roles.Operator)
	fixed := object{
		"customerName": " Alex Pod-Zone ", "email": "alex@example.org", "phone": "", "addressLine1": "10 Main St",
		"city": "Austin", "region": "TX", "postalCode": "78701",
	}
	change := func(who *permission.RequestContext, in object) error {
		_, err := s.Run(who, entities.Orders, entities.ActionChangeContact, order, in)
		return err
	}
	require.NoError(t, change(operator, fixed))
	require.Equal(t, "Alex Pod-Zone", s.Get(entities.Orders, order)["customerName"])
	contact := shoptest.Plain(t, s.List(entities.OrderContacts, entities.OrderField, order)[0].Data)
	require.Equal(t, "10 Main St", contact["addressLine1"])
	require.Equal(t, "TX", contact["region"])
	require.Empty(t, contact["phone"])
	part := s.List(entities.Fulfillments, entities.OrderField, order)[0]
	require.Equal(t, "Alex Pod-Zone", shoptest.Plain(t, part.Data)["customerName"])
	require.NoError(t, change(operator, fixed), "nothing new is fine")

	shoptest.RequireError(t, change(operator, with(maps.Clone(fixed), "city", "")), 422, "city")
	shoptest.RequireError(t, change(operator, with(maps.Clone(fixed), "country", "DE")), 400, "")
	shoptest.RequireError(t, change(s.As(roles.Designer), fixed), 403, "")
	_, err := s.Run(operator, entities.Orders, entities.ActionCancel, order, object{"cancelReason": "x"})
	require.NoError(t, err)
	shoptest.RequireError(t, change(operator, fixed), 409, "")
}

func TestNotes(t *testing.T) {
	s := shoptest.New(t, "ordering_notes")
	s.Partner("Shirts", "9", "4")
	order := s.Place(s.Order(product(s, "tee", "t-shirt", "8", "20", nil)))
	ctx := context.Background()
	write := func(role, text string) (uuid.UUID, error) {
		note, err := s.Records.Create(ctx, entities.OrderNotes, shoptest.Data(object{
			"storeId": s.Store, "orderId": order, "text": text,
		}), s.As(role), nil)
		return note.ID, err
	}
	id, err := write(roles.Operator, "Call before noon")
	require.NoError(t, err)
	_, err = write(roles.Operator, " \n")
	shoptest.RequireError(t, err, 422, "text")
	_, err = write(roles.Viewer, "Hello")
	shoptest.RequireError(t, err, 403, "")
	for role, may := range map[string]bool{
		roles.StoreManager: true, roles.Operator: true, roles.Designer: false, roles.Viewer: false,
	} {
		_, err = s.Records.Get(ctx, entities.OrderNotes, id, s.As(role))
		require.Equal(t, may, err == nil, "%s: %v", role, err)
	}
	shoptest.RequireError(t, s.Set(entities.OrderNotes, id, object{"text": "Never"}), 403, "", "also for an admin")
	_, err = s.Records.Delete(ctx, entities.OrderNotes, id, 1, s.As(roles.Operator), nil)
	shoptest.RequireError(t, err, 403, "")
}
