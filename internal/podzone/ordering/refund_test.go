package ordering_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/migrations"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

func TestPayBack(t *testing.T) {
	s := shoptest.New(t, "ordering_refund")
	s.Partner("Shirts", "9", "4", "t-shirt")
	s.Partner("Posters", "7", "2", "poster")
	in := s.Order(product(s, "tee", "t-shirt", "8", "20", nil), product(s, "poster", "poster", "3", "15", nil))
	in["shippingCharged"] = "6"
	order := s.Place(in)
	operator, today := s.As(roles.Operator), time.Now().UTC().Format(time.DateOnly)
	pay := func(amount any) (uuid.UUID, error) {
		out, err := s.Run(operator, entities.Orders, entities.ActionPayBack, order,
			object{"amount": amount, "paidOn": today, "reference": " VCB 123 "})
		if err != nil {
			return uuid.Nil, err
		}
		return uuid.MustParse(out["id"].(string)), nil
	}
	is := func(status any, refunded any) {
		t.Helper()
		got := s.Get(entities.Orders, order)
		require.Equal(t, status, got["refundStatus"])
		require.EqualValues(t, refunded, got["refunded"])
	}
	is(nil, nil)
	_, err := pay(0)
	shoptest.RequireError(t, err, 409, "")

	parts := s.List(entities.Fulfillments, entities.OrderField, order)
	first := shoptest.Plain(t, parts[0].Data)["total"].(float64)
	_, err = s.Run(operator, entities.Fulfillments, entities.ActionCancel, parts[0].ID, object{"cancelReason": "x"})
	require.NoError(t, err)
	is("owed", nil)
	_, err = s.Run(operator, entities.Orders, entities.ActionForgetBuyer, order, nil)
	shoptest.RequireError(t, err, 409, "", "nobody could pay the buyer then")
	_, err = pay(first + 1)
	shoptest.RequireError(t, err, 409, "")
	_, err = s.Run(operator, entities.Orders, entities.ActionPayBack, order,
		object{"amount": first, "paidOn": "2020-01-01"})
	shoptest.RequireError(t, err, 422, "paidOn")

	for _, role := range []string{roles.Designer, roles.Viewer} {
		_, err = s.Run(s.As(role), entities.Orders, entities.ActionPayBack, order,
			object{"amount": first, "paidOn": today})
		shoptest.RequireError(t, err, 403, "", role)
	}

	// Two people pay at the same moment.
	var wait sync.WaitGroup
	ids, failed := make([]uuid.UUID, 2), make([]error, 2)
	for i := range 2 {
		wait.Go(func() { ids[i], failed[i] = pay(first) })
	}
	wait.Wait()
	if failed[0] != nil {
		ids[0], failed[0], failed[1] = ids[1], failed[1], failed[0]
	}
	require.NoError(t, failed[0])
	shoptest.RequireError(t, failed[1], 409, "")
	is("paid", first)
	payment := s.Get(entities.Refunds, ids[0])
	require.Equal(t, today, payment["paidOn"])
	require.Equal(t, "VCB 123", payment["reference"])

	_, err = s.Run(operator, entities.Orders, entities.ActionCancel, order, object{"cancelReason": "x"})
	require.NoError(t, err)
	is("owed", first)
	second, err := pay(41 - first)
	require.NoError(t, err, "only the difference")
	is("paid", 41)

	_, err = s.Run(operator, entities.Refunds, entities.ActionTakeBack, ids[0], object{"reason": " "})
	shoptest.RequireError(t, err, 422, "reason")
	_, err = s.Run(operator, entities.Refunds, entities.ActionTakeBack, ids[0], object{"reason": "another order"})
	require.NoError(t, err)
	is("owed", 41-first)
	require.Equal(t, "taken_back", s.Get(entities.Refunds, ids[0])["status"])
	_, err = s.Run(operator, entities.Refunds, entities.ActionTakeBack, ids[0], object{"reason": "again"})
	shoptest.RequireError(t, err, 409, "")
	_, err = pay(first)
	require.NoError(t, err)
	is("paid", 41)
	require.Len(t, s.List(entities.Refunds, entities.OrderField, order), 3)

	shoptest.RequireError(t, s.Set(entities.Refunds, second, object{"reference": "x"}), 403, "", "also for an admin")
	for _, role := range []string{roles.Designer, roles.Viewer} {
		_, err = s.Records.Get(context.Background(), entities.Refunds, second, s.As(role))
		require.Error(t, err, role)
	}
	_, err = s.Run(operator, entities.Orders, entities.ActionForgetBuyer, order, nil)
	require.NoError(t, err)
}

