package ordering_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/messaging/sms"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

func TestTheBuyerGetsOneSMSWhenTheOrderIsOnItsWay(t *testing.T) {
	s := shoptest.New(t, "ordering_tell")
	s.Partner("Tees", "7", "2", "t-shirt")
	tee := product(s, "tee", "t-shirt", "", "20", nil)
	work := func(phone, country string) uuid.UUID {
		t.Helper()
		in := s.Order(tee)
		in["phone"], in["country"] = phone, country
		return s.List(entities.Fulfillments, entities.OrderField, s.Place(in))[0].ID
	}
	ship := func(id uuid.UUID, status, tracking string) {
		t.Helper()
		_, err := s.Run(s.As(roles.Operator), entities.Fulfillments, entities.ActionShip, id, object{
			"shipmentStatus": status, "carrier": "GHN", "trackingNumber": tracking,
		})
		require.NoError(t, err)
	}
	state := func(id uuid.UUID) any { return s.Get(entities.Fulfillments, id)["buyerSms"] }

	// It is off, and work that was sent before stays silent when it is turned on.
	before := work("0901234567", "VN")
	ship(before, "in_transit", "OLD")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"smsWhenShipped": true, "name": "Áo Đẹp"}))
	ship(before, "in_transit", "OLD-2")
	s.Later()
	require.Nil(t, state(before))
	require.Empty(t, s.Texts.Sent)

	// The number is corrected before the SMS goes, and later changes send no other one.
	first := work("0901 234 567", "VN")
	ship(first, "label_ready", "TYPO")
	require.Nil(t, state(first))
	ship(first, "in_transit", "TYPO")
	require.Equal(t, "waiting", state(first))
	s.Work()
	require.Empty(t, s.Texts.Sent, "there is time to correct the number")
	ship(first, "in_transit", "GHN-1")
	s.Later()
	require.Equal(t, "sent", state(first))
	ship(first, "in_transit", "")
	ship(first, "in_transit", "GHN-2")
	s.Later()
	require.Equal(t, []sms.Message{{
		Tenant: s.Tenant, To: "+84901234567", Key: "shipped:" + first.String(),
		Text: "Ao Dep: don hang cua ban da duoc gui qua GHN, ma van don GHN-1.",
	}}, s.Texts.Sent)

	// Marking the work shipped does the same when the tracking number is known.
	marked := work("(415) 555-0134", "US")
	ship(marked, "label_ready", "1Z")
	for range 2 {
		_, err := s.Run(s.As(roles.Operator), entities.Fulfillments, entities.ActionAdvance, marked, nil)
		require.NoError(t, err)
	}
	s.Later()
	require.Equal(t, "sent", state(marked))
	require.Equal(t, "+14155550134", s.Texts.Sent[1].To)

	unknown := work("555", "US")
	ship(unknown, "in_transit", "1Z")
	s.Later()
	require.Equal(t, "no_number", state(unknown))

	// Taken back in time, and sent for good later.
	back := work("0901234567", "VN")
	ship(back, "in_transit", "1Z")
	ship(back, "in_transit", "")
	s.Later()
	require.Nil(t, state(back))
	ship(back, "in_transit", "1Z")
	require.Equal(t, "waiting", state(back))

	require.Len(t, s.Texts.Sent, 2)
	s.Texts.Fails = sms.ErrLimit
	for range 6 {
		s.Later()
	}
	require.Equal(t, "failed", state(back))

	s.Texts.Fails = sms.ErrCountry
	far := work("+4915123456789", "DE")
	ship(far, "in_transit", "1Z")
	s.Later()
	require.Equal(t, "no_number", state(far))

	// A provider that is away for a moment.
	s.Texts.Fails = errors.New("the provider does not answer")
	away := work("0901234567", "VN")
	ship(away, "in_transit", "1Z")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"smsWhenShipped": false}))
	s.Later()
	require.Nil(t, state(away), "the store turned it off")
	require.Len(t, s.Texts.Sent, 2)
}

func TestTheBuyerGetsOneMailWhenTheOrderIsOnItsWay(t *testing.T) {
	s := shoptest.New(t, "ordering_shipped_mail")
	s.Partner("Tees", "7", "2", "t-shirt")
	tee := product(s, "tee", "t-shirt", "", "20", nil)
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"mailWhenShipped": true, "smsWhenShipped": true}))
	work := func(email string) (order, id uuid.UUID) {
		t.Helper()
		in := s.Order(tee)
		in["email"], in["phone"], in["country"] = email, "0901234567", "VN"
		order = s.Place(in)
		return order, s.List(entities.Fulfillments, entities.OrderField, order)[0].ID
	}
	ship := func(id uuid.UUID, tracking string) {
		t.Helper()
		at := tenantctx.WithOrigin(tenantctx.With(t.Context(), s.Tenant), s.Tenant, "https://acme.example.com")
		_, err := s.Actions.Invoke(at, action.Call{
			Entity: entities.Fulfillments, Name: entities.ActionShip, ID: id, RC: s.As(roles.Operator),
			Input: shoptest.Data(object{"shipmentStatus": "in_transit", "carrier": "GHN", "trackingNumber": tracking}),
		})
		require.NoError(t, err)
	}
	state := func(id uuid.UUID) []any {
		got := s.Get(entities.Fulfillments, id)
		return []any{got["buyerMail"], got["buyerSms"]}
	}

	// The number is corrected in time, and the link is there once the page is open. Later changes send nothing.
	order, first := work("ann@example.com")
	ship(first, "TYPO")
	require.Equal(t, []any{"waiting", "waiting"}, state(first))
	s.Work()
	require.Empty(t, s.Mails.Sent)
	ship(first, "GHN-1")
	shared, err := s.Run(s.As(roles.Operator), entities.Orders, entities.ActionShare, order, object{"open": true})
	require.NoError(t, err)
	s.Later()
	ship(first, "")
	ship(first, "GHN-2")
	s.Later()
	require.Equal(t, []any{"sent", "sent"}, state(first))
	require.Len(t, s.Texts.Sent, 1)
	require.Len(t, s.Mails.Sent, 1)
	mail := s.Mails.Sent[0]
	require.Equal(t, "ann@example.com", mail.To)
	require.Equal(t, "shipped:"+first.String(), mail.Key)
	require.Contains(t, mail.Text, "GHN-1")
	require.Contains(t, mail.Text, "https://acme.example.com/order/"+shared["shareKey"].(string))
	require.Nil(t, s.Get(entities.Orders, order)["buyerMail"], "that is the other mail")

	// Without an open page there is no link, and without an address no mail. The SMS goes out all the same.
	_, second := work("bob@example.com")
	ship(second, "GHN-3")
	_, silent := work("")
	ship(silent, "GHN-4")
	s.Later()
	require.NotContains(t, s.Mails.Sent[1].Text, "://")
	require.Equal(t, []any{"no_address", "sent"}, state(silent))

	// One that fails does not send the other one again.
	s.Mails.Fails = errors.New("the mail server does not answer")
	_, away := work("cat@example.com")
	ship(away, "GHN-5")
	for range 6 {
		s.Later()
	}
	require.Equal(t, []any{"failed", "sent"}, state(away))
	require.Len(t, s.Texts.Sent, 4)

	// Turned off in time.
	s.Mails.Fails = nil
	_, off := work("dan@example.com")
	ship(off, "GHN-6")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"mailWhenShipped": false}))
	s.Later()
	require.Equal(t, []any{nil, "sent"}, state(off))
	require.Len(t, s.Mails.Sent, 2)
}
