package checkoutapi_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/messaging/outmail"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/checkoutpb"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

func TestTheBuyerGetsOneMailWithTheLink(t *testing.T) {
	s := shoptest.New(t, "checkoutapi_mail")
	client := serve(t, s, &addresses{acme: s.Tenant}, token)
	ctx := t.Context()
	s.OpenShop("tee-shop")
	_, mugs := s.Product("mug", "mug", "3", "9", nil)
	begin := func(email string) string {
		t.Helper()
		asked := start(basket(&checkoutpb.Line{VariantId: mugs[0].String(), Quantity: 1}), "14.00")
		asked.Buyer.Email = email
		made, err := client.Start(ctx, asked)
		require.NoError(t, err)
		return made.GetKey()
	}
	pay := func(key string) {
		t.Helper()
		_, err := client.Paid(ctx, &checkoutpb.PaidRequest{
			Host: "acme.localhost", Key: key, Provider: "mock", Payment: "p-" + key[:8], Currency: "USD", Amount: "14.00",
		})
		require.NoError(t, err)
	}
	orderOf := func(key string) uuid.UUID {
		t.Helper()
		for _, one := range s.List(entities.Orders, entities.StoreField, s.Store) {
			if shoptest.Plain(t, one.Data)["shareKey"] == key {
				return one.ID
			}
		}
		require.Fail(t, "no order", key)
		return uuid.Nil
	}
	state := func(key string) any { return s.Get(entities.Orders, orderOf(key))["buyerMail"] }

	// It is off, and a checkout from before stays silent when it is turned on.
	before := begin("before@example.com")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"mailWhenOrdered": true, "name": "Áo <Đẹp>.com"}))
	pay(before)
	s.Work()
	require.Nil(t, state(before))
	require.Empty(t, s.Mails.Sent)

	// Two that are placed together get one each, also when the provider tells of a payment twice.
	first, second := begin("ann@example.com"), begin("bob@example.com")
	pay(first)
	pay(second)
	pay(first)
	s.Work()
	require.Equal(t, "sent", state(first))
	require.Equal(t, "sent", state(second))
	require.Len(t, s.Mails.Sent, 2)
	byKey := map[string]outmail.Message{}
	for _, mail := range s.Mails.Sent {
		byKey[mail.To] = mail
	}
	mail := byKey["ann@example.com"]
	require.Equal(t, s.Tenant, mail.Tenant)
	require.Equal(t, "ordered:"+orderOf(first).String(), mail.Key)
	require.Equal(t, "Your order from Áo Đẹp com", mail.Subject)
	require.Contains(t, mail.Text, "\nhttp://acme.localhost:5180/order/"+first+"\n")
	require.Contains(t, mail.Text, "14.00")
	require.Contains(t, byKey["bob@example.com"].Text, second)

	// A mail server that is away does not stop the order.
	s.Mails.Fails = errors.New("the mail server does not answer")
	away := begin("cat@example.com")
	pay(away)
	for range 6 {
		s.Later()
	}
	require.Equal(t, "failed", state(away))
	s.Mails.Fails = outmail.ErrBadRecipient
	bad := begin("dan@example.com")
	pay(bad)
	s.Work()
	require.Equal(t, "no_address", state(bad))
	s.Mails.Fails = nil

	// A person corrects the address and sends it again, as another mail than the first.
	again := func(role string, order uuid.UUID) error {
		at := tenantctx.WithOrigin(tenantctx.With(ctx, s.Tenant), s.Tenant, "https://acme.example.com")
		_, err := s.Actions.Invoke(at, action.Call{
			Entity: entities.Orders, Name: entities.ActionMailAgain, ID: order, RC: s.As(role),
		})
		return err
	}
	_, err := s.Run(s.As(roles.Operator), entities.Orders, entities.ActionChangeContact, orderOf(bad), object{
		"customerName": "Dan", "email": "dan@example.org", "addressLine1": "1 Main St", "city": "Austin",
	})
	require.NoError(t, err)
	shoptest.RequireError(t, again(roles.Viewer, orderOf(bad)), 403, "")
	require.NoError(t, again(roles.Operator, orderOf(bad)))
	require.Equal(t, "waiting", state(bad))
	shoptest.RequireError(t, again(roles.Operator, orderOf(bad)), 409, "", "one waits already")
	s.Work()
	require.Equal(t, "sent", state(bad))
	require.NoError(t, again(roles.Operator, orderOf(bad)))
	s.Work()
	require.Len(t, s.Mails.Sent, 4)
	sent, last := s.Mails.Sent[2], s.Mails.Sent[3]
	require.Equal(t, "dan@example.org", sent.To)
	require.Contains(t, sent.Text, "\nhttps://acme.example.com/order/"+bad+"\n")
	require.NotEqual(t, sent.Key, last.Key)

	shoptest.RequireError(t, again(roles.Operator, orderOf(before)), 409, "", "it never got one")
	_, err = s.Run(s.As(roles.Operator), entities.Orders, entities.ActionMailAgain, orderOf(first), nil)
	shoptest.RequireError(t, err, 409, "", "no address of the workspace")
	closed := orderOf(second)
	_, err = s.Run(s.As(roles.Operator), entities.Orders, entities.ActionShare, closed, object{"open": false})
	require.NoError(t, err)
	shoptest.RequireError(t, again(roles.Operator, closed), 409, "", "the page is closed")

	// Turned off while the buyer pays.
	late := begin("eve@example.com")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"mailWhenOrdered": false}))
	pay(late)
	s.Work()
	require.Nil(t, state(late))
	shoptest.RequireError(t, again(roles.Operator, orderOf(first)), 409, "", "the store turned it off")
	require.Len(t, s.Mails.Sent, 4)
}
