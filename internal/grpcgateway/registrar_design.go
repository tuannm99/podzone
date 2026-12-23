package grpcgateway

import (
	"context"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"

	pb "github.com/tuannm99/podzone/pkg/api/proto/design/v1"
)

type DesignRegistrar struct {
	AddrVal string
}

func (r *DesignRegistrar) Register(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	return pb.RegisterDesignServiceHandler(ctx, mux, conn)
}

func (r *DesignRegistrar) Addr() string { return r.AddrVal }
func (r *DesignRegistrar) Name() string { return "design" }
