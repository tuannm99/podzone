package interactor

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/tuannm99/podzone/internal/iam/domain/entity"
	"github.com/tuannm99/podzone/pkg/collection"
)

func (s *interactor) ListDirectoryUsers(
	ctx context.Context,
	scope entity.DirectoryScope,
	query collection.Query,
) (collection.Page[entity.User], error) {
	if s.userDirectory == nil {
		return collection.Page[entity.User]{}, entity.ErrUserDirectory
	}
	query = query.Normalize()

	var memberIDs []uint
	var err error
	switch scope.Scope {
	case entity.PolicyScopePlatform:
		return s.userDirectory.List(ctx, query)
	case entity.PolicyScopeOrganization:
		memberIDs, err = s.orgQueries.ListMemberUserIDs(ctx, scope.OrgID)
	case entity.PolicyScopeTenant:
		memberIDs, err = s.membershipQueries.ListUserIDsByTenant(ctx, scope.TenantID)
	default:
		err = fmt.Errorf("%w: unsupported directory scope %q", collection.ErrInvalidQuery, scope.Scope)
	}
	if err != nil {
		return collection.Page[entity.User]{}, err
	}
	if len(memberIDs) == 0 {
		return collection.NewPage([]entity.User{}, 0, query), nil
	}
	// Auth requires every filter to match, so the caller's own filters can only
	// narrow this one.
	query.Filters = append(slices.Clone(query.Filters), userIDFilter("id", memberIDs))
	return s.userDirectory.List(ctx, query)
}

func userIDFilter(field string, ids []uint) collection.Filter {
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		values = append(values, strconv.FormatUint(uint64(id), 10))
	}
	return collection.Filter{Field: field, Operator: collection.FilterIn, Values: values}
}

func (s *interactor) ListPermissions(
	ctx context.Context,
	query collection.Query,
) (collection.Page[entity.Permission], error) {
	return s.roleQueries.ListPermissions(ctx, query.Normalize())
}
