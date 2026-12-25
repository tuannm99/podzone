// Package checkout takes the orders of buyers. It knows no database: podzone keeps the checkouts and places the
// orders, and a provider takes the money. PZEP-0053 has the reasons.
package checkout

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"

	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/kit/logs"
	"github.com/metap-org/metap/pkg/observe"
	"github.com/metap-org/metap/pkg/web/middleware"
	"google.golang.org/grpc/status"

	"github.com/tuannm99/podzone/internal/checkoutpb"
)

const (
	quotesPerMinute = 300
	startsPerMinute = 30
	// looksPerMinute is for a page that waits for its order.
	looksPerMinute = 600
)

// atOnce is how many requests it works on. While podzone or Valkey hangs they wait here, each with about 60 KB, so
// without a limit they would take all of its memory.
const atOnce = 500

// Service is the program.
type Service struct {
	Podzone  checkoutpb.CheckoutsClient
	Provider Provider
	Limit    *Limit
	// Trusted proxies say who asks.
	Trusted []netip.Prefix
	Metrics *middleware.MetricsRegistry
	// Stopping makes /ready say no.
	Stopping atomic.Bool

	started, paid, unpaid, limited, failed atomic.Int64
}

// Handler has the routes. Call it once.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /public/checkouts/quote", s.limit("quote", quotesPerMinute, s.quote))
	mux.HandleFunc("POST /public/checkouts", s.limit("start", startsPerMinute, s.start))
	mux.HandleFunc("GET /public/checkouts/{key}", s.limit("look", looksPerMinute, s.get))
	mux.HandleFunc("POST /public/checkouts/{key}/payment", s.limit("start", startsPerMinute, s.payAgain))
	s.Provider.Mount(mux, s.settle)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) {
		if s.Stopping.Load() {
			http.Error(w, "stopping", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	observe.Counts(s.Metrics, "checkout_requests_total", "What buyers and the provider asked, by what became of it.",
		"outcome", map[string]*atomic.Int64{
			"started": &s.started, "paid": &s.paid, "payment_refused": &s.unpaid, "limited": &s.limited, "failed": &s.failed,
		})
	return observe.Around(mux, s.Metrics, atOnce)
}

func (s *Service) limit(what string, most int64, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// What is here belongs to one buyer.
		w.Header().Set("Cache-Control", "no-store")
		if !s.Limit.allow(r.Context(), what, httpx.ClientIP(r, s.Trusted), most) {
			s.limited.Add(1)
			w.Header().Set("Retry-After", "60")
			httpx.ServiceErrorResponse(w, http.StatusTooManyRequests, "too_many_requests",
				"Too many requests. Try again in a minute.", nil)
			return
		}
		next(w, r)
	}
}

type line struct {
	VariantID string `json:"variantId"`
	Quantity  int32  `json:"quantity"`
}

type basket struct {
	Shop    string `json:"shop"`
	Country string `json:"country"`
	Lines   []line `json:"lines"`
}

func (b basket) request(r *http.Request) *checkoutpb.QuoteRequest {
	out := &checkoutpb.QuoteRequest{Host: hostOf(r), Shop: b.Shop, Country: b.Country}
	for _, one := range b.Lines {
		out.Lines = append(out.Lines, &checkoutpb.Line{VariantId: one.VariantID, Quantity: one.Quantity})
	}
	return out
}

type quotedLine struct {
	VariantID string `json:"variantId"`
	ProductID string `json:"productId"`
	Title     string `json:"title"`
	Color     string `json:"color"`
	Size      string `json:"size"`
	Quantity  int32  `json:"quantity"`
	UnitPrice string `json:"unitPrice"`
	Total     string `json:"total"`
}

type quoteOutput struct {
	Lines    []quotedLine `json:"lines"`
	Currency string       `json:"currency"`
	Subtotal string       `json:"subtotal"`
	// Shipping is empty without a country.
	Shipping string `json:"shipping"`
	Total    string `json:"total"`
}

func (s *Service) quote(w http.ResponseWriter, r *http.Request) {
	var in basket
	if !httpx.DecodeJSONOrFail(w, r, &in) {
		return
	}
	quote, err := s.Podzone.Quote(r.Context(), in.request(r))
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	out := quoteOutput{
		Lines: []quotedLine{}, Currency: quote.GetCurrency(), Subtotal: quote.GetSubtotal(),
		Shipping: quote.GetShipping(), Total: quote.GetTotal(),
	}
	for _, one := range quote.GetLines() {
		out.Lines = append(out.Lines, quotedLine{
			VariantID: one.GetVariantId(), ProductID: one.GetProductId(), Title: one.GetTitle(), Color: one.GetColor(),
			Size: one.GetSize(), Quantity: one.GetQuantity(), UnitPrice: one.GetUnitPrice(), Total: one.GetTotal(),
		})
	}
	answer(w, http.StatusOK, out)
}

type startInput struct {
	basket
	RequestID    string `json:"requestId"`
	Total        string `json:"total"`
	CustomerName string `json:"customerName"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	AddressLine1 string `json:"addressLine1"`
	AddressLine2 string `json:"addressLine2"`
	City         string `json:"city"`
	Region       string `json:"region"`
	PostalCode   string `json:"postalCode"`
}

type startOutput struct {
	Key        string `json:"key"`
	PaymentURL string `json:"paymentUrl"`
}

func (s *Service) start(w http.ResponseWriter, r *http.Request) {
	var in startInput
	if !httpx.DecodeJSONOrFail(w, r, &in) {
		return
	}
	made, err := s.Podzone.Start(r.Context(), &checkoutpb.StartRequest{
		Basket: in.request(r), RequestId: in.RequestID, Total: in.Total,
		Buyer: &checkoutpb.Buyer{
			Name: in.CustomerName, Email: in.Email, Phone: in.Phone, AddressLine1: in.AddressLine1,
			AddressLine2: in.AddressLine2, City: in.City, Region: in.Region, PostalCode: in.PostalCode,
		},
	})
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	s.started.Add(1)
	noted(r.Context(), made)
	s.sendToPay(w, r, made)
}

// payAgain is for a buyer who left the payment page.
func (s *Service) payAgain(w http.ResponseWriter, r *http.Request) {
	found, err := s.Podzone.Get(r.Context(), &checkoutpb.GetRequest{Host: hostOf(r), Key: r.PathValue("key")})
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	noted(r.Context(), found)
	s.sendToPay(w, r, found)
}

func (s *Service) sendToPay(w http.ResponseWriter, r *http.Request, checkout *checkoutpb.Checkout) {
	out := startOutput{Key: checkout.GetKey(), PaymentURL: pageOf(checkout.GetKey())}
	// A repeated request may find it paid already, and then nobody may ask for money again.
	if checkout.GetStatus() == "open" {
		var err error
		if out.PaymentURL, err = s.Provider.Start(r.Context(), Payment{
			Host: hostOf(r), Key: checkout.GetKey(), Currency: checkout.GetCurrency(), Amount: checkout.GetTotal(),
		}); err != nil {
			s.refuse(w, r, err)
			return
		}
	}
	answer(w, http.StatusOK, out)
}

type checkoutOutput struct {
	Status   string `json:"status"`
	Shop     string `json:"shop"`
	Currency string `json:"currency"`
	Total    string `json:"total"`
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) {
	found, err := s.Podzone.Get(r.Context(), &checkoutpb.GetRequest{Host: hostOf(r), Key: r.PathValue("key")})
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	noted(r.Context(), found)
	answer(w, http.StatusOK, checkoutOutput{
		Status: found.GetStatus(), Shop: found.GetShop(), Currency: found.GetCurrency(), Total: found.GetTotal(),
	})
}

func (s *Service) settle(ctx context.Context, notice Notice) error {
	paid, err := s.Podzone.Paid(ctx, &checkoutpb.PaidRequest{
		Host: notice.Host, Key: notice.Key, Provider: s.Provider.Name(), Payment: notice.ID,
		Currency: notice.Currency, Amount: notice.Amount,
	})
	if err != nil {
		s.unpaid.Add(1)
		return err
	}
	s.paid.Add(1)
	noted(ctx, paid)
	return nil
}

// noted puts the id of the order into the line of the request. The key is not for the log: with it anybody can see the
// order.
func noted(ctx context.Context, checkout *checkoutpb.Checkout) {
	logs.With(ctx, slog.String("order", checkout.GetId()))
}

// refuse gives the answer of podzone to the buyer.
func (s *Service) refuse(w http.ResponseWriter, r *http.Request, err error) {
	for _, detail := range status.Convert(err).Details() {
		problem, ok := detail.(*checkoutpb.Problem)
		if !ok {
			continue
		}
		fields := map[string][]string{}
		for name, one := range problem.GetFields() {
			fields[name] = one.GetMessages()
		}
		httpx.ServiceErrorResponse(w, int(problem.GetStatus()), problem.GetCode(), problem.GetMessage(), fields)
		return
	}
	s.failed.Add(1)
	slog.ErrorContext(r.Context(), "checkout: podzone or the provider failed", "error", err)
	httpx.ServiceErrorResponse(w, http.StatusServiceUnavailable, "unavailable",
		"Nobody can order right now. Try again in a moment.", nil)
}

func answer(w http.ResponseWriter, status int, data any) {
	httpx.WriteJSON(w, status, map[string]any{"data": data})
}

func hostOf(r *http.Request) string {
	if name, _, err := net.SplitHostPort(r.Host); err == nil {
		return strings.ToLower(name)
	}
	return strings.ToLower(r.Host)
}
