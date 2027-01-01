package checkout

import (
	"context"
	"log/slog"
	"time"

	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/kit/standard"
	"github.com/metap-org/metap/pkg/observe/spans"
	"github.com/metap-org/metap/pkg/web/middleware"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/resolver/dns"
	"google.golang.org/grpc/status"

	"github.com/tuannm99/podzone/internal/checkoutpb"
)

// calls takes turns between all copies of podzone, and asks another one when one is away. Every call may be repeated.
const calls = `{
	"loadBalancingConfig": [{"round_robin": {}}],
	"methodConfig": [{
		"name": [{}],
		"timeout": "8s",
		"retryPolicy": {
			"maxAttempts": 4, "initialBackoff": "0.1s", "maxBackoff": "1s", "backoffMultiplier": 2,
			"retryableStatusCodes": ["UNAVAILABLE"]
		}
	}]
}`

// Usually gRPC keeps the addresses for 30 seconds, also when nobody is there any more. A new version can replace all
// copies of podzone sooner than that, and then nobody could order until the 30 seconds are over.
func init() { dns.SetMinResolutionInterval(time.Second) }

// Dial finds podzone at an address such as dns:///podzone-grpc:4003. It does not connect yet. The network between the
// two is our own, as for everything else in the cluster.
func Dial(address, token string, metrics *middleware.MetricsRegistry) (*grpc.ClientConn, error) {
	return grpc.NewClient(address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(calls),
		// The settings are here, and not in the DNS.
		grpc.WithDisableServiceConfig(),
		grpc.WithUnaryInterceptor(func(
			ctx context.Context, method string, in, out any, conn *grpc.ClientConn, next grpc.UnaryInvoker,
			options ...grpc.CallOption,
		) error {
			ctx, span := spans.Start(ctx, spans.Client, "call podzone", slog.String("rpc.method", method))
			ids, _ := httpx.CurrentRequestIDs(ctx)
			trace, _ := httpx.CurrentTrace(ctx)
			ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token,
				standard.HeaderRequestID, ids.RequestID, standard.HeaderTraceparent, trace.ToTraceparentHeader())
			started := time.Now()
			err := next(ctx, method, in, out, conn, options...)
			code := status.Code(err)
			metrics.Called("podzone", code.String(), time.Since(started))
			span.Set(slog.String("rpc.status", code.String()))
			span.End(checkoutpb.Broken(code))
			return err
		}),
	)
}
