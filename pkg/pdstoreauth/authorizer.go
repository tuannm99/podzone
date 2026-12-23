// Package pdstoreauth decides at the gRPC boundary what a user may do in a store. It asks Auth
// whether the session is active, and IAM for the permission.
package pdstoreauth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pbauthv1 "github.com/tuannm99/podzone/pkg/api/proto/auth/v1"
	pbiamv1 "github.com/tuannm99/podzone/pkg/api/proto/iam/v1"
	"github.com/tuannm99/podzone/pkg/pdauthn"
)

type Config struct {
	Auth RPCConfig
	IAM  RPCConfig
	// GuestSecret lets guests through RequireViewer. It is optional.
	GuestSecret string
}

type RPCConfig struct {
	JWTSecret string `mapstructure:"jwt_secret"`
	JWTKey    string `mapstructure:"jwt_key"`
	GRPCHost  string `mapstructure:"grpc_host"`
	GRPCPort  string `mapstructure:"grpc_port"`
}

func (c RPCConfig) Address() string { return net.JoinHostPort(c.GRPCHost, c.GRPCPort) }

// Authorizer returns gRPC status errors.
type Authorizer interface {
	// RequireViewer only asks for a user who is signed in, or a guest.
	RequireViewer(ctx context.Context) error
	RequireTenant(ctx context.Context, tenantID string, permission string) error
	RequireStore(ctx context.Context, tenantID string, storeID string, permission string) error
}

type iamAuthorizer struct {
	guests   *Guests
	verifier *pdauthn.Verifier
	auth     pbauthv1.AuthServiceClient
	iam      pbiamv1.IAMQueryServiceClient
}

func New(lifecycle fx.Lifecycle, cfg Config) (Authorizer, error) {
	if cfg.Auth.JWTSecret == "" {
		return nil, errors.New("missing config: auth.jwt_secret")
	}
	guests, err := NewGuests(cfg.GuestSecret, cfg.Auth.JWTSecret)
	if err != nil {
		return nil, err
	}
	insecureTransport := grpc.WithTransportCredentials(insecure.NewCredentials())
	authConn, err := grpc.NewClient(cfg.Auth.Address(), insecureTransport)
	if err != nil {
		return nil, fmt.Errorf("connect auth grpc: %w", err)
	}
	iamConn, err := grpc.NewClient(cfg.IAM.Address(), insecureTransport)
	if err != nil {
		_ = authConn.Close()
		return nil, fmt.Errorf("connect iam grpc: %w", err)
	}
	lifecycle.Append(fx.Hook{OnStop: func(context.Context) error {
		return errors.Join(authConn.Close(), iamConn.Close())
	}})
	return &iamAuthorizer{
		guests:   guests,
		verifier: pdauthn.NewVerifier(pdauthn.Config{JWTSecret: cfg.Auth.JWTSecret, JWTKey: cfg.Auth.JWTKey}),
		auth:     pbauthv1.NewAuthServiceClient(authConn),
		iam:      pbiamv1.NewIAMQueryServiceClient(iamConn),
	}, nil
}

func (a *iamAuthorizer) RequireViewer(ctx context.Context) error {
	if token, ok := bearer(ctx); ok && a.guests.accepts(token) {
		return nil
	}
	_, _, err := a.session(ctx)
	return err
}

func (a *iamAuthorizer) RequireTenant(ctx context.Context, tenantID string, permission string) error {
	if !isID(tenantID) {
		return status.Error(codes.InvalidArgument, "tenant id is required")
	}
	return a.require(ctx, tenantID, permission, "")
}

func (a *iamAuthorizer) RequireStore(ctx context.Context, tenantID string, storeID string, permission string) error {
	// The ids become part of the resource name and of storage keys.
	if !isID(tenantID) || !isID(storeID) {
		return status.Error(codes.InvalidArgument, "tenant id and store id are required")
	}
	return a.require(ctx, tenantID, permission, "podzone:tenant/"+tenantID+"/store/"+storeID)
}

func (a *iamAuthorizer) require(ctx context.Context, tenantID, permission, resource string) error {
	ctx, claims, err := a.session(ctx)
	if err != nil {
		return err
	}
	if claims.ActiveTenantID != tenantID {
		return errDenied
	}
	membership, err := a.iam.GetTenantMembership(ctx, &pbiamv1.GetTenantMembershipRequest{
		TenantId: tenantID, UserId: uint64(claims.UserID),
	})
	if err != nil {
		return remoteError(err, errDenied)
	}
	if membership.GetMembership().GetStatus() != "active" {
		return errDenied
	}
	answer, err := a.iam.CheckPermission(ctx, &pbiamv1.CheckPermissionRequest{
		TenantId:   tenantID,
		UserId:     uint64(claims.UserID),
		Permission: permission,
		Resource:   resource,
	})
	if err != nil {
		return remoteError(err, errDenied)
	}
	if !answer.GetAllowed() {
		return errDenied
	}
	return nil
}

var (
	// The frontend renews its session after this one.
	errSignedOut = status.Error(codes.Unauthenticated, "sign in again")
	errDenied    = status.Error(codes.PermissionDenied, "permission denied")
)

func bearer(ctx context.Context) (string, bool) {
	incoming, _ := metadata.FromIncomingContext(ctx)
	headers := incoming.Get("authorization")
	if len(headers) == 0 {
		return "", false
	}
	token, ok := strings.CutPrefix(headers[0], "Bearer ")
	return strings.TrimSpace(token), ok
}

// session checks the token and that its session is still active in this workspace.
func (a *iamAuthorizer) session(ctx context.Context) (context.Context, *pdauthn.Claims, error) {
	token, ok := bearer(ctx)
	if !ok {
		return nil, nil, errSignedOut
	}
	claims, err := a.verifier.ClaimsFromTokenString(token)
	if err != nil || claims.UserID == 0 || claims.SessionID == "" {
		return nil, nil, errSignedOut
	}
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	answer, err := a.auth.GetSession(ctx, &pbauthv1.GetSessionRequest{SessionId: claims.SessionID})
	if err != nil {
		return nil, nil, remoteError(err, errSignedOut)
	}
	session := answer.GetSession()
	if session.GetStatus() != "active" || session.GetUserId() != uint64(claims.UserID) ||
		session.GetActiveTenantId() != claims.ActiveTenantID {
		return nil, nil, errSignedOut
	}
	return ctx, claims, nil
}

// remoteError keeps an outage apart from a refusal.
func remoteError(err error, refusal error) error {
	switch status.Code(err) {
	case codes.NotFound, codes.PermissionDenied, codes.Unauthenticated, codes.FailedPrecondition,
		codes.InvalidArgument:
		return refusal
	default:
		return status.Error(codes.Unavailable, "permissions cannot be checked at the moment")
	}
}

func isID(value string) bool {
	if value == "" || len(value) > 100 {
		return false
	}
	for _, char := range value {
		if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && (char < '0' || char > '9') &&
			char != '-' && char != '_' {
			return false
		}
	}
	return true
}
