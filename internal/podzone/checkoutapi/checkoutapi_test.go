package checkoutapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/metap/pkg/web/middleware"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/tuannm99/podzone/internal/checkout"
	"github.com/tuannm99/podzone/internal/checkoutpb"
	"github.com/tuannm99/podzone/internal/podzone/checkoutapi"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

type object = shoptest.Object

// addresses knows one workspace, acme.localhost, and can be away.
type addresses struct {
	tenancy.NoLifecycle
	acme uuid.UUID
	away atomic.Bool
	// request is the id of the last request.
	request atomic.Value
}

func (a *addresses) TenantForHostname(ctx context.Context, host string) (uuid.UUID, bool, error) {
	ids, _ := httpx.CurrentRequestIDs(ctx)
	a.request.Store(ids.RequestID)
	if a.away.Load() {
		return uuid.Nil, false, errors.New("away")
	}
	if host == "acme.localhost" {
		return a.acme, true, nil
	}
	return uuid.Nil, false, nil
}

const token = "a-token-for-the-test"

func serve(t *testing.T, s *shoptest.Shop, known *addresses, sent string) checkoutpb.CheckoutsClient {
	t.Helper()
	server, err := checkoutapi.New(s.Checkouts, known, token, "http://localhost:5180", time.Minute)
	require.NoError(t, err)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- server.Serve(ctx, listener) }()
	conn, err := checkout.Dial(listener.Addr().String(), sent, middleware.NewMetricsRegistry())
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = conn.Close()
		stop()
		require.NoError(t, <-ended)
	})
	return checkoutpb.NewCheckoutsClient(conn)
}

func refused(t *testing.T, err error, code string) *checkoutpb.Problem {
	t.Helper()
	require.Error(t, err)
	for _, detail := range status.Convert(err).Details() {
		if problem, ok := detail.(*checkoutpb.Problem); ok {
			require.Equal(t, code, problem.GetCode(), "%v", problem)
			return problem
		}
	}
	require.Fail(t, "no problem in the answer", "%v", err)
	return nil
}

func basket(lines ...*checkoutpb.Line) *checkoutpb.QuoteRequest {
	return &checkoutpb.QuoteRequest{Host: "acme.localhost", Shop: "Tee-Shop", Country: "US", Lines: lines}
}

func start(basket *checkoutpb.QuoteRequest, total string) *checkoutpb.StartRequest {
	return &checkoutpb.StartRequest{
		Basket: basket, RequestId: uuid.NewString(), Total: total,
		Buyer: &checkoutpb.Buyer{
			Name: "Alex Doe", Email: "alex@example.com", AddressLine1: "1 Main St", City: "Austin", PostalCode: "78701",
		},
	}
}