// The version before did not note whether anybody was paid back.
func TestOrdersFromBeforeOweTheirRefund(t *testing.T) {
	s := shoptest.New(t, "ordering_refund_before")
	s.Partner("Shirts", "9", "4")
	tee := product(s, "tee", "t-shirt", "8", "20", nil)
	cancelled, kept := s.Place(s.Order(tee)), s.Place(s.Order(tee))
	_, err := s.Run(s.As(roles.Operator), entities.Orders, entities.ActionCancel, cancelled, object{"cancelReason": "x"})
	require.NoError(t, err)
	ctx := context.Background()
	_, err = s.Pool.Exec(ctx, `UPDATE pod.pod_orders SET "refundStatus" = NULL;
		DELETE FROM meta_policies WHERE entity = 'pod.refunds'`)
	require.NoError(t, err)
	sql, err := migrations.FS.ReadFile("0024_refund_roles.up.sql")
	require.NoError(t, err)
	_, err = s.Pool.Exec(ctx, string(sql))
	require.NoError(t, err)
	require.Equal(t, "owed", s.Get(entities.Orders, cancelled)["refundStatus"])
	require.Nil(t, s.Get(entities.Orders, kept)["refundStatus"])
}

func TestMoneyBackForAnIssue(t *testing.T) {
	s := shoptest.New(t, "ordering_refund_issue")
	s.Partner("Shirts", "9", "4")
	in := s.Order(product(s, "tee", "t-shirt", "8", "20", nil))
	in["shippingCharged"] = "6"
	order := s.Place(in)
	part := s.List(entities.Fulfillments, entities.OrderField, order)[0].ID
	operator, today := s.As(roles.Operator), time.Now().UTC().Format(time.DateOnly)
	run := func(entity, name string, id uuid.UUID, in object) error {
		_, err := s.Run(operator, entity, name, id, in)
		return err
	}
	handle := func(refund any) error {
		return run(entities.Fulfillments, entities.ActionHandleIssue, part,
			object{"issueCost": 0, "issueRefund": refund, "issueResolution": "refund"})
	}
	require.NoError(t, run(entities.Fulfillments, entities.ActionShip, part,
		object{"shipmentStatus": "delivered", "carrier": "DHL"}))
	require.NoError(t, run(entities.Fulfillments, entities.ActionOpenIssue, part, object{"issueType": "artwork_issue"}))
	margin := s.Get(entities.Orders, order)["margin"].(float64)
	shoptest.RequireError(t, handle(nil), 422, "issueRefund")
	shoptest.RequireError(t, handle(27), 422, "issueRefund", "the buyer paid 26")
	require.Nil(t, s.Get(entities.Orders, order)["refundStatus"])
	require.NoError(t, handle(12.5))
	got := s.Get(entities.Orders, order)
	require.Equal(t, "owed", got["refundStatus"])
	require.InDelta(t, 12.5, got["refund"], 0.00001)
	require.InDelta(t, margin-12.5, got["margin"], 0.00001)

	require.NoError(t, run(entities.Orders, entities.ActionPayBack, order, object{"amount": 12.5, "paidOn": today}))
	shoptest.RequireError(t, handle(10), 409, "", "the buyer has 12.5 already")
	require.InDelta(t, 12.5, s.Get(entities.Fulfillments, part)["issueRefund"], 0.00001, "nothing of it is kept")
	require.NoError(t, handle(20))
	require.Equal(t, "owed", s.Get(entities.Orders, order)["refundStatus"])
	shoptest.RequireError(t, run(entities.Orders, entities.ActionPayBack, order,
		object{"amount": 20, "paidOn": today}), 409, "", "only the difference is open")
	require.NoError(t, run(entities.Orders, entities.ActionPayBack, order, object{"amount": 7.5, "paidOn": today}))

	require.NoError(t, run(entities.Fulfillments, entities.ActionSetIssueStatus, part, object{"issueStatus": "resolved"}))
	require.NoError(t, run(entities.Orders, entities.ActionForgetBuyer, order, nil))
	shoptest.RequireError(t, handle(21), 409, "", "nobody could pay it")
	require.NoError(t, handle(20))
}

