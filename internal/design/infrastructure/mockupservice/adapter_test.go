package mockupservice_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/tuannm99/podzone/internal/design/domain"
	"github.com/tuannm99/podzone/internal/design/infrastructure/mockupservice"
	pbmockupv1 "github.com/tuannm99/podzone/pkg/api/proto/mockup/v1"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

type fakeMockup struct {
	pbmockupv1.MockupServiceClient
	err     error
	token   []string
	request *pbmockupv1.CreateRevisionRequest
}

func (f *fakeMockup) CreateRevision(
	ctx context.Context, request *pbmockupv1.CreateRevisionRequest, _ ...grpc.CallOption,
) (*pbmockupv1.Revision, error) {
	outgoing, _ := metadata.FromOutgoingContext(ctx)
	f.token, f.request = outgoing.Get("authorization"), request
	if f.err != nil {
		return nil, f.err
	}
	return &pbmockupv1.Revision{Id: "revision"}, nil
}

func TestCreateRevision(t *testing.T) {
	t.Parallel()
	client := &fakeMockup{}
	adapter := mockupservice.NewWithClient(client, pdlog.NopLogger{})
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer user"))
	revision := domain.NewRevision{
		Scope: domain.Scope{TenantID: "t", StoreID: "s"}, ProductID: "p", TemplateID: "shirt",
		Placed: []domain.PlacedDesign{{
			Placement: domain.Placement{Side: "front", DesignID: "d", WidthMM: 5},
			Design:    domain.Design{Name: "Sun", Image: domain.DesignImage{Key: "k", PreviewKey: "p", Width: 9}},
		}},
	}
	id, err := adapter.CreateRevision(ctx, revision)
	require.NoError(t, err)
	assert.Equal(t, "revision", id)
	assert.Equal(t, []string{"Bearer user"}, client.token)
	assert.Equal(t, "k", client.request.Placements[0].Art.ImageKey)
	assert.EqualValues(t, 9, client.request.Placements[0].Art.Width)

	for code, want := range map[codes.Code]codes.Code{
		codes.InvalidArgument:  codes.InvalidArgument,
		codes.PermissionDenied: codes.PermissionDenied,
		codes.Internal:         codes.Unavailable,
		codes.Unavailable:      codes.Unavailable,
	} {
		client.err = status.Error(code, "secret of the server")
		_, err := adapter.CreateRevision(ctx, revision)
		assert.Equal(t, want, status.Code(err), code)
		if code != want {
			assert.NotContains(t, err.Error(), "secret")
		}
	}
}
