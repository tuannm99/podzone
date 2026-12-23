package grpchandler

import (
	"context"
	"fmt"
	"strings"

	"github.com/tuannm99/podzone/pkg/collection/pbcollection"

	iammapper "github.com/tuannm99/podzone/internal/iam/controller/mapper"
	"github.com/tuannm99/podzone/internal/iam/domain/entity"
	pbiamv1 "github.com/tuannm99/podzone/pkg/api/proto/iam/v1"
	"github.com/tuannm99/podzone/pkg/collection"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *IAMQueryServer) ListDirectoryUsers(
	ctx context.Context,
	req *pbiamv1.ListDirectoryUsersRequest,
) (*pbiamv1.ListDirectoryUsersResponse, error) {
	ctx, actorUserID, err := s.authorizedContext(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}
	scope, err := s.requireDirectoryAccess(
		ctx,
		actorUserID,
		req.GetScope(),
		req.GetOrgId(),
		req.GetTenantId(),
	)
	if err != nil {
		return nil, iamStatusError(err)
	}
	page, err := s.queries.ListDirectoryUsers(ctx, scope, pbcollection.ToQuery(req.GetCollection()))
	if err != nil {
		return nil, iamStatusError(err)
	}
	users := make([]*pbiamv1.DirectoryUser, 0, len(page.Items))
	for _, user := range page.Items {
		users = append(users, iammapper.ToPBDirectoryUser(user))
	}
	return &pbiamv1.ListDirectoryUsersResponse{
		Users:    users,
		PageInfo: pbcollection.ToPageInfo(page),
	}, nil
}

func (s *IAMQueryServer) ListPermissions(
	ctx context.Context,
	req *pbiamv1.ListPermissionsRequest,
) (*pbiamv1.ListPermissionsResponse, error) {
	ctx, actorUserID, err := s.authorizedContext(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}
	if _, err := s.requireDirectoryAccess(
		ctx,
		actorUserID,
		req.GetScope(),
		req.GetOrgId(),
		req.GetTenantId(),
	); err != nil {
		return nil, iamStatusError(err)
	}
	page, err := s.queries.ListPermissions(ctx, pbcollection.ToQuery(req.GetCollection()))
	if err != nil {
		return nil, iamStatusError(err)
	}
	permissions := make([]*pbiamv1.Permission, 0, len(page.Items))
	for _, permission := range page.Items {
		permissions = append(permissions, iammapper.ToPBPermission(permission))
	}
	return &pbiamv1.ListPermissionsResponse{
		Permissions: permissions,
		PageInfo:    pbcollection.ToPageInfo(page),
	}, nil
}

// requireDirectoryAccess returns the scope it authorized. Read with that scope,
// not with the fields of the request.
func (s *IAMQueryServer) requireDirectoryAccess(
	ctx context.Context,
	actorUserID uint,
	scope string,
	orgID string,
	tenantID string,
) (entity.DirectoryScope, error) {
	scope = strings.TrimSpace(scope)
	if scope == "" {
		switch {
		case strings.TrimSpace(orgID) != "":
			scope = entity.PolicyScopeOrganization
		case strings.TrimSpace(tenantID) != "":
			scope = entity.PolicyScopeTenant
		default:
			scope = entity.PolicyScopePlatform
		}
	}
	directory := entity.DirectoryScope{
		Scope:    scope,
		OrgID:    strings.TrimSpace(orgID),
		TenantID: strings.TrimSpace(tenantID),
	}
	var err error
	switch scope {
	case entity.PolicyScopePlatform:
		err = s.queries.RequirePlatformPermission(ctx, actorUserID, "platform:manage_roles")
	case entity.PolicyScopeOrganization:
		if directory.OrgID == "" {
			return directory, fmt.Errorf("%w: organization id is required", collection.ErrInvalidQuery)
		}
		err = s.queries.RequireOrganizationPermission(ctx, directory.OrgID, actorUserID, "organization:manage_iam")
	case entity.PolicyScopeTenant:
		if directory.TenantID == "" {
			return directory, fmt.Errorf("%w: tenant id is required", collection.ErrInvalidQuery)
		}
		err = s.queries.RequirePermission(ctx, directory.TenantID, actorUserID, "tenant:manage_members")
	default:
		err = fmt.Errorf("%w: unsupported directory scope %q", collection.ErrInvalidQuery, scope)
	}
	return directory, err
}
