package pdstoreauth

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pbauthv1 "github.com/tuannm99/podzone/pkg/api/proto/auth/v1"
	pbiamv1 "github.com/tuannm99/podzone/pkg/api/proto/iam/v1"
	"github.com/tuannm99/podzone/pkg/pdauthn"
)

type fakeAuth struct {
	pbauthv1.AuthServiceClient
	session *pbauthv1.Session
	err     error
}

func (f fakeAuth) GetSession(
	context.Context, *pbauthv1.GetSessionRequest, ...grpc.CallOption,
) (*pbauthv1.GetSessionResponse, error) {
	return &pbauthv1.GetSessionResponse{Session: f.session}, f.err
}

type fakeIAM struct {
	pbiamv1.IAMQueryServiceClient
	membership string
	allowed    bool
	err        error
	asked      *pbiamv1.CheckPermissionRequest
}

func (f *fakeIAM) GetTenantMembership(
	context.Context, *pbiamv1.GetTenantMembershipRequest, ...grpc.CallOption,
) (*pbiamv1.GetTenantMembershipResponse, error) {
	return &pbiamv1.GetTenantMembershipResponse{
		Membership: &pbiamv1.TenantMembership{Status: f.membership},
	}, f.err
}

func (f *fakeIAM) CheckPermission(
	_ context.Context, request *pbiamv1.CheckPermissionRequest, _ ...grpc.CallOption,
) (*pbiamv1.CheckPermissionResponse, error) {
	f.asked = request
	return &pbiamv1.CheckPermissionResponse{Allowed: f.allowed}, nil
}

func signedIn(t *testing.T, secret string, method jwt.SigningMethod) context.Context {
	t.Helper()
	token, err := jwt.NewWithClaims(method, pdauthn.Claims{
		UserID: 7, ActiveTenantID: "t1", SessionID: "session",
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
	}).SignedString([]byte(secret))
	require.NoError(t, err)
	return metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer "+token))
}

type request struct {
	ctx    context.Context
	tenant string
	store  string
	auth   fakeAuth
	iam    fakeIAM
}

func TestRequireStore(t *testing.T) {
	t.Parallel()
	active := &pbauthv1.Session{Status: "active", UserId: 7, ActiveTenantId: "t1"}
	revoked := &pbauthv1.Session{Status: "revoked", UserId: 7, ActiveTenantId: "t1"}
	stranger := &pbauthv1.Session{Status: "active", UserId: 8, ActiveTenantId: "t1"}
	good := signedIn(t, "secret", jwt.SigningMethodHS256)
	forged := signedIn(t, "guess", jwt.SigningMethodHS256)
	otherAlgorithm := signedIn(t, "secret", jwt.SigningMethodHS512)
	unavailable := status.Error(codes.Unavailable, "down")

	// Each case changes one thing of a request that is allowed.
	for name, test := range map[string]struct {
		change func(*request)
		want   codes.Code
	}{
		"allowed":          {func(*request) {}, codes.OK},
		"not allowed":      {func(r *request) { r.iam.allowed = false }, codes.PermissionDenied},
		"inactive member":  {func(r *request) { r.iam.membership = "removed" }, codes.PermissionDenied},
		"iam is away":      {func(r *request) { r.iam.err = unavailable }, codes.Unavailable},
		"auth is away":     {func(r *request) { r.auth.err = unavailable }, codes.Unavailable},
		"unknown session":  {func(r *request) { r.auth.err = status.Error(codes.NotFound, "") }, codes.Unauthenticated},
		"ended session":    {func(r *request) { r.auth.session = revoked }, codes.Unauthenticated},
		"other user":       {func(r *request) { r.auth.session = stranger }, codes.Unauthenticated},
		"other workspace":  {func(r *request) { r.tenant = "t2" }, codes.PermissionDenied},
		"no token":         {func(r *request) { r.ctx = t.Context() }, codes.Unauthenticated},
		"other secret":     {func(r *request) { r.ctx = forged }, codes.Unauthenticated},
		"other algorithm":  {func(r *request) { r.ctx = otherAlgorithm }, codes.Unauthenticated},
		"no store":         {func(r *request) { r.store = "" }, codes.InvalidArgument},
		"store is a path":  {func(r *request) { r.store = "s1/../x" }, codes.InvalidArgument},
		"store is a match": {func(r *request) { r.store = "*" }, codes.InvalidArgument},
	} {
		r := request{good, "t1", "s1", fakeAuth{session: active}, fakeIAM{membership: "active", allowed: true}}
		test.change(&r)
		authorizer := &iamAuthorizer{
			verifier: pdauthn.NewVerifier(pdauthn.Config{JWTSecret: "secret"}),
			auth:     r.auth,
			iam:      &r.iam,
		}
		assert.Equal(
			t,
			test.want,
			status.Code(authorizer.RequireStore(r.ctx, r.tenant, r.store, "store_config:read")),
			name,
		)
		if test.want == codes.OK {
			assert.Equal(t, "podzone:tenant/t1/store/s1", r.iam.asked.Resource)
			assert.Equal(t, "store_config:read", r.iam.asked.Permission)
		}
	}
}

func TestRequireTenant(t *testing.T) {
	t.Parallel()
	active := &pbauthv1.Session{Status: "active", UserId: 7, ActiveTenantId: "t1"}
	signed := signedIn(t, "secret", jwt.SigningMethodHS256)

	for name, test := range map[string]struct {
		ctx     context.Context
		tenant  string
		allowed bool
		want    codes.Code
	}{
		"allowed":         {signed, "t1", true, codes.OK},
		"not allowed":     {signed, "t1", false, codes.PermissionDenied},
		"other workspace": {signed, "t2", true, codes.PermissionDenied},
		"no tenant":       {signed, "", true, codes.InvalidArgument},
		// The frontend renews its session after this answer only.
		"signed out": {t.Context(), "t1", true, codes.Unauthenticated},
	} {
		iam := &fakeIAM{membership: "active", allowed: test.allowed}
		authorizer := &iamAuthorizer{
			verifier: pdauthn.NewVerifier(
				pdauthn.Config{JWTSecret: "secret"},
			), auth: fakeAuth{session: active}, iam: iam,
		}
		assert.Equal(t, test.want, status.Code(authorizer.RequireTenant(test.ctx, test.tenant, "partner:read")), name)
		if test.want == codes.OK {
			assert.Equal(t, "partner:read", iam.asked.Permission)
			assert.Empty(t, iam.asked.Resource)
		}
	}
}
