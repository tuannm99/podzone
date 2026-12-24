package showcase

import (
	"log/slog"
	"net/http"

	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/kit/errcode"
	"github.com/metap-org/metap/pkg/kit/standard"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/metap-org/metap/pkg/web"
)

// workspaceAt answers whether the address of the request is one of a workspace. The web app asks that when a page
// opens, so it has to work while the list of workspaces is away: metap knows the ones in use.
func workspaceAt(addresses tenancy.WorkspaceLifecycle) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if tenantctx.Origin(r.Context()) != "" {
			web.Respond(w, http.StatusOK, map[string]any{"id": tenantctx.From(r.Context())}, nil)
			return
		}
		// metap does not say whether it found none or could not look.
		host, ok := tenancy.NormalizeHostname(r.Host)
		if ok {
			id, found, err := tenancy.LifecycleOrNone(addresses).TenantForHostname(r.Context(), host)
			if err != nil {
				slog.Error("looking up an address", standard.LogError, err)
				web.Respond(w, 0, nil, action.NewError(
					http.StatusServiceUnavailable, errcode.TenantUnavailable, "the list of workspaces cannot be read right now"))
				return
			}
			if found {
				web.Respond(w, http.StatusOK, map[string]any{"id": id}, nil)
				return
			}
		}
		web.Respond(w, 0, nil, action.NewError(http.StatusNotFound, errcode.NotFound, "no workspace has this address"))
	}
}
