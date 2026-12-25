package checkout

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/metap-org/metap/pkg/kit/httpx"
)

// mockPageEnds is how long a payment page of the mock works. The buyer can always get a new one.
const mockPageEnds = 24 * time.Hour

// Mock lets everybody pay without money. The page says so, and orders have its name.
type Mock struct {
	key []byte
	now func() time.Time
}

// NewMock signs its pages, so that nobody can change the amount. All copies need the same secret.
func NewMock(secret string) *Mock {
	return &Mock{key: sign([]byte(secret), []byte("mock payment pages")), now: time.Now}
}

func sign(key, text []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(text)
	return mac.Sum(nil)
}

// Name implements Provider.
func (m *Mock) Name() string { return "mock" }

type mockPage struct {
	Payment
	Ends int64 `json:"ends"`
}

// Start implements Provider. It keeps nothing: the address has everything.
func (m *Mock) Start(_ context.Context, payment Payment) (string, error) {
	text, err := json.Marshal(mockPage{payment, m.now().Add(mockPageEnds).Unix()})
	if err != nil {
		return "", err
	}
	encode := base64.RawURLEncoding.EncodeToString
	return "/public/payments/mock/" + encode(text) + "." + encode(sign(m.key, text)), nil
}

func (m *Mock) read(token string) (mockPage, bool) {
	var page mockPage
	written, signature, _ := strings.Cut(token, ".")
	text, err := base64.RawURLEncoding.DecodeString(written)
	if err != nil {
		return page, false
	}
	sent, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !hmac.Equal(sent, sign(m.key, text)) || json.Unmarshal(text, &page) != nil {
		return page, false
	}
	return page, m.now().Unix() < page.Ends
}

// Mount implements Provider.
func (m *Mock) Mount(mux *http.ServeMux, settle Settle) {
	mux.HandleFunc("GET /public/payments/mock/{token}", func(w http.ResponseWriter, r *http.Request) {
		page, ok := m.read(r.PathValue("token"))
		if !ok {
			show(w, http.StatusNotFound, view{Problem: "This payment page does not work any more."})
			return
		}
		show(w, http.StatusOK, view{Payment: page.Payment})
	})
	mux.HandleFunc("POST /public/payments/mock/{token}", func(w http.ResponseWriter, r *http.Request) {
		page, ok := m.read(r.PathValue("token"))
		if !ok {
			show(w, http.StatusNotFound, view{Problem: "This payment page does not work any more."})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
		if r.PostFormValue("decision") == "pay" {
			id := "mock-" + hex.EncodeToString(sign(m.key, []byte("payment "+page.Key))[:10])
			if err := settle(r.Context(), Notice{Payment: page.Payment, ID: id}); err != nil {
				ids, _ := httpx.CurrentRequestIDs(r.Context())
				slog.Error("checkout: a payment of the mock could not be noted",
					"request_id", ids.RequestID, "error", err)
				show(
					w,
					http.StatusServiceUnavailable,
					view{Payment: page.Payment, Problem: "That did not work. Try again."},
				)
				return
			}
		}
		http.Redirect(w, r, pageOf(page.Key), http.StatusSeeOther)
	})
}

type view struct {
	Payment
	Problem string
}

func show(w http.ResponseWriter, status int, v view) {
	head := w.Header()
	head.Set("Content-Type", "text/html; charset=utf-8")
	head.Set("Cache-Control", "no-store")
	head.Set("Referrer-Policy", "no-referrer")
	head.Set("X-Content-Type-Options", "nosniff")
	head.Set("Content-Security-Policy",
		"default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = mockHTML.Execute(w, v)
}

var mockHTML = template.Must(template.New("mock").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<meta name="robots" content="noindex">
<title>Test payment</title>
<style>
:root { color-scheme: light dark; font: 16px/1.5 system-ui, sans-serif }
body { max-width: 24rem; margin: 12vh auto; padding: 0 1rem }
.amount { font-size: 2rem; font-weight: 600; margin: 1rem 0 }
.note { border: 1px solid #d97706; border-radius: .5rem; padding: .75rem 1rem }
.problem { color: #dc2626 }
form { display: flex; gap: .75rem; margin-top: 1.5rem }
button { flex: 1; font: inherit; padding: .6rem; border-radius: .5rem; border: 1px solid #888; cursor: pointer }
button[value=pay] { background: #166534; border-color: #166534; color: #fff }
</style>
</head>
<body>
<h1>Test payment</h1>
{{if .Problem}}<p class="problem" role="alert">{{.Problem}}</p>{{end}}
{{if .Key}}
<p class="note">This is a test. No money moves, and nobody asks for a card.</p>
<p class="amount">{{.Amount}} {{.Currency}}</p>
<form method="post">
<button name="decision" value="decline">Do not pay</button>
<button name="decision" value="pay">Pay</button>
</form>
{{end}}
</body>
</html>
`))
