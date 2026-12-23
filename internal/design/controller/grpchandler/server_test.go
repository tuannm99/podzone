package grpchandler

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pbdesignv1 "github.com/tuannm99/podzone/pkg/api/proto/design/v1"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/pdstoreauth"
)

// denyAll refuses everything and remembers what was asked.
type denyAll struct {
	pdstoreauth.Authorizer
	tenant, store, permission string
}

func (d *denyAll) RequireUser(context.Context) error { return status.Error(codes.PermissionDenied, "") }

func (d *denyAll) RequireStore(_ context.Context, tenant string, store string, permission string) error {
	d.tenant, d.store, d.permission = tenant, store, permission
	return status.Error(codes.PermissionDenied, "")
}

// Without a use case, a call that skips the permission would panic.
func TestEveryCallNeedsPermission(t *testing.T) {
	t.Parallel()
	authz := &denyAll{}
	server := NewServer(nil, authz, nil, pdlog.NopLogger{})
	for name, test := range map[string]struct {
		call       func() error
		permission string
	}{
		"create upload": {func() error {
			_, err := server.CreateDesignUpload(t.Context(), &pbdesignv1.CreateDesignUploadRequest{TenantId: "t", StoreId: "s"})
			return err
		}, "store_config:update"},
		"complete upload": {func() error {
			request := &pbdesignv1.CompleteDesignUploadRequest{TenantId: "t", StoreId: "s"}
			_, err := server.CompleteDesignUpload(t.Context(), request)
			return err
		}, "store_config:update"},
		"list": {func() error {
			_, err := server.ListDesigns(t.Context(), &pbdesignv1.ListDesignsRequest{TenantId: "t", StoreId: "s"})
			return err
		}, "store_config:read"},
		"get": {func() error {
			_, err := server.GetDesign(t.Context(), &pbdesignv1.GetDesignRequest{TenantId: "t", StoreId: "s"})
			return err
		}, "store_config:read"},
		"get draft": {func() error {
			_, err := server.GetDraft(t.Context(), &pbdesignv1.GetDraftRequest{TenantId: "t", StoreId: "s"})
			return err
		}, "store_config:read"},
		"save draft": {func() error {
			_, err := server.SaveDraft(t.Context(), &pbdesignv1.SaveDraftRequest{TenantId: "t", StoreId: "s"})
			return err
		}, "store_config:update"},
		"publish draft": {func() error {
			_, err := server.PublishDraft(t.Context(), &pbdesignv1.PublishDraftRequest{TenantId: "t", StoreId: "s"})
			return err
		}, "store_config:update"},
	} {
		*authz = denyAll{}
		assert.Equal(t, codes.PermissionDenied, status.Code(test.call()), name)
		assert.Equal(t, denyAll{tenant: "t", store: "s", permission: test.permission}, *authz, name)
	}
}
