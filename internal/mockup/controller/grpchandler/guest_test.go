package grpchandler

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx/fxtest"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/tuannm99/podzone/internal/mockup/config"
	pbmockupv1 "github.com/tuannm99/podzone/pkg/api/proto/mockup/v1"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/pdstoreauth"
)

// Acceptance criterion 10 of PZEP-0028, for calls that are added later too. Without a use case, a
// call that lets the guest in panics.
func TestGuestsOnlyReadTemplates(t *testing.T) {
	t.Parallel()
	secret := strings.Repeat("g", 32)
	lifecycle := fxtest.NewLifecycle(t)
	authz, err := pdstoreauth.New(lifecycle, pdstoreauth.Config{
		Auth:        pdstoreauth.RPCConfig{JWTSecret: "users", GRPCHost: "localhost", GRPCPort: "1"},
		IAM:         pdstoreauth.RPCConfig{GRPCHost: "localhost", GRPCPort: "1"},
		GuestSecret: secret,
	})
	require.NoError(t, err)
	lifecycle.RequireStart()
	t.Cleanup(func() { lifecycle.RequireStop() })
	guests, err := pdstoreauth.NewGuests(secret, "users")
	require.NoError(t, err)
	token, err := guests.Issue(time.Now(), time.Hour)
	require.NoError(t, err)
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer "+token))

	server := NewServer(nil, authz, nil, config.Config{}, pdlog.NopLogger{})
	inAStore := func(request any) error {
		message := request.(proto.Message).ProtoReflect()
		for _, name := range []protoreflect.Name{"tenant_id", "store_id"} {
			if field := message.Descriptor().Fields().ByName(name); field != nil {
				message.Set(field, protoreflect.ValueOfString("x1"))
			}
		}
		return nil
	}
	for _, method := range pbmockupv1.MockupService_ServiceDesc.Methods {
		call := func() error {
			_, err := method.Handler(server, ctx, inAStore, nil)
			return err
		}
		if method.MethodName == "ListTemplates" || method.MethodName == "GetTemplate" {
			assert.Panics(t, func() { _ = call() }, method.MethodName)
			continue
		}
		assert.Equal(t, codes.Unauthenticated, status.Code(call()), method.MethodName)
	}
}
