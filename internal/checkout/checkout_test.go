package checkout

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/metap-org/metap/pkg/kit/logs"
	"github.com/metap-org/metap/pkg/web/middleware"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/tuannm99/podzone/internal/checkoutpb"
)

const key = "00112233445566778899aabbccddeeff00112233"

// podzone answers what the test says, over a real connection.
type podzone struct {
	checkoutpb.UnimplementedCheckoutsServer
	status  string
	err     error
	token   string
	request string
	started *checkoutpb.StartRequest
	paid    []*checkoutpb.PaidRequest
	calls   int
}

func (p *podzone) reply() (*checkoutpb.Checkout, error) {
	return &checkoutpb.Checkout{
		Id: "the-order", Key: key, Status: p.status, Shop: "tee", Currency: "USD", Total: "45.00",
	}, p.err
}

func (p *podzone) Quote(ctx context.Context, in *checkoutpb.QuoteRequest) (*checkoutpb.QuoteReply, error) {
	sent, _ := metadata.FromIncomingContext(ctx)
	p.token = strings.Join(sent.Get("authorization"), "|")
	p.request = strings.Join(sent.Get("x-request-id"), "|")
	if p.calls++; p.err != nil {
		return nil, p.err
	}
	return &checkoutpb.QuoteReply{
		Currency: "USD", Subtotal: "40.00", Shipping: "5.00", Total: "45.00",
		Lines: []*checkoutpb.QuotedLine{{VariantId: in.GetLines()[0].GetVariantId(), Title: in.GetHost(), Quantity: 2}},
	}, nil
}

func (p *podzone) Start(_ context.Context, in *checkoutpb.StartRequest) (*checkoutpb.Checkout, error) {
	p.started = in
	return p.reply()
}

func (p *podzone) Get(context.Context, *checkoutpb.GetRequest) (*checkoutpb.Checkout, error) {
	return p.reply()
}

func (p *podzone) Paid(_ context.Context, in *checkoutpb.PaidRequest) (*checkoutpb.Checkout, error) {
	if p.err == nil {
		p.paid = append(p.paid, in)
	}
	return p.reply()
}

