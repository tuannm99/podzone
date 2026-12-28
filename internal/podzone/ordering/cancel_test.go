package ordering_test

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

func TestForgetBuyer(t *testing.T) {
	s := shoptest.New(t, "ordering_forget")
	s.Partner("Shirts", "9", "4")
	order := s.Place(s.Order(product(s, "tee", "t-shirt", "8", "20", nil)))
	operator, ctx := s.As(roles.Operator), context.Background()
	run := func(who *permission.RequestContext, entity, name string, id uuid.UUID, in object) error {
		_, err := s.Run(who, entity, name, id, in)
		return err
	}
	forget := func(role string) error {
		return run(s.As(role), entities.Orders, entities.ActionForgetBuyer, order, nil)
	}
	_, err := s.Records.Create(ctx, entities.OrderNotes, shoptest.Data(object{
		"storeId": s.Store, "orderId": order, "text": "Alex lives behind 1 Main St",
	}), operator, nil)
	require.NoError(t, err)
	require.NoError(t, run(operator, entities.Orders, entities.ActionShare, order, object{"open": true}))
	shoptest.RequireError(t, forget(roles.Operator), 409, "", "somebody still has to send it")

	part := s.List(entities.Fulfillments, entities.OrderField, order)[0].ID
	for range 2 {
		require.NoError(t, run(operator, entities.Fulfillments, entities.ActionAdvance, part, nil))
	}
	require.NoError(t, run(operator, entities.Fulfillments, entities.ActionShip, part, object{
		"shipmentStatus": "delivered", "carrier": "DHL",
	}))
	require.NoError(t, run(operator, entities.Fulfillments, entities.ActionOpenIssue, part, object{
		"issueType": "reprint_request",
	}))
	shoptest.RequireError(t, forget(roles.Operator), 409, "", "the buyer waits for an answer")
	require.NoError(t, run(operator, entities.Fulfillments, entities.ActionSetIssueStatus, part, object{
		"issueStatus": "resolved",
	}))
	for _, role := range []string{roles.Designer, roles.Viewer} {
		shoptest.RequireError(t, forget(role), 403, "", role)
	}
	before := s.Get(entities.Orders, order)
	require.NoError(t, forget(roles.Operator))
	require.NoError(t, forget(roles.Operator), "again is fine")

	after := s.Get(entities.Orders, order)
	require.Equal(t, "-", after["customerName"])
	require.Nil(t, after["shareKey"], "the page for the buyer is closed")
	for _, kept := range []string{"title", "total", "country", "reference", "status"} {
		require.Equal(t, before[kept], after[kept], kept)
	}
	require.Equal(t, "-", s.Get(entities.Fulfillments, part)["customerName"])
	contact := shoptest.Plain(t, s.List(entities.OrderContacts, entities.OrderField, order)[0].Data)
	for field, value := range map[string]any{
		"email": nil, "phone": nil, "addressLine1": "-", "addressLine2": nil, "city": "-", "region": nil,
		"postalCode": nil,
	} {
		if value == nil {
			require.Empty(t, contact[field], field)
			continue
		}
		require.Equal(t, value, contact[field], field)
	}
	require.Equal(t, "-", shoptest.Plain(t, s.List(entities.OrderNotes, entities.OrderField, order)[0].Data)["text"])

	// The history of metap waits in the outbox. It never had the name or the key.
	rows, err := s.Pool.Query(ctx, `SELECT payload::text FROM meta_outbox_events WHERE topic = 'audit.entry'
		AND aggregate_type IN ('pod.orders', 'pod.fulfillments')`)
	require.NoError(t, err)
	entries, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	for _, entry := range entries {
		require.NotContains(t, entry, "Alex")
		require.NotRegexp(t, `[0-9a-f]{40}`, entry)
	}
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

func TestTheBuyerHearsWhatWasCancelled(t *testing.T) {
	s := shoptest.New(t, "ordering_cancelled_mail")
	s.Partner("Shirts", "9", "4", "t-shirt")
	s.Partner("Posters", "7", "2", "poster")
	tee, poster := product(s, "tee", "t-shirt", "8", "20", nil), product(s, "poster", "poster", "3", "15", nil)
	place := func(email string) (uuid.UUID, []uuid.UUID) {
		in := s.Order(tee, poster)
		in["shippingCharged"], in["email"] = "6", email
		id := s.Place(in)
		var parts []uuid.UUID
		for _, part := range s.List(entities.Fulfillments, entities.OrderField, id) {
			parts = append(parts, part.ID)
		}
		return id, parts
	}
	cancel := func(entity string, id uuid.UUID) {
		t.Helper()
		_, err := s.Run(s.As(roles.Operator), entity, entities.ActionCancel, id, object{"cancelReason": "our secret"})
		require.NoError(t, err)
	}
	state := func(id uuid.UUID) any { return s.Get(entities.Orders, id)["cancelMail"] }

	silent, _ := place("ann@example.com")
	cancel(entities.Orders, silent)
	require.Nil(t, state(silent), "the store has it off")

	require.NoError(t, s.Set(entities.Stores, s.Store, object{"mailWhenCancelled": true}))
	// Two parts one after the other are one mail.
	both, parts := place("ann@example.com")
	cancel(entities.Fulfillments, parts[0])
	require.Equal(t, "waiting", state(both))
	s.Work()
	require.Empty(t, s.Mails.Sent)
	cancel(entities.Fulfillments, parts[1])
	s.Later()
	require.Equal(t, "sent", state(both))
	require.Len(t, s.Mails.Sent, 1)
	mail := s.Mails.Sent[0]
	require.Equal(t, "ann@example.com", mail.To)
	require.NotContains(t, mail.Subject, "part")
	require.Contains(t, mail.Text, "$41.00")
	require.NotContains(t, mail.Text, "secret")

	// A part, and the rest after that mail.
	later, parts := place("bob@example.com")
	cancel(entities.Fulfillments, parts[0])
	s.Later()
	require.Contains(t, s.Mails.Sent[1].Subject, "A part of")
	cancel(entities.Orders, later)
	require.Equal(t, "waiting", state(later))
	s.Later()
	require.Len(t, s.Mails.Sent, 3)
	require.NotContains(t, s.Mails.Sent[2].Subject, "part")
	require.NotEqual(t, s.Mails.Sent[1].Key, s.Mails.Sent[2].Key)

	// The rest at the moment when the mail goes out.
	racing, parts := place("cat@example.com")
	cancel(entities.Fulfillments, parts[0])
	s.Mails.Meanwhile = func() { cancel(entities.Fulfillments, parts[1]) }
	for range 3 {
		s.Later()
	}
	require.Equal(t, "sent", state(racing))
	require.Len(t, s.Mails.Sent, 5)
	require.Contains(t, s.Mails.Sent[4].Text, "$41.00")

	noAddress, _ := place("")
	cancel(entities.Orders, noAddress)
	off, _ := place("dan@example.com")
	s.Later()
	require.Equal(t, "no_address", state(noAddress))
	cancel(entities.Orders, off)
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"mailWhenCancelled": false}))
	s.Later()
	require.Nil(t, state(off))

	require.NoError(t, s.Set(entities.Stores, s.Store, object{"mailWhenCancelled": true}))
	s.Mails.Fails = errors.New("the mail server does not answer")
	away, _ := place("eve@example.com")
	cancel(entities.Orders, away)
	for range 6 {
		s.Later()
	}
	require.Equal(t, "failed", state(away))
	require.Len(t, s.Mails.Sent, 5)
}
