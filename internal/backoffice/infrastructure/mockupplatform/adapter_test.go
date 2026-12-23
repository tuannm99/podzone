package mockupplatform

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	pbmockupv1 "github.com/tuannm99/podzone/pkg/api/proto/mockup/v1"
)

type fakeClient struct {
	pbmockupv1.MockupServiceClient
	asked    *pbmockupv1.CheckRevisionRequest
	problems []string
	err      error
}

func (f *fakeClient) CheckRevision(
	_ context.Context, request *pbmockupv1.CheckRevisionRequest, _ ...grpc.CallOption,
) (*pbmockupv1.CheckRevisionResponse, error) {
	f.asked = request
	return &pbmockupv1.CheckRevisionResponse{Problems: f.problems}, f.err
}

func TestCheckRevision(t *testing.T) {
	t.Parallel()
	client := &fakeClient{problems: []string{"no mockup"}}
	problems, err := NewWithClient(client).CheckRevision(t.Context(), catalogctx.DesignRevisionCheck{
		TenantID: "t", StoreID: "s", ProductID: "p", RevisionID: "r", Colors: []string{"White"},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"no mockup"}, problems)
	assert.Equal(t, []string{"t", "s", "p", "r", "White"}, []string{
		client.asked.TenantId, client.asked.StoreId, client.asked.ProductId, client.asked.Id, client.asked.Colors[0],
	})

	client.err = status.Error(codes.NotFound, "not found")
	_, err = NewWithClient(client).CheckRevision(t.Context(), catalogctx.DesignRevisionCheck{})
	require.ErrorIs(t, err, catalogctx.ErrDesignRevisionNotFound)
	client.err = status.Error(codes.Unavailable, "down")
	_, err = NewWithClient(client).CheckRevision(t.Context(), catalogctx.DesignRevisionCheck{})
	require.Error(t, err)
	require.NotErrorIs(t, err, catalogctx.ErrDesignRevisionNotFound)
}
