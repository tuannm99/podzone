// Package pdstoreauth decides at the gRPC boundary what a user may do in a store. It asks Auth
// whether the session is active, and IAM for the permission.
package pdstoreauth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pbauthv1 "github.com/tuannm99/podzone/pkg/api/proto/auth/v1"
	pbiamv1 "github.com/tuannm99/podzone/pkg/api/proto/iam/v1"
)

type Config struct {
	Auth RPCConfig
	IAM  RPCConfig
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
	// RequireUser only asks for a user who is signed in.
	RequireUser(ctx context.Context) error
	RequireStore(ctx context.Context, tenantID string, storeID string, permission string) error
}

type tokenClaims struct {
	UserID         uint64 `json:"user_id"`
	ActiveTenantID string `json:"active_tenant_id"`
	SessionID      string `json:"session_id"`
	Key            string `json:"key"`
	jwt.RegisteredClaims
}

type iamAuthorizer struct {
	secret []byte
	key    string
	auth   pbauthv1.AuthServiceClient
	iam    pbiamv1.IAMQueryServiceClient
}

func New(lifecycle fx.Lifecycle, cfg Config) (Authorizer, error) {
	if cfg.Auth.JWTSecret == "" {
		return nil, errors.New("missing config: auth.jwt_secret")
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
		secret: []byte(cfg.Auth.JWTSecret),
		key:    cfg.Auth.JWTKey,
		auth:   pbauthv1.NewAuthServiceClient(authConn),
		iam:    pbiamv1.NewIAMQueryServiceClient(iamConn),
	}, nil
}

func (a *iamAuthorizer) RequireUser(ctx context.Context) error {
	_, _, err := a.session(ctx)
	return err
}

func (a *iamAuthorizer) RequireStore(ctx context.Context, tenantID string, storeID string, permission string) error {
	// The ids become part of the resource name and of storage keys.
	if !isID(tenantID) || !isID(storeID) {
		return status.Error(codes.InvalidArgument, "tenant id and store id are required")
	}
	ctx, claims, err := a.session(ctx)
	if err != nil {
		return err
	}
	if claims.ActiveTenantID != tenantID {
		return errDenied
	}
	membership, err := a.iam.GetTenantMembership(ctx, &pbiamv1.GetTenantMembershipRequest{
		TenantId: tenantID, UserId: claims.UserID,
	})
	if err != nil {
		return remoteError(err, errDenied)
	}
	if membership.GetMembership().GetStatus() != "active" {
		return errDenied
	}
	answer, err := a.iam.CheckPermission(ctx, &pbiamv1.CheckPermissionRequest{
		TenantId:   tenantID,
		UserId:     claims.UserID,
		Permission: permission,
		Resource:   "podzone:tenant/" + tenantID + "/store/" + storeID,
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

// session checks the token and that its session is still active in this workspace.
func (a *iamAuthorizer) session(ctx context.Context) (context.Context, *tokenClaims, error) {
	incoming, _ := metadata.FromIncomingContext(ctx)
	headers := incoming.Get("authorization")
	if len(headers) == 0 {
		return nil, nil, errSignedOut
	}
	token, ok := strings.CutPrefix(headers[0], "Bearer ")
	if !ok {
		return nil, nil, errSignedOut
	}
	claims := &tokenClaims{}
	_, err := jwt.ParseWithClaims(
		strings.TrimSpace(token), claims,
		func(*jwt.Token) (any, error) { return a.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil || (a.key != "" && claims.Key != a.key) || claims.UserID == 0 || claims.SessionID == "" {
		return nil, nil, errSignedOut
	}
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", headers[0])
	answer, err := a.auth.GetSession(ctx, &pbauthv1.GetSessionRequest{SessionId: claims.SessionID})
	if err != nil {
		return nil, nil, remoteError(err, errSignedOut)
	}
	session := answer.GetSession()
	if session.GetStatus() != "active" || session.GetUserId() != claims.UserID ||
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