func TestABuyerOrders(t *testing.T) {
	s := shoptest.New(t, "checkoutapi")
	client := serve(t, s, &addresses{acme: s.Tenant}, token)
	ctx := t.Context()
	s.Partner("Print Fast", "7", "2", "t-shirt")
	_, tees := s.Product("tee", "t-shirt", "8", "20", nil, "White", "Black")
	two := &checkoutpb.Line{VariantId: tees[0].String(), Quantity: 2}

	_, err := client.Quote(ctx, basket(two))
	require.EqualValues(t, 404, refused(t, err, "record_not_found").GetStatus(), "closed")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"shopAddress": "tee-shop"}))
	require.NoError(t, s.Move(entities.Stores, s.Store, "activate"))
	_, err = client.Quote(ctx, basket(two))
	refused(t, err, "not_selling")
	require.NoError(t, s.Set(entities.Stores, s.Store, object{"shippingPrices": []object{
		{"region": "US", "currency": "usd", "price": 5},
	}}))

	quote, err := client.Quote(ctx, basket(two))
	require.NoError(t, err)
	require.Equal(t, []string{"USD", "40.00", "5.00", "45.00"},
		[]string{quote.GetCurrency(), quote.GetSubtotal(), quote.GetShipping(), quote.GetTotal()})
	require.Equal(t, "20.00", quote.GetLines()[0].GetUnitPrice())
	require.NotContains(t, quote.String(), "8.00", "the cost is nothing for a buyer")
	nowhere := basket(two)
	nowhere.Country = ""
	quote, err = client.Quote(ctx, nowhere)
	require.NoError(t, err)
	require.Empty(t, quote.GetShipping())
	require.Equal(t, "40.00", quote.GetTotal())

	// Wrong questions.
	for name, one := range map[string]struct {
		change func(*checkoutpb.QuoteRequest)
		field  string
	}{
		"another country": {func(q *checkoutpb.QuoteRequest) { q.Country = "VN" }, "country"},
		"no lines":        {func(q *checkoutpb.QuoteRequest) { q.Lines = nil }, "lines"},
		"too many":        {func(q *checkoutpb.QuoteRequest) { q.Lines[0].Quantity = 101 }, "lines.0.quantity"},
		"unknown variant": {
			func(q *checkoutpb.QuoteRequest) { q.Lines[0].VariantId = uuid.NewString() }, "lines.0.variantId",
		},
	} {
		asked := basket(&checkoutpb.Line{VariantId: two.GetVariantId(), Quantity: 2})
		one.change(asked)
		_, err := client.Quote(ctx, asked)
		require.Contains(t, refused(t, err, "validation_failed").GetFields(), one.field, name)
	}
	elsewhere := basket(two)
	elsewhere.Host = "other.localhost"
	_, err = client.Quote(ctx, elsewhere)
	refused(t, err, "record_not_found")

	_, err = client.Start(ctx, start(basket(two), "44.00"))
	refused(t, err, "price_changed")
	nameless := start(basket(two), "45.00")
	nameless.Buyer.Email = ""
	_, err = client.Start(ctx, nameless)
	require.Contains(t, refused(t, err, "validation_failed").GetFields(), "email")

	asked := start(basket(two), "45.00")
	made, err := client.Start(ctx, asked)
	require.NoError(t, err)
	require.Len(t, made.GetKey(), 40)
	require.Equal(t, "open", made.GetStatus())
	again, err := client.Start(ctx, asked)
	require.NoError(t, err)
	require.Equal(t, made.GetKey(), again.GetKey(), "the answer got lost")

	// The team changes the price while the buyer pays.
	require.NoError(t, s.Set(entities.Variants, tees[0], object{"retailPrice": 30}))
	again, err = client.Start(ctx, asked)
	require.NoError(t, err)
	require.Equal(t, made.GetKey(), again.GetKey())
	asked.Buyer.City = "Dallas"
	_, err = client.Start(ctx, asked)
	refused(t, err, "request_id_reused")

	payment := &checkoutpb.PaidRequest{
		Host: "acme.localhost", Key: made.GetKey(), Provider: "mock", Payment: "p1", Currency: "USD", Amount: "44.00",
	}
	_, err = client.Paid(ctx, payment)
	refused(t, err, "wrong_amount")
	payment.Amount = "45.00"
	both := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := client.Paid(ctx, payment)
			both <- err
		}()
	}
	require.NoError(t, <-both)
	require.NoError(t, <-both, "the provider told us twice")
	second := &checkoutpb.PaidRequest{
		Host: "acme.localhost", Key: made.GetKey(), Provider: "mock", Payment: "p2", Currency: "USD", Amount: "45.00",
	}
	_, err = client.Paid(ctx, second)
	refused(t, err, "paid_twice")

	get := func() *checkoutpb.Checkout {
		found, err := client.Get(ctx, &checkoutpb.GetRequest{Host: "acme.localhost", Key: made.GetKey()})
		require.NoError(t, err)
		return found
	}
	require.Equal(t, "paid", get().GetStatus())
	s.Work()
	require.Equal(t, "placed", get().GetStatus())
	require.Equal(t, "tee-shop", get().GetShop())

	orders := s.List(entities.Orders, entities.StoreField, s.Store)
	require.Len(t, orders, 1)
	order := s.Get(entities.Orders, orders[0].ID)
	require.EqualValues(t, 45, order["total"], "the price of the start")
	require.EqualValues(t, 5, order["shippingCharged"])
	require.Equal(t, "mock", order["paidWith"])
	require.Equal(t, made.GetKey(), order["shareKey"])
	require.Equal(t, "queued", order["status"])
	contact := s.List(entities.OrderContacts, entities.OrderField, orders[0].ID)
	require.Equal(t, "Austin", shoptest.Plain(t, contact[0].Data)["city"])

	kept := s.List(entities.Checkouts, entities.StoreField, s.Store)
	require.Len(t, kept, 1)
	checkout := s.Get(entities.Checkouts, kept[0].ID)
	require.Nil(t, checkout["buyer"], "the address is with the order now")
	require.Equal(t, orders[0].ID.String(), checkout["orderId"])
	require.Equal(t, orders[0].ID.String(), made.GetId(), "one id for the logs, from the start to the order")
	require.Equal(t, orders[0].ID, kept[0].ID)
	again, err = client.Start(ctx, start2(asked, "Austin"))
	require.NoError(t, err)
	require.Equal(t, "placed", again.GetStatus())

	_, err = client.Get(ctx, &checkoutpb.GetRequest{Host: "acme.localhost", Key: "x"})
	refused(t, err, "record_not_found")
	_, err = client.Paid(ctx, &checkoutpb.PaidRequest{Host: "acme.localhost", Key: made.GetKey(), Currency: "XXX"})
	require.Contains(t, refused(t, err, "validation_failed").GetFields(), "amount")
	_, err = client.Paid(ctx, &checkoutpb.PaidRequest{
		Host: "acme.localhost", Key: made.GetKey(), Currency: "USD", Amount: "1",
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

func start2(asked *checkoutpb.StartRequest, city string) *checkoutpb.StartRequest {
	asked.Buyer.City = city
	return asked
}

func TestAnOrderThatCannotBePlacedIsVisible(t *testing.T) {
	s := shoptest.New(t, "checkoutapi_stuck")
	client := serve(t, s, &addresses{acme: s.Tenant}, token)
	ctx := t.Context()
	s.OpenShop("tee-shop")
	_, mugs := s.Product("mug", "mug", "3", "9", nil)
	buy := func() string {
		made, err := client.Start(
			ctx,
			start(basket(&checkoutpb.Line{VariantId: mugs[0].String(), Quantity: 1}), "14.00"),
		)
		require.NoError(t, err)
		return made.GetKey()
	}
	pay := func(key string) {
		_, err := client.Paid(ctx, &checkoutpb.PaidRequest{
			Host: "acme.localhost", Key: key, Provider: "mock", Payment: "p-" + key[:8], Currency: "USD", Amount: "14.00",
		})
		require.NoError(t, err)
	}
	stateOf := func(key string) (uuid.UUID, object) {
		for _, one := range s.List(entities.Checkouts, entities.StoreField, s.Store) {
			if data := shoptest.Plain(t, one.Data); data["key"] == key {
				return one.ID, data
			}
		}
		require.Fail(t, "no checkout", key)
		return uuid.Nil, nil
	}

	key := buy()
	pay(key)
	_, err := s.Pool.Exec(ctx, `ALTER TABLE pod.pod_order_contacts RENAME TO away`)
	require.NoError(t, err)
	var (
		id    uuid.UUID
		stuck object
	)
	// The worker tries some times, with a pause.
	require.Eventually(t, func() bool {
		s.Work()
		id, stuck = stateOf(key)
		return stuck["status"] == "stuck"
	}, 10*time.Second, 10*time.Millisecond)
	require.Equal(t, "an internal error occurred", stuck["problem"])
	require.Empty(t, s.List(entities.Orders, entities.StoreField, s.Store), "half an order")
	found, err := client.Get(ctx, &checkoutpb.GetRequest{Host: "acme.localhost", Key: key})
	require.NoError(t, err)
	require.Equal(t, "paid", found.GetStatus(), "the buyer has paid")

	_, err = s.Pool.Exec(ctx, `ALTER TABLE pod.away RENAME TO pod_order_contacts`)
	require.NoError(t, err)
	_, err = s.Run(s.As(roles.Viewer), entities.Checkouts, entities.ActionPlace, id, nil)
	shoptest.RequireError(t, err, 403, "")
	_, err = s.Run(s.As(roles.Operator), entities.Checkouts, entities.ActionPlace, id, nil)
	require.NoError(t, err)
	_, err = s.Run(s.As(roles.Operator), entities.Checkouts, entities.ActionPlace, id, nil)
	shoptest.RequireError(t, err, 409, "")
	s.Work()
	_, placed := stateOf(key)
	require.Equal(t, "placed", placed["status"])
	require.Nil(t, placed["problem"])
	require.Len(t, s.List(entities.Orders, entities.StoreField, s.Store), 1)

	// Nobody paid for a week.
	unpaid, late := buy(), buy()
	_, err = s.Pool.Exec(
		ctx,
		`UPDATE pod.pod_checkouts SET created_at = now() - interval '8 days' WHERE key = $1`,
		late,
	)
	require.NoError(t, err)
	s.Night()
	lateID, ended := stateOf(late)
	require.Equal(t, "ended", ended["status"])
	require.Nil(t, ended["buyer"])
	_, open := stateOf(unpaid)
	require.Equal(t, "open", open["status"])
	pay(late)
	_, ended = stateOf(late)
	require.Equal(t, "stuck", ended["status"], "somebody has to pay it back")
	_, err = s.Run(s.As(roles.Operator), entities.Checkouts, entities.ActionPlace, lateID, nil)
	shoptest.RequireError(t, err, 409, "")

	// Nobody writes a checkout by hand.
	shoptest.RequireError(t, s.Set(entities.Checkouts, lateID, object{"status": "placed"}), 403, "")
	// A closed shop has no address for the buyer.
	require.NoError(t, s.Move(entities.Stores, s.Store, "deactivate"))
	found, err = client.Get(ctx, &checkoutpb.GetRequest{Host: "acme.localhost", Key: key})
	require.NoError(t, err)
	require.Empty(t, found.GetShop())
}

func TestOnlyCheckoutMayAsk(t *testing.T) {
	_, err := checkoutapi.New(nil, nil, "", "", 0)
	require.Error(t, err, "a port that is open for all")

	s := shoptest.New(t, "checkoutapi_token")
	known := &addresses{acme: s.Tenant}
	stranger := serve(t, s, known, "wrong")
	_, err = stranger.Get(t.Context(), &checkoutpb.GetRequest{Host: "acme.localhost", Key: "x"})
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	client := serve(t, s, known, token)
	known.away.Store(true)
	_, err = client.Get(t.Context(), &checkoutpb.GetRequest{Host: "acme.localhost", Key: "x"})
	require.Equal(t, codes.Unavailable, status.Code(err))
	known.away.Store(false)
	ids := httpx.WithRequestIDs(t.Context(), httpx.RequestIDs{RequestID: "the-request"})
	_, err = client.Get(ids, &checkoutpb.GetRequest{Host: "acme.localhost", Key: "x"})
	refused(t, err, "record_not_found")
	require.Equal(t, "the-request", known.request.Load(), "the logs of both programs have it")

	// Without its database it says nothing about the reason.
	s.Pool.Close()
	_, err = client.Quote(t.Context(), basket(&checkoutpb.Line{VariantId: uuid.NewString(), Quantity: 1}))
	require.Equal(t, codes.Internal, status.Code(err))
	require.NotContains(t, err.Error(), "pool")
}

func TestManyOrdersAreMadeTogether(t *testing.T) {
	s := shoptest.New(t, "checkoutapi_many")
	client := serve(t, s, &addresses{acme: s.Tenant}, token)
	ctx := t.Context()
	s.OpenShop("tee-shop")
	_, mugs := s.Product("mug", "mug", "3", "9", nil)
	for quantity, total := range map[int32]string{1: "14.00", 2: "23.00", 3: "32.00", 4: "41.00"} {
		line := &checkoutpb.Line{VariantId: mugs[0].String(), Quantity: quantity}
		made, err := client.Start(ctx, start(basket(line), total))
		require.NoError(t, err)
		_, err = client.Paid(ctx, &checkoutpb.PaidRequest{
			Host: "acme.localhost", Key: made.GetKey(), Provider: "mock", Payment: made.GetKey(), Currency: "USD", Amount: total,
		})
		require.NoError(t, err)
	}
	var jobs []queue.Job
	for _, one := range s.List(entities.Checkouts, entities.StoreField, s.Store) {
		payload, err := json.Marshal(object{"id": one.ID})
		require.NoError(t, err)
		jobs = append(jobs, queue.Job{Tenant: s.Tenant, Payload: payload})
	}
	place := s.Checkouts.Jobs()["checkout.place"]

	// The first one is placed already, and somebody asked for the last one twice. One that is gone keeps all back.
	require.NoError(t, place.Run(ctx, jobs[0]))
	gone := queue.Job{Tenant: s.Tenant, Payload: json.RawMessage(`{"id":"` + uuid.NewString() + `"}`)}
	require.Error(t, place.RunMany(ctx, append([]queue.Job{gone}, jobs...)))
	require.Len(t, s.List(entities.Orders, entities.StoreField, s.Store), 1)
	require.NoError(t, place.RunMany(ctx, append(jobs, jobs[3])))
	require.NoError(t, place.RunMany(ctx, jobs))

	// Each has its own lines, and its checkout knows it.
	found := s.List(entities.Orders, entities.StoreField, s.Store)
	require.Len(t, found, 4)
	orderOf := map[any]any{}
	for _, one := range s.List(entities.Checkouts, entities.StoreField, s.Store) {
		data := shoptest.Plain(t, one.Data)
		require.Equal(t, "placed", data["status"])
		require.Nil(t, data["buyer"])
		orderOf[data["key"]] = data["orderId"]
	}
	for _, order := range found {
		data := shoptest.Plain(t, order.Data)
		require.Equal(t, order.ID.String(), orderOf[data["shareKey"]])
		lines := s.List(entities.OrderLines, entities.OrderField, order.ID)
		require.Len(t, lines, 1)
		require.Equal(t, data["pieces"], shoptest.Plain(t, lines[0].Data)["quantity"])
		require.Len(t, s.List(entities.Fulfillments, entities.OrderField, order.ID), 1)
		require.Len(t, s.List(entities.OrderContacts, entities.OrderField, order.ID), 1)
	}
}

func TestAJobCanRunTwice(t *testing.T) {
	s := shoptest.New(t, "checkoutapi_twice")
	client := serve(t, s, &addresses{acme: s.Tenant}, token)
	ctx := t.Context()
	s.OpenShop("tee-shop")
	_, mugs := s.Product("mug", "mug", "3", "9", nil)
	buy := func() (string, queue.Job) {
		made, err := client.Start(ctx, start(basket(&checkoutpb.Line{VariantId: mugs[0].String(), Quantity: 1}), "14.00"))
		require.NoError(t, err)
		_, err = client.Paid(ctx, &checkoutpb.PaidRequest{
			Host: "acme.localhost", Key: made.GetKey(), Provider: "mock", Payment: made.GetKey(), Currency: "USD", Amount: "14",
		})
		require.NoError(t, err)
		for _, one := range s.List(entities.Checkouts, entities.StoreField, s.Store) {
			if shoptest.Plain(t, one.Data)["key"] == made.GetKey() {
				payload, err := json.Marshal(object{"id": one.ID})
				require.NoError(t, err)
				return one.ID.String(), queue.Job{Tenant: s.Tenant, Payload: payload}
			}
		}
		require.Fail(t, "no checkout")
		return "", queue.Job{}
	}
	place := s.Checkouts.Jobs()["checkout.place"]

	// Two workers have the same job, and the queue has it as well.
	id, job := buy()
	both := make(chan error, 2)
	for range 2 {
		go func() { both <- place.Run(ctx, job) }()
	}
	first, second := <-both, <-both
	require.False(t, first != nil && second != nil, "%v, %v", first, second)
	s.Work()
	require.NoError(t, place.Run(ctx, job))
	require.NoError(t, place.Failed(ctx, job, errors.New("late")), "it is placed already")
	require.Len(t, s.List(entities.Orders, entities.StoreField, s.Store), 1)
	require.Equal(t, "placed", s.Get(entities.Checkouts, uuid.MustParse(id))["status"])

	// The team reads why.
	for want, cause := range map[string]error{
		"The variant is gone.":  action.Conflict("rule_refused", "The variant is gone."),
		"country: is not there": action.InvalidFields(map[string][]string{"country": {"is not there"}}),
	} {
		id, job := buy()
		require.NoError(t, place.Failed(ctx, job, cause))
		found := s.Get(entities.Checkouts, uuid.MustParse(id))
		require.Equal(t, "stuck", found["status"])
		require.Contains(t, found["problem"], want)
	}
}
