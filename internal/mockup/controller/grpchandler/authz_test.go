package grpchandler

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

	"github.com/tuannm99/podzone/internal/mockup/domain"
	pbauthv1 "github.com/tuannm99/podzone/pkg/api/proto/auth/v1"
	pbiamv1 "github.com/tuannm99/podzone/pkg/api/proto/iam/v1"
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

func signedIn(t *testing.T, secret string, method jwt.SigningMethod, tenant string) context.Context {
	t.Helper()
	token, err := jwt.NewWithClaims(method, tokenClaims{
		UserID: 7, ActiveTenantID: tenant, SessionID: "session",
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
	}).SignedString([]byte(secret))
	require.NoError(t, err)
	return metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer "+token))
}

type request struct {
	ctx   context.Context
	scope domain.Scope
	auth  fakeAuth
	iam   fakeIAM
}

func TestRequireStore(t *testing.T) {
	t.Parallel()
	scope := domain.Scope{TenantID: "t1", StoreID: "s1"}
	active := &pbauthv1.Session{Status: "active", UserId: 7, ActiveTenantId: "t1"}
	revoked := &pbauthv1.Session{Status: "revoked", UserId: 7, ActiveTenantId: "t1"}
	stranger := &pbauthv1.Session{Status: "active", UserId: 8, ActiveTenantId: "t1"}
	good := signedIn(t, "secret", jwt.SigningMethodHS256, "t1")
	forged := signedIn(t, "guess", jwt.SigningMethodHS256, "t1")
	otherAlgorithm := signedIn(t, "secret", jwt.SigningMethodHS512, "t1")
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
		"other workspace":  {func(r *request) { r.scope.TenantID = "t2" }, codes.PermissionDenied},
		"no token":         {func(r *request) { r.ctx = t.Context() }, codes.Unauthenticated},
		"other secret":     {func(r *request) { r.ctx = forged }, codes.Unauthenticated},
		"other algorithm":  {func(r *request) { r.ctx = otherAlgorithm }, codes.Unauthenticated},
		"no store":         {func(r *request) { r.scope.StoreID = "" }, codes.InvalidArgument},
		"store is a path":  {func(r *request) { r.scope.StoreID = "s1/../x" }, codes.InvalidArgument},
		"store is a match": {func(r *request) { r.scope.StoreID = "*" }, codes.InvalidArgument},
	} {
		r := request{good, scope, fakeAuth{session: active}, fakeIAM{membership: "active", allowed: true}}
		test.change(&r)
		authorizer := &iamAuthorizer{secret: []byte("secret"), auth: r.auth, iam: &r.iam}
		assert.Equal(t, test.want, status.Code(authorizer.RequireStore(r.ctx, r.scope, "store_config:read")), name)
		if test.want == codes.OK {
			assert.Equal(t, "podzone:tenant/t1/store/s1", r.iam.asked.Resource)
			assert.Equal(t, "store_config:read", r.iam.asked.Permission)
		}
	}
}
