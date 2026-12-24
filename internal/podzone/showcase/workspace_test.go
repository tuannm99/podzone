package showcase

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/stream"
)

type addressBook struct {
	tenancy.NoLifecycle
	known map[string]uuid.UUID
	err   error
}

func (a addressBook) TenantForHostname(_ context.Context, host string) (uuid.UUID, bool, error) {
	id, ok := a.known[host]
	return id, ok, a.err
}

func TestTheWorkspaceOfAnAddress(t *testing.T) {
	acme := uuid.New()
	ask := func(host string, book addressBook, known bool) (int, string) {
		ctx := t.Context()
		if known {
			ctx = tenantctx.WithOrigin(tenantctx.With(ctx, acme), acme, "http://"+host)
		}
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/public/workspace", nil)
		r.Host = host
		w := httptest.NewRecorder()
		workspaceAt(book)(w, r)
		return w.Code, w.Body.String()
	}
	book := addressBook{known: map[string]uuid.UUID{"acme.localhost": acme}}
	away := addressBook{err: errors.New("connection refused to 10.0.0.1")}

	code, body := ask("ACME.localhost:8090", book, false)
	require.Equal(t, http.StatusOK, code)
	require.JSONEq(t, `{"data":{"id":"`+acme.String()+`"}}`, body)
	code, _ = ask("nobody.localhost", book, false)
	require.Equal(t, http.StatusNotFound, code)
	code, body = ask("acme.localhost", away, false)
	require.Equal(t, http.StatusServiceUnavailable, code)
	require.NotContains(t, body, "10.0.0.1")
	code, body = ask("acme.localhost", away, true)
	require.Equal(t, http.StatusOK, code, "metap knew it")
	require.Contains(t, body, acme.String())
}

func TestAPageDoesNotForgetItsShop(t *testing.T) {
	page := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }
	ask := func(book addressBook, workspace uuid.UUID) int {
		r := httptest.NewRequestWithContext(
			tenantctx.With(t.Context(), workspace), http.MethodGet, "http://acme.localhost/public/shops/tees", nil)
		w := httptest.NewRecorder()
		found(book, page)(w, r)
		if workspace != uuid.Nil {
			require.Equal(t, workspace.String(), w.Header().Get(stream.WorkspaceHeader))
		}
		return w.Code
	}
	away := addressBook{err: errors.New("no connection")}
	require.Equal(t, http.StatusNotFound, ask(addressBook{}, uuid.Nil), "there is no such workspace")
	require.Equal(t, http.StatusServiceUnavailable, ask(away, uuid.Nil), "nobody knows")
	require.Equal(t, http.StatusNotFound, ask(away, uuid.New()), "it is known, so the page decides")
}
