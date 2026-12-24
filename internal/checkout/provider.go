package checkout

import (
	"context"
	"net/http"
)

// Payment is what a buyer has to pay.
type Payment struct {
	// Host and Key name the checkout. A provider has to give both back.
	Host     string `json:"host"`
	Key      string `json:"key"`
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
}

// Notice says that a provider has the money.
type Notice struct {
	Payment
	// ID is the name of the payment at the provider. The same payment always has the same.
	ID string
}

// Settle notes a payment. After an error the provider has to say it again.
type Settle func(ctx context.Context, notice Notice) error

// Provider takes the money of buyers.
type Provider interface {
	// Name is in the addresses and on the orders.
	Name() string
	// Start returns the address of the page where the buyer pays.
	Start(ctx context.Context, payment Payment) (string, error)
	// Mount adds the routes under /public/payments/{name}/. Whatever calls settle has to be sure that the notice
	// comes from the provider.
	Mount(mux *http.ServeMux, settle Settle)
}

// pageOf is where the buyer sees what became of the checkout. It is a page of the web app.
func pageOf(key string) string { return "/checkout/" + key }
