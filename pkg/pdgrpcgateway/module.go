package pdgrpcgateway

import (
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"go.uber.org/fx"
	_ "google.golang.org/genproto/googleapis/rpc/errdetails"
)

var Module = fx.Options(
	fx.Provide(newGatewayMux),
	fx.Invoke(startHTTPGateway),
)

type GatewayMuxParams struct {
	fx.In

	Opts []runtime.ServeMuxOption `group:"gateway-options"`
}

func newGatewayMux(p GatewayMuxParams) *runtime.ServeMux {
	opts := append([]runtime.ServeMuxOption{runtime.SetQueryParameterParser(&collectionQueryParser{})}, p.Opts...)
	return runtime.NewServeMux(opts...)
}
