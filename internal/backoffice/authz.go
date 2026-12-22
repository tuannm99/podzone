package backoffice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	boconfig "github.com/tuannm99/podzone/internal/backoffice/config"
	pbauthv1 "github.com/tuannm99/podzone/pkg/api/proto/auth/v1"
	pbiamv1 "github.com/tuannm99/podzone/pkg/api/proto/iam/v1"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/toolkit"
	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

type TenantAuthorizer interface {
	AuthorizeTenant(ctx context.Context, sessionID, userID, tenantID string) error
	RequirePermission(ctx context.Context, userID, tenantID, permission, resource string) error
}

type PermissionDeniedError struct {
	Permission string
	Resource   string
}

func (e *PermissionDeniedError) Error() string {
	if strings.TrimSpace(e.Resource) == "" || e.Resource == "*" {
		return fmt.Sprintf("missing permission: %s", e.Permission)
	}
	return fmt.Sprintf("missing permission: %s on %s", e.Permission, e.Resource)
}

type PermissionMappingError struct {
	Object string
	Field  string
}

func (e *PermissionMappingError) Error() string {
	if e == nil || strings.TrimSpace(e.Object) == "" || strings.TrimSpace(e.Field) == "" {
		return "permission mapping is missing"
	}
	return fmt.Sprintf("permission mapping is missing for GraphQL field: %s.%s", e.Object, e.Field)
}

type authTenantAuthorizer struct {
	authClient pbauthv1.AuthServiceClient
	iamClient  pbiamv1.IAMQueryServiceClient
}

type authClientParams struct {
	fx.In

	Lifecycle fx.Lifecycle
	Logger    pdlog.Logger
	Config    boconfig.Config
}

func NewTenantAuthorizer(p authClientParams) (*authTenantAuthorizer, error) {
	authAddr := p.Config.Auth.GRPCHost + ":" + p.Config.Auth.GRPCPort
	authConn, err := grpc.NewClient(
		authAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("connect auth grpc %s: %w", authAddr, err)
	}

	iamAddr := p.Config.IAM.GRPCHost + ":" + p.Config.IAM.GRPCPort
	iamConn, err := grpc.NewClient(
		iamAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		_ = authConn.Close()
		return nil, fmt.Errorf("connect iam grpc %s: %w", iamAddr, err)
	}

	p.Lifecycle.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			if err := authConn.Close(); err != nil {
				_ = iamConn.Close()
				return err
			}
			return iamConn.Close()
		},
	})

	p.Logger.Info("backoffice auth gRPC client connected", "addr", authAddr)
	p.Logger.Info("backoffice iam gRPC client connected", "addr", iamAddr)
	return &authTenantAuthorizer{
		authClient: pbauthv1.NewAuthServiceClient(authConn),
		iamClient:  pbiamv1.NewIAMQueryServiceClient(iamConn),
	}, nil
}

func (a *authTenantAuthorizer) AuthorizeTenant(ctx context.Context, sessionID, userID, tenantID string) error {
	sessionResp, err := a.authClient.GetSession(ctx, &pbauthv1.GetSessionRequest{SessionId: sessionID})
	if code := status.Code(err); code == codes.NotFound || code == codes.Unauthenticated {
		return fmt.Errorf("session not found")
	}
	if err != nil {
		// Not an UNAUTHENTICATED answer: clients end the session on that one, and
		// an outage of auth says nothing about the session.
		return mapAuthzError("auth service check failed", err)
	}
	session := sessionResp.GetSession()
	if session == nil {
		return fmt.Errorf("session not found")
	}
	if session.Status != "active" {
		return fmt.Errorf("session is not active")
	}
	if session.UserId != mustParseUserID(userID) {
		return fmt.Errorf("session user mismatch")
	}
	if session.ActiveTenantId != tenantID {
		return fmt.Errorf("session tenant mismatch")
	}

	userIDNum, err := parseUserID(userID)
	if err != nil {
		return err
	}

	resp, err := a.iamClient.GetTenantMembership(ctx, &pbiamv1.GetTenantMembershipRequest{
		TenantId: tenantID,
		UserId:   userIDNum,
	})
	if err != nil {
		return mapAuthzError("tenant membership check failed", err)
	}
	if resp.GetMembership() == nil {
		return fmt.Errorf("tenant membership not found")
	}
	if resp.GetMembership().Status != "active" {
		return fmt.Errorf("tenant membership is inactive")
	}
	return nil
}

