package backoffice

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pbauthv1 "github.com/tuannm99/podzone/pkg/api/proto/auth/v1"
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
