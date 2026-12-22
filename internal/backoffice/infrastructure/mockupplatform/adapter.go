// Package mockupplatform asks the Mockup service about design revisions.
package mockupplatform

import (
	"context"
	"fmt"
	"net"

	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	boconfig "github.com/tuannm99/podzone/internal/backoffice/config"
	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	pbmockupv1 "github.com/tuannm99/podzone/pkg/api/proto/mockup/v1"
)

var _ catalogctx.DesignRevisions = (*Adapter)(nil)

type Adapter struct {
	client pbmockupv1.MockupServiceClient
}

func New(lifecycle fx.Lifecycle, cfg boconfig.Config) (*Adapter, error) {
	addr := net.JoinHostPort(cfg.Mockup.GRPCHost, cfg.Mockup.GRPCPort)
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("connect mockup grpc %s: %w", addr, err)
	}
	lifecycle.Append(fx.Hook{OnStop: func(context.Context) error { return conn.Close() }})
	return NewWithClient(pbmockupv1.NewMockupServiceClient(conn)), nil
}

func NewWithClient(client pbmockupv1.MockupServiceClient) *Adapter {
	return &Adapter{client: client}
}

func (a *Adapter) CheckRevision(
	ctx context.Context,
	check catalogctx.DesignRevisionCheck,
) ([]string, error) {
	response, err := a.client.CheckRevision(ctx, &pbmockupv1.CheckRevisionRequest{
		Id:        check.RevisionID,
		TenantId:  check.TenantID,
		StoreId:   check.StoreID,
		ProductId: check.ProductID,
		Colors:    check.Colors,
	})
	if status.Code(err) == codes.NotFound {
		return nil, catalogctx.ErrDesignRevisionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("check design revision: %w", err)
	}
	return response.GetProblems(), nil
}