func (a *authTenantAuthorizer) RequirePermission(
	ctx context.Context,
	userID, tenantID, permission, resource string,
) error {
	userIDNum, err := parseUserID(userID)
	if err != nil {
		return err
	}
	resource = strings.TrimSpace(resource)
	if resource == "" {
		resource = "*"
	}

	resp, err := a.iamClient.CheckPermission(ctx, &pbiamv1.CheckPermissionRequest{
		TenantId:   tenantID,
		UserId:     userIDNum,
		Permission: permission,
		Resource:   resource,
	})
	if err != nil {
		return mapAuthzError("permission check failed", err)
	}
	if !resp.GetAllowed() {
		return &PermissionDeniedError{Permission: permission, Resource: resource}
	}
	return nil
}

// maxResourcesPerCheck is IAM's limit for one CheckPermissionForResources.
const maxResourcesPerCheck = 500

// ReadableStoreIDs keeps the stores that RequirePermission would let the current
// user read.
func (a *authTenantAuthorizer) ReadableStoreIDs(ctx context.Context, storeIDs []string) ([]string, error) {
	tenantID, err := toolkit.GetTenantID(ctx)
	if err != nil {
		return nil, err
	}
	userID, err := toolkit.GetUserID(ctx)
	if err != nil {
		return nil, err
	}
	userIDNum, err := parseUserID(userID)
	if err != nil {
		return nil, err
	}

	readable := make([]string, 0, len(storeIDs))
	for chunk := range slices.Chunk(storeIDs, maxResourcesPerCheck) {
		storeByResource := make(map[string]string, len(chunk))
		resources := make([]string, 0, len(chunk))
		for _, storeID := range chunk {
			resource := storeResource(tenantID, storeID)
			storeByResource[resource] = storeID
			resources = append(resources, resource)
		}
		resp, err := a.iamClient.CheckPermissionForResources(ctx, &pbiamv1.CheckPermissionForResourcesRequest{
			TenantId:   tenantID,
			UserId:     userIDNum,
			Permission: "store:read",
			Resources:  resources,
		})
		if err != nil {
			return nil, mapAuthzError("store access check failed", err)
		}
		for _, resource := range resp.GetAllowedResources() {
			if storeID, ok := storeByResource[resource]; ok {
				readable = append(readable, storeID)
			}
		}
	}
	return readable, nil
}

// CanSeeBuyerContact lets those see a buyer's email, phone and address who may
// change orders of the store.
func (a *authTenantAuthorizer) CanSeeBuyerContact(ctx context.Context, storeID string) (bool, error) {
	tenantID, err := toolkit.GetTenantID(ctx)
	if err != nil {
		return false, err
	}
	userID, err := toolkit.GetUserID(ctx)
	if err != nil {
		return false, err
	}
	err = a.RequirePermission(ctx, userID, tenantID, "store:update", storeResource(tenantID, storeID))
	var denied *PermissionDeniedError
	if errors.As(err, &denied) {
		return false, nil
	}
	return err == nil, err
}

func storeResource(tenantID, storeID string) string {
	return "podzone:tenant/" + strings.TrimSpace(tenantID) + "/store/" + strings.TrimSpace(storeID)
}

func parseUserID(userID string) (uint64, error) {
	if userID == "" {
		return 0, fmt.Errorf("authorization token missing user_id")
	}
	out, err := strconv.ParseUint(userID, 10, 64)
	if err != nil || out == 0 {
		return 0, fmt.Errorf("invalid user_id")
	}
	return out, nil
}

func mustParseUserID(userID string) uint64 {
	out, _ := strconv.ParseUint(userID, 10, 64)
	return out
}

func mapAuthzError(prefix string, err error) error {
	if err == nil {
		return nil
	}
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.InvalidArgument:
			return fmt.Errorf("%s: invalid request", prefix)
		case codes.NotFound:
			return fmt.Errorf("%s: tenant membership not found", prefix)
		case codes.PermissionDenied:
			return fmt.Errorf("%s: permission denied", prefix)
		case codes.FailedPrecondition:
			return fmt.Errorf("%s: tenant membership is inactive", prefix)
		default:
			return fmt.Errorf("%s: %s", prefix, st.Message())
		}
	}
	return fmt.Errorf("%s: %w", prefix, err)
}
