package checkout

import (
	"context"

	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/kit/standard"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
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

// Dial finds podzone at an address such as dns:///podzone-grpc:4003. It does not connect yet. The network between the
// two is our own, as for everything else in the cluster.
func Dial(address, token string) (*grpc.ClientConn, error) {
	return grpc.NewClient(address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(calls),
		// The settings are here, and not in the DNS.
		grpc.WithDisableServiceConfig(),
		grpc.WithUnaryInterceptor(func(
			ctx context.Context, method string, in, out any, conn *grpc.ClientConn, next grpc.UnaryInvoker,
			options ...grpc.CallOption,
		) error {
			ids, _ := httpx.CurrentRequestIDs(ctx)
			return next(
				metadata.AppendToOutgoingContext(
					ctx, "authorization", "Bearer "+token, standard.HeaderRequestID, ids.RequestID),
				method,
				in,
				out,
				conn,
				options...)
		}),
	)
}