func serve(t *testing.T) (*podzone, *Service, func(method, path, body string) *httptest.ResponseRecorder) {
	t.Helper()
	there := &podzone{status: "open"}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer()
	checkoutpb.RegisterCheckoutsServer(server, there)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	metrics := middleware.NewMetricsRegistry()
	conn, err := Dial(listener.Addr().String(), "secret", metrics)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	limit, err := NewLimit("")
	require.NoError(t, err)
	service := &Service{
		Podzone: checkoutpb.NewCheckoutsClient(conn), Provider: NewMock("secret"), Limit: limit,
		Metrics: metrics,
		Trusted: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")},
	}
	handler := service.Handler()
	return there, service, func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(
			t.Context(),
			method,
			"http://Acme.localhost:8090"+path,
			strings.NewReader(body),
		)
		if strings.HasPrefix(body, "decision=") {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
}

func data(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	var out struct{ Data map[string]any }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	return out.Data
}

func TestABuyerPaysWithTheMock(t *testing.T) {
	var lines bytes.Buffer
	before := slog.Default()
	slog.SetDefault(logs.New(&lines))
	t.Cleanup(func() { slog.SetDefault(before) })
	there, _, do := serve(t)
	quote := data(
		t,
		do("POST", "/public/checkouts/quote", `{"shop":"tee","country":"US","lines":[{"variantId":"v","quantity":2}]}`),
	)
	require.Equal(t, "45.00", quote["total"])
	require.Equal(t, "acme.localhost", quote["lines"].([]any)[0].(map[string]any)["title"], "the address of the buyer")
	require.Equal(t, "Bearer secret", there.token)
	require.NotEmpty(t, there.request, "to find the request in both logs")

	const order = `{"shop":"tee","country":"US","lines":[{"variantId":"v","quantity":2}],"requestId":"r","total":"45.00",
		"customerName":"Alex","email":"a@example.com","addressLine1":"1 Main St","city":"Austin"}`
	made := data(t, do("POST", "/public/checkouts", order))
	require.Equal(t, key, made["key"])
	require.Equal(t, "Austin", there.started.GetBuyer().GetCity())
	require.Equal(t, "45.00", there.started.GetTotal())
	page := made["paymentUrl"].(string)

	shown := do("GET", page, "")
	require.Equal(t, http.StatusOK, shown.Code)
	require.Contains(t, shown.Body.String(), "45.00 USD")
	require.Contains(t, shown.Body.String(), "No money moves")
	require.Contains(t, shown.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")

	left := do("POST", page, "decision=decline")
	require.Equal(t, http.StatusSeeOther, left.Code)
	require.Equal(t, "/checkout/"+key, left.Header().Get("Location"))
	require.Empty(t, there.paid)
	require.Equal(t, "open", data(t, do("GET", "/public/checkouts/"+key, ""))["status"])
	page = data(t, do("POST", "/public/checkouts/"+key+"/payment", ""))["paymentUrl"].(string)

	there.err = status.Error(codes.Internal, "away")
	require.Equal(t, http.StatusServiceUnavailable, do("POST", page, "decision=pay").Code)
	there.err = nil
	for range 2 {
		require.Equal(t, http.StatusSeeOther, do("POST", page, "decision=pay").Code)
	}
	require.Equal(t, "acme.localhost", there.paid[0].GetHost())
	require.Equal(t, "mock", there.paid[0].GetProvider())
	require.Equal(t, "45.00", there.paid[0].GetAmount())
	require.Equal(t, there.paid[0].GetPayment(), there.paid[1].GetPayment(), "one payment, and not two")
	require.NotContains(t, there.paid[0].GetPayment(), key[:8], "the key is a secret of the buyer")

	there.status = "paid"
	require.Equal(t, "/checkout/"+key, data(t, do("POST", "/public/checkouts", order))["paymentUrl"],
		"nobody pays twice")

	count := do("GET", "/metrics", "").Body.String()
	require.Contains(t, count, `checkout_requests_total{outcome="paid"} 2`)
	require.Contains(t, count, `checkout_requests_total{outcome="payment_refused"} 1`)
	require.Contains(t, count, `metap_call_duration_seconds_count{service="podzone",status="Internal"}`)
	require.Contains(t, lines.String(), `path="POST /public/payments/mock/{token}" order=the-order`)
	require.NotContains(t, lines.String(), key, "whoever has the key sees the order")
	require.NotContains(t, lines.String(), page, "whoever has the page can pay")
}

func TestNobodyChangesAPaymentPage(t *testing.T) {
	there, service, do := serve(t)
	mock := service.Provider.(*Mock)
	page, err := mock.Start(t.Context(), Payment{Host: "acme.localhost", Key: key, Currency: "USD", Amount: "45.00"})
	require.NoError(t, err)
	foreign, err := NewMock("other").Start(t.Context(), Payment{Key: key, Currency: "USD", Amount: "0.01"})
	require.NoError(t, err)
	mock.now = func() time.Time { return time.Now().Add(-2 * mockPageEnds) }
	old, err := mock.Start(t.Context(), Payment{Key: key})
	require.NoError(t, err)
	mock.now = time.Now
	for name, path := range map[string]string{
		"another secret": foreign,
		"old":            old,
		"no signature":   strings.Split(page, ".")[0],
		"no text":        "/public/payments/mock/%21.x",
	} {
		require.Equal(t, http.StatusNotFound, do("GET", path, "").Code, name)
		require.Equal(t, http.StatusNotFound, do("POST", path, "decision=pay").Code, name)
	}
	require.Empty(t, there.paid)
}

func TestWhatPodzoneRefuses(t *testing.T) {
	there, service, do := serve(t)
	const quote = `{"shop":"tee","lines":[{"variantId":"v","quantity":1}]}`
	refused, err := status.New(codes.InvalidArgument, "no").WithDetails(&checkoutpb.Problem{
		Status: 422, Code: "validation_failed",
		Fields: map[string]*checkoutpb.Problem_Messages{
			"country": {Messages: []string{"the shop does not ship there"}},
		},
	})
	require.NoError(t, err)
	there.err = refused.Err()
	answer := do("POST", "/public/checkouts/quote", quote)
	require.Equal(t, 422, answer.Code)
	require.Contains(t, answer.Body.String(), "does not ship there")

	there.err = status.Error(codes.Internal, "a secret")
	for method, path := range map[string]string{
		"POST": "/public/checkouts/quote", "GET": "/public/checkouts/" + key,
	} {
		answer = do(method, path, quote)
		require.Equal(t, 503, answer.Code)
		require.NotContains(t, answer.Body.String(), "secret")
	}
	require.Equal(t, 503, do("POST", "/public/checkouts", quote).Code)
	require.Equal(t, 503, do("POST", "/public/checkouts/"+key+"/payment", "").Code)

	// Another copy can answer.
	there.calls, there.err = 0, status.Error(codes.Unavailable, "stopping")
	require.Equal(t, 503, do("POST", "/public/checkouts/quote", quote).Code)
	require.Equal(t, 4, there.calls)

	require.Equal(t, 400, do("POST", "/public/checkouts/quote", "{").Code)
	require.Equal(t, 400, do("POST", "/public/checkouts", "{").Code)

	there.err, there.status = nil, "open"
	service.Provider = broken{}
	require.Equal(t, 503, do("POST", "/public/checkouts", quote).Code)

	require.Equal(t, 200, do("GET", "/health", "").Code)
	require.Equal(t, 200, do("GET", "/ready", "").Code)
	service.Stopping.Store(true)
	require.Equal(t, 503, do("GET", "/ready", "").Code)
}

type broken struct{ *Mock }

func (broken) Start(context.Context, Payment) (string, error) { return "", errors.New("away") }

func TestTooManyRequests(t *testing.T) {
	_, _, do := serve(t)
	for range startsPerMinute {
		require.Equal(t, 200, do("POST", "/public/checkouts/"+key+"/payment", "").Code)
	}
	refused := do("POST", "/public/checkouts/"+key+"/payment", "")
	require.Equal(t, http.StatusTooManyRequests, refused.Code)
	require.Equal(t, "60", refused.Header().Get("Retry-After"))
	require.Equal(t, 200, do("GET", "/public/checkouts/"+key, "").Code, "another limit")
}

func TestCopiesCountTogether(t *testing.T) {
	testcontainers.SkipIfProviderIsNotHealthy(t)
	container, err := testcontainers.Run(t.Context(), "valkey/valkey:8.1-alpine",
		testcontainers.WithExposedPorts("6379/tcp"), testcontainers.WithWaitStrategy(wait.ForListeningPort("6379/tcp")))
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	address, err := container.Endpoint(t.Context(), "redis")
	require.NoError(t, err)
	clock := time.Now()
	open := func() *Limit {
		limit, err := NewLimit(address)
		require.NoError(t, err)
		limit.now = func() time.Time { return clock }
		t.Cleanup(func() { _ = limit.Close() })
		return limit
	}
	one, other := open(), open()
	require.True(t, one.allow(t.Context(), "start", "2001:db8::1", 2))
	require.True(t, other.allow(t.Context(), "start", "2001:db8::2", 2))
	require.False(t, one.allow(t.Context(), "start", "2001:db8::3", 2), "one customer has many addresses")
	require.True(t, one.allow(t.Context(), "start", "2001:db8:1::1", 2))
	require.True(t, one.allow(t.Context(), "quote", "2001:db8::1", 2))

	clock = clock.Add(time.Minute)
	require.True(t, one.allow(t.Context(), "start", "2001:db8::1", 2), "the next minute")

	require.NoError(t, container.Stop(t.Context(), nil))
	require.True(t, one.allow(t.Context(), "start", "192.0.2.1", 2))
	require.True(t, one.allow(t.Context(), "start", "192.0.2.1", 2))
	require.False(t, one.allow(t.Context(), "start", "192.0.2.1", 2), "it counts alone")
	require.True(t, other.allow(t.Context(), "start", "192.0.2.1", 2))
}

func TestTheMemoryOfALimitEnds(t *testing.T) {
	limit, err := NewLimit("")
	require.NoError(t, err)
	for i := range maxCallers {
		limit.counts[url.QueryEscape(string(rune(i)))+"x"+time.Duration(i).String()] = 1
	}
	limit.minute = limit.now().Unix() / 60
	limit.allow(t.Context(), "start", "192.0.2.1", 9)
	limit.allow(t.Context(), "start", "192.0.2.2", 9)
	require.LessOrEqual(t, len(limit.counts), maxCallers+1)
	require.NoError(t, limit.Close())

	_, err = NewLimit("http://no")
	require.Error(t, err)
}
