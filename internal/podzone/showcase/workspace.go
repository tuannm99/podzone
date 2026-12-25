package showcase

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/kit/errcode"
	"github.com/metap-org/metap/pkg/kit/standard"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/metap-org/metap/pkg/web"

	"github.com/tuannm99/podzone/internal/stream"
)

// workspaceAt answers whether the address of the request is one of a workspace. The web app asks that when a page
// opens, so it has to work while the list of workspaces is away: metap knows the ones in use.
func workspaceAt(addresses tenancy.WorkspaceLifecycle) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var workspace uuid.UUID
		if tenantctx.Origin(r.Context()) != "" {
			workspace = tenantctx.From(r.Context())
		}
		var err error
		if workspace == uuid.Nil {
			workspace, err = lookUp(addresses, r)
		}
		if err == nil && workspace == uuid.Nil {
			err = action.NewError(http.StatusNotFound, errcode.NotFound, "no workspace has this address")
		}
		web.Respond(w, http.StatusOK, map[string]any{"id": workspace}, err)
	}
}

// found keeps a page from saying "there is no such shop" when nobody could look which workspace it is. The
// storefront would forget the page then, and a buyer the shop.
func found(addresses tenancy.WorkspaceLifecycle, page http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if workspace := tenantctx.From(r.Context()); workspace != uuid.Nil {
			w.Header().Set(stream.WorkspaceHeader, workspace.String())
		} else if _, err := lookUp(addresses, r); err != nil {
			web.Respond(w, 0, nil, err)
			return
		}
		page(w, r)
	}
}

// lookUp finds the workspace of the address once more, as metap does not say whether it found none or could not look.
func lookUp(addresses tenancy.WorkspaceLifecycle, r *http.Request) (uuid.UUID, error) {
	host, ok := tenancy.NormalizeHostname(r.Host)
	if !ok {
		return uuid.Nil, nil
	}
	id, _, err := tenancy.LifecycleOrNone(addresses).TenantForHostname(r.Context(), host)
	if err != nil {
		slog.ErrorContext(r.Context(), "looking up an address", standard.LogError, err)
		return uuid.Nil, action.NewError(
			http.StatusServiceUnavailable, errcode.TenantUnavailable, "the list of workspaces cannot be read right now")
	}
	return id, nil
}
