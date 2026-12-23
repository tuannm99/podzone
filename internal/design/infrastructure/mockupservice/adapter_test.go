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

func (f *fakeMockup) GetTemplate(
	ctx context.Context, request *pbmockupv1.GetTemplateRequest, _ ...grpc.CallOption,
) (*pbmockupv1.Template, error) {
	outgoing, _ := metadata.FromOutgoingContext(ctx)
	f.token = outgoing.Get("authorization")
	return &pbmockupv1.Template{Id: request.Id, MinDpi: 100, Sides: []*pbmockupv1.TemplateSide{
		{Name: "front", PrintWidthMm: 10, PrintHeightMm: 20},
	}}, f.err
}

func TestGetTemplate(t *testing.T) {
	t.Parallel()
	client := &fakeMockup{}
	adapter := mockupservice.NewWithClient(client, pdlog.NopLogger{})
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer user"))
	template, err := adapter.GetTemplate(ctx, "shirt")
	require.NoError(t, err)
	assert.Equal(t, []string{"Bearer user"}, client.token)
	assert.Equal(t, &domain.Template{
		MinDPI: 100, Places: map[string]domain.PrintPlace{"front": {WidthMM: 10, HeightMM: 20}},
	}, template)

	client.err = status.Error(codes.NotFound, "")
	_, err = adapter.GetTemplate(ctx, "shirt")
	require.ErrorIs(t, err, domain.ErrNotFound)
	client.err = status.Error(codes.Internal, "")
	_, err = adapter.GetTemplate(ctx, "shirt")
	assert.Equal(t, codes.Unavailable, status.Code(err))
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
