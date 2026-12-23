package backoffice

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pbauthv1 "github.com/tuannm99/podzone/pkg/api/proto/auth/v1"
	pbiamv1 "github.com/tuannm99/podzone/pkg/api/proto/iam/v1"
	"github.com/tuannm99/podzone/pkg/toolkit"
)

type failingAuthClient struct {
	pbauthv1.AuthServiceClient
	err error
}

func (c failingAuthClient) GetSession(
	context.Context, *pbauthv1.GetSessionRequest, ...grpc.CallOption,
) (*pbauthv1.GetSessionResponse, error) {
	return nil, c.err
}

// Clients end the session on UNAUTHENTICATED, so an outage must not look like it.
func TestAuthorizeTenant_SessionErrorCodes(t *testing.T) {
	for code, want := range map[codes.Code]string{
		codes.NotFound:        graphQLErrorCodeUnauthenticated,
		codes.Unauthenticated: graphQLErrorCodeUnauthenticated,
		codes.Unavailable:     graphQLErrorCodeInternal,
	} {
		t.Run(code.String(), func(t *testing.T) {
			a := &authTenantAuthorizer{authClient: failingAuthClient{err: status.Error(code, "x")}}
			err := a.AuthorizeTenant(context.Background(), "session-1", "7", "tenant-1")
			require.Equal(t, want, graphQLError(context.Background(), err).Extensions["code"])
		})
	}
}

type storeAccessIAMClient struct {
	pbiamv1.IAMQueryServiceClient
	denied string
	err    error
	sizes  []int
}

func (c *storeAccessIAMClient) CheckPermissionForResources(
	_ context.Context, req *pbiamv1.CheckPermissionForResourcesRequest, _ ...grpc.CallOption,
) (*pbiamv1.CheckPermissionForResourcesResponse, error) {
	if c.err != nil {
		return nil, c.err
	}
	c.sizes = append(c.sizes, len(req.Resources))
	resp := &pbiamv1.CheckPermissionForResourcesResponse{}
	for _, resource := range req.Resources {
		if resource != c.denied && req.Permission == "store:read" && req.UserId == 7 {
			resp.AllowedResources = append(resp.AllowedResources, resource)
		}
	}
	return resp, nil
}

func TestReadableStoreIDs(t *testing.T) {
	ctx := toolkit.WithUserID(toolkit.WithTenantID(context.Background(), "t1"), "7")
	ids := make([]string, 0, maxResourcesPerCheck+1)
	for i := range maxResourcesPerCheck + 1 {
		ids = append(ids, fmt.Sprintf("s%d", i))
	}
	client := &storeAccessIAMClient{denied: "podzone:tenant/t1/store/s1"}
	readable, err := (&authTenantAuthorizer{iamClient: client}).ReadableStoreIDs(ctx, ids)
	require.NoError(t, err)
	require.Equal(t, []int{maxResourcesPerCheck, 1}, client.sizes)
	require.Len(t, readable, maxResourcesPerCheck)
	require.NotContains(t, readable, "s1")

	client = &storeAccessIAMClient{}
	readable, err = (&authTenantAuthorizer{iamClient: client}).ReadableStoreIDs(ctx, nil)
	require.NoError(t, err)
	require.Empty(t, readable)
	require.Empty(t, client.sizes)

	client.err = status.Error(codes.Unavailable, "down")
	_, err = (&authTenantAuthorizer{iamClient: client}).ReadableStoreIDs(ctx, ids[:1])
	require.Error(t, err)
}

type contactIAMClient struct {
	pbiamv1.IAMQueryServiceClient
	allowed bool
	err     error
}

func (c contactIAMClient) CheckPermission(
	_ context.Context, req *pbiamv1.CheckPermissionRequest, _ ...grpc.CallOption,
) (*pbiamv1.CheckPermissionResponse, error) {
	allowed := c.allowed && req.Permission == "store:update" && req.Resource == "podzone:tenant/t1/store/s1"
	return &pbiamv1.CheckPermissionResponse{Allowed: allowed}, c.err
}

func TestCanSeeBuyerContact(t *testing.T) {
	ctx := toolkit.WithUserID(toolkit.WithTenantID(context.Background(), "t1"), "7")

	visible, err := (&authTenantAuthorizer{iamClient: contactIAMClient{allowed: true}}).CanSeeBuyerContact(ctx, "s1")
	require.NoError(t, err)
	require.True(t, visible)

	visible, err = (&authTenantAuthorizer{iamClient: contactIAMClient{}}).CanSeeBuyerContact(ctx, "s1")
	require.NoError(t, err)
	require.False(t, visible)

	down := contactIAMClient{err: status.Error(codes.Unavailable, "down")}
	_, err = (&authTenantAuthorizer{iamClient: down}).CanSeeBuyerContact(ctx, "s1")
	require.Error(t, err)
}