func TestPayManyBack(t *testing.T) {
	s := shoptest.New(t, "ordering_refund_many")
	s.Partner("Shirts", "9", "4")
	tee := product(s, "tee", "t-shirt", "8", "20", nil)
	cancelled := func() uuid.UUID {
		id := s.Place(s.Order(tee))
		_, err := s.Run(s.As(roles.Operator), entities.Orders, entities.ActionCancel, id, object{"cancelReason": "x"})
		require.NoError(t, err)
		return id
	}
	const gone = "This order is gone, or you may not change it."
	first, second, third, open := cancelled(), cancelled(), cancelled(), s.Place(s.Order(tee))
	today := time.Now().UTC().Format(time.DateOnly)
	one := func(id uuid.UUID, amount any) object { return object{"id": id, "amount": amount} }
	pay := func(role, day string, many ...object) ([]string, error) {
		out, err := s.Run(s.As(role), entities.Orders, entities.ActionPayBackMany, uuid.Nil,
			object{"orders": many, "paidOn": day, "reference": "FILE 7"})
		if err != nil {
			return nil, err
		}
		var said []string
		for i, answer := range out["orders"].([]any) {
			require.Equal(t, many[i]["id"].(uuid.UUID).String(), answer.(object)["id"])
			said = append(said, answer.(object)["error"].(string))
		}
		return said, nil
	}
	_, err := pay(roles.Operator, today)
	shoptest.RequireError(t, err, 422, "orders")
	_, err = pay(roles.Operator, today, slices.Repeat([]object{one(first, 20)}, 101)...)
	shoptest.RequireError(t, err, 422, "orders")
	said, err := pay(roles.Viewer, today, one(first, 20))
	require.NoError(t, err)
	require.Equal(t, []string{gone}, said, "a person can have the right in one store and not in another")
	require.Empty(t, s.List(entities.Refunds, entities.OrderField, first))

	said, err = pay(roles.Operator, "2020-01-01", one(first, 20))
	require.NoError(t, err)
	require.Equal(t, []string{"paidOn must not be before the order"}, said)

	said, err = pay(roles.Operator, today,
		one(first, 20), one(first, 20), one(second, 19), one(open, 20), one(uuid.New(), 20), one(third, 20))
	require.NoError(t, err)
	require.Equal(t, []string{
		"", "Nothing is to pay back for this order now.", "The amount to pay back is $20.00 now.",
		"Nothing is to pay back for this order now.", gone, "",
	}, said)
	for id, status := range map[uuid.UUID]any{first: "paid", second: "owed", third: "paid", open: nil} {
		require.Equal(t, status, s.Get(entities.Orders, id)["refundStatus"])
	}
	paid := s.List(entities.Refunds, entities.OrderField, first)
	require.Len(t, paid, 1)
	require.Equal(t, "FILE 7", shoptest.Plain(t, paid[0].Data)["reference"])

	stranger := s.As(roles.Operator)
	stranger.ScopedRoles[0].ScopeID = s.Add(entities.Stores, object{"name": "Other"}).String()
	out, err := s.Run(stranger, entities.Orders, entities.ActionPayBackMany, uuid.Nil,
		object{"orders": []object{one(second, 20)}, "paidOn": today})
	require.NoError(t, err)
	require.Equal(t, gone, out["orders"].([]any)[0].(object)["error"])
	require.Equal(t, "owed", s.Get(entities.Orders, second)["refundStatus"])
}

