package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/stretchr/testify/require"

	pbauthv1 "github.com/tuannm99/podzone/pkg/api/proto/auth/v1"
	pbiamv1 "github.com/tuannm99/podzone/pkg/api/proto/iam/v1"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

type fakeAuthServer struct {
	pbauthv1.UnimplementedAuthServiceServer
	providerURL string
	callbacks   []*pbauthv1.GoogleCallbackRequest
}

func (s *fakeAuthServer) GoogleLogin(
	context.Context, *pbauthv1.GoogleLoginRequest,
) (*pbauthv1.GoogleLoginResponse, error) {
	return &pbauthv1.GoogleLoginResponse{RedirectUrl: s.providerURL}, nil
}

func (s *fakeAuthServer) GoogleCallback(
	_ context.Context, req *pbauthv1.GoogleCallbackRequest,
) (*pbauthv1.GoogleCallbackResponse, error) {
	s.callbacks = append(s.callbacks, req)
	return &pbauthv1.GoogleCallbackResponse{RedirectUrl: "https://app.example.com/cb"}, nil
}

func newOAuthGateway(t *testing.T, redirectURI string) (http.Handler, *fakeAuthServer) {
	t.Helper()
	srv := &fakeAuthServer{providerURL: "https://google.example/auth?" + url.Values{
		"state": {"a+b/c="}, "redirect_uri": {redirectURI},
	}.Encode()}
	mux := runtime.NewServeMux(NewRedirectResponseModifier(pdlog.NopLogger{}), NewOAuthStateMiddleware())
	require.NoError(t, pbauthv1.RegisterAuthServiceHandlerServer(context.Background(), mux, srv))
	require.NoError(t, pbiamv1.RegisterIAMServiceHandlerServer(
		context.Background(), mux, pbiamv1.UnimplementedIAMServiceServer{},
	))
	return mux, srv
}

func loginCookie(t *testing.T, gateway http.Handler) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	gateway.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/v1/google/login", nil))
	require.Equal(t, http.StatusTemporaryRedirect, rec.Code)
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	return cookies[0]
}

func TestInternalLookupsAreNotExposedOverHTTP(t *testing.T) {
	gateway, _ := newOAuthGateway(t, "http://localhost/cb")
	for _, target := range []string{
		"GET /auth/v1/users:by-identity?identity=owner",
		"POST /auth/v1/users:ensure-by-email",
		"GET /auth/v1/users/1",
	} {
		method, path, _ := strings.Cut(target, " ")
		rec := httptest.NewRecorder()
		gateway.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader("{}")))
		require.Equal(t, http.StatusNotFound, rec.Code, target)
	}

	// These paths still exist for other methods.
	for _, target := range []string{
		"GET /auth/v1/sessions/s1",
		"GET /auth/v1/iam/tenants/t1/members/1",
		"POST /auth/v1/iam/tenants/t1/members",
	} {
		method, path, _ := strings.Cut(target, " ")
		rec := httptest.NewRecorder()
		gateway.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader("{}")))
		require.Equal(t, http.StatusNotImplemented, rec.Code, target)
		// The fake IAM also answers 501, but with "method ... not implemented".
		require.NotContains(t, rec.Body.String(), "method ", target)
	}
}

func TestGoogleLogin_SetsStateCookie(t *testing.T) {
	gateway, _ := newOAuthGateway(t, "http://localhost:8080/auth/v1/google/callback")
	cookie := loginCookie(t, gateway)
	require.Equal(t, "a+b/c=", cookie.Value)
	require.True(t, cookie.HttpOnly)
	require.False(t, cookie.Secure)
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	require.Equal(t, 600, cookie.MaxAge)

	gateway, _ = newOAuthGateway(t, "https://api.example.com/auth/v1/google/callback")
	require.True(t, loginCookie(t, gateway).Secure)
}

func TestGoogleCallback_RequiresMatchingStateCookie(t *testing.T) {
	const matching = "code=C&state=a%2Bb%2Fc%3D"
	cases := []struct {
		name, path, query, cookie, wantState string
	}{
		{"same browser", "/auth/v1/google/callback", matching + "&scope=email&authuser=0", "a+b/c=", "a+b/c="},
		{"no cookie", "/auth/v1/google/callback", matching, "", ""},
		{"another state", "/auth/v1/google/callback", matching, "other", ""},
		{"second state value", "/auth/v1/google/callback", "code=C&state=mine&state=a%2Bb%2Fc%3D", "mine", "mine"},
		{"escaped path", "/auth/v1/google/%63allback", matching, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gateway, srv := newOAuthGateway(t, "http://localhost/cb")
			req := httptest.NewRequest(http.MethodGet, tc.path+"?"+tc.query, nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: oauthStateCookie, Value: tc.cookie})
			}
			rec := httptest.NewRecorder()
			gateway.ServeHTTP(rec, req)

			require.Equal(t, http.StatusTemporaryRedirect, rec.Code)
			require.Len(t, srv.callbacks, 1)
			require.Equal(t, tc.wantState, srv.callbacks[0].State)
			require.Equal(t, "C", srv.callbacks[0].Code)
			require.Empty(t, req.URL.RawQuery, "code and state must not reach the request log")
			require.Len(t, rec.Result().Cookies(), 1)
			require.Negative(t, rec.Result().Cookies()[0].MaxAge)
		})
	}
}

func TestGoogleCallback_FormBodyCannotCarryState(t *testing.T) {
	for _, override := range []string{"", http.MethodGet} {
		gateway, srv := newOAuthGateway(t, "http://localhost/cb")
		req := httptest.NewRequest(
			http.MethodPost, "/auth/v1/google/callback", strings.NewReader("code=C&state=stolen"),
		)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if override != "" {
			req.Header.Set("X-HTTP-Method-Override", override)
		}
		gateway.ServeHTTP(httptest.NewRecorder(), req)
		for _, callback := range srv.callbacks {
			require.Empty(t, callback.State)
		}
	}
}
