package grpcgateway

import (
	"context"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"

	pb "github.com/tuannm99/podzone/pkg/api/proto/mockup/v1"
)

type MockupRegistrar struct {
	AddrVal string
}

func (r *MockupRegistrar) Register(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	return pb.RegisterMockupServiceHandler(ctx, mux, conn)
}

func (r *MockupRegistrar) Addr() string { return r.AddrVal }
func (r *MockupRegistrar) Name() string { return "mockup" }
