package main

import (
	"net/http"
	"net/url"
	"time"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
)

const (
	googleCallbackPattern = "/auth/v1/google/callback"

	oauthStateCookie = "podzone_oauth_state"
	// Same lifetime as the state kept by the auth service.
	oauthStateTTL = 10 * time.Minute
)

// setOAuthStateCookie remembers, in the browser that starts a Google sign-in,
// the state carried by the provider URL.
func setOAuthStateCookie(w http.ResponseWriter, providerURL string) {
	u, err := url.Parse(providerURL)
	if err != nil {
		return
	}
	state := u.Query().Get("state")
	if state == "" {
		return
	}
	// The callback URL is where the browser sends the cookie back.
	callback, err := url.Parse(u.Query().Get("redirect_uri"))
	secure := err == nil && callback.Scheme == "https"
	http.SetCookie(w, newOAuthStateCookie(state, int(oauthStateTTL.Seconds()), secure))
}

func clearOAuthStateCookie(w http.ResponseWriter) {
	http.SetCookie(w, newOAuthStateCookie("", -1, false))
}

func newOAuthStateCookie(value string, maxAge int, secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     oauthStateCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
}

func NewOAuthStateMiddleware() runtime.ServeMuxOption {
	return runtime.WithMiddlewares(requireOAuthStateCookie)
}

// requireOAuthStateCookie drops the state of a Google callback that does not
// match the browser's cookie. The auth service then refuses it like any unknown
// state and redirects to the login page.
func requireOAuthStateCookie(next runtime.HandlerFunc) runtime.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request, pathParams map[string]string) {
		// Match on the route, not the raw path, which has several spellings.
		pattern, ok := runtime.HTTPPattern(r.Context())
		if !ok || pattern.String() != googleCallbackPattern {
			next(w, r, pathParams)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}

		query := r.URL.Query()
		state := query.Get("state")
		if cookie, err := r.Cookie(oauthStateCookie); err != nil || cookie.Value != state {
			state = ""
		}
		r.URL.RawQuery = url.Values{"state": {state}, "code": {query.Get("code")}}.Encode()
		// The mux may have parsed a form already, body included.
		r.Form, r.PostForm = nil, nil
		// The request log runs afterwards and prints the query of this shared URL.
		defer func() { r.URL.RawQuery = "" }()
		next(w, r, pathParams)
	}
}