func TestPaidBackMail(t *testing.T) {
	s := shoptest.New(t, "ordering_paid_mail")
	s.Partner("Shirts", "9", "4", "t-shirt")
	tee := product(s, "tee", "t-shirt", "8", "20", nil)
	operator, today := s.As(roles.Operator), time.Now().UTC().Format(time.DateOnly)
	owed := func(email string) uuid.UUID {
		t.Helper()
		in := s.Order(tee)
		in["email"] = email
		id := s.Place(in)
		_, err := s.Run(operator, entities.Orders, entities.ActionCancel, id, object{"cancelReason": "sold out"})
		require.NoError(t, err)
		return id
	}
	pay := func(order uuid.UUID) uuid.UUID {
		t.Helper()
		out, err := s.Run(operator, entities.Orders, entities.ActionPayBack, order,
			object{"amount": 20, "paidOn": today, "reference": "VCB 123"})
		require.NoError(t, err)
		return uuid.MustParse(out["id"].(string))
	}
	turn := func(on bool) {
		t.Helper()
		require.NoError(t, s.Set(entities.Stores, s.Store, object{"mailWhenPaidBack": on}))
	}
	state := func(payment uuid.UUID) any { return s.Get(entities.Refunds, payment)["buyerMail"] }

	require.Nil(t, state(pay(owed("ann@example.com"))), "the store has it off")
	turn(true)

	// The first one is a mistake that somebody sees in time.
	order := owed("ann@example.com")
	wrong := pay(order)
	require.Equal(t, "waiting", state(wrong))
	s.Work()
	require.Empty(t, s.Mails.Sent)
	_, err := s.Run(operator, entities.Refunds, entities.ActionTakeBack, wrong, object{"reason": "another order"})
	require.NoError(t, err)
	right := pay(order)
	s.Later()
	require.Nil(t, state(wrong))
	require.Equal(t, "sent", state(right))
	require.Len(t, s.Mails.Sent, 1)
	mail := s.Mails.Sent[0]
	require.Equal(t, "ann@example.com", mail.To)
	require.Contains(t, mail.Text, "$20.00")
	require.NotContains(t, mail.Text, "VCB")
	require.Equal(t, "paid", s.Get(entities.Orders, order)["refundStatus"])

	// Several at once, and those of long ago.
	many := func(order uuid.UUID, quiet bool) uuid.UUID {
		t.Helper()
		_, err := s.Run(operator, entities.Orders, entities.ActionPayBackMany, uuid.Nil, object{
			"orders": []object{{"id": order, "amount": 20}}, "paidOn": today, "quiet": quiet,
		})
		require.NoError(t, err)
		paid := s.List(entities.Refunds, entities.OrderField, order)
		require.Len(t, paid, 1)
		return paid[0].ID
	}
	require.Nil(t, state(many(owed("old@example.com"), true)))
	told := many(owed("bob@example.com"), false)
	s.Later()
	require.Equal(t, "sent", state(told))
	require.Len(t, s.Mails.Sent, 2)
	require.Equal(t, "bob@example.com", s.Mails.Sent[1].To)

	noAddress := pay(owed(""))
	s.Later()
	require.Equal(t, "no_address", state(noAddress))
	off := pay(owed("dan@example.com"))
	turn(false)
	s.Later()
	require.Nil(t, state(off))

	turn(true)
	s.Mails.Fails = errors.New("the mail server does not answer")
	away := pay(owed("eve@example.com"))
	for range 6 {
		s.Later()
	}
	require.Equal(t, "failed", state(away))
	require.Len(t, s.Mails.Sent, 2)
}
