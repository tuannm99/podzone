package interactor

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tuannm99/podzone/internal/iam/domain/entity"
	"github.com/tuannm99/podzone/pkg/collection"
)

func (s *interactor) AddMember(ctx context.Context, tenantID string, userID uint, roleName string) error {
	_, err := s.putMember(ctx, tenantID, userID, roleName, nil)
	return err
}

func (s *interactor) AddNewMember(ctx context.Context, tenantID string, userID uint, roleName string) error {
	_, err := s.putMember(ctx, tenantID, userID, roleName, func(current *entity.Membership) error {
		if current != nil && current.Status == entity.MembershipStatusActive {
			return entity.ErrMemberExists
		}
		return nil
	})
	return err
}

func (s *interactor) UpdateMemberRole(
	ctx context.Context,
	tenantID string,
	userID uint,
	roleName string,
) (*entity.Membership, error) {
	return s.putMember(ctx, tenantID, userID, roleName, func(current *entity.Membership) error {
		if current == nil {
			return entity.ErrMembershipNotFound
		}
		if current.Status != entity.MembershipStatusActive {
			return entity.ErrInactiveMembership
		}
		return nil
	})
}

// putMember gives the user the role, adding them when needed. check may refuse
// based on the membership they have now, nil when they have none.
func (s *interactor) putMember(
	ctx context.Context,
	tenantID string,
	userID uint,
	roleName string,
	check func(current *entity.Membership) error,
) (*entity.Membership, error) {
	if strings.TrimSpace(tenantID) == "" {
		return nil, entity.ErrTenantNotFound
	}
	if userID == 0 {
		return nil, entity.ErrInvalidUserID
	}
	roleName = strings.TrimSpace(roleName)
	if roleName == "" {
		return nil, entity.ErrInvalidRoleName
	}
	if !entity.IsWorkspaceRole(roleName) {
		return nil, entity.ErrInvalidMemberRole
	}
	role, err := s.roleQueries.GetByName(ctx, roleName)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	membership := entity.Membership{
		TenantID:  tenantID,
		UserID:    userID,
		RoleID:    role.ID,
		RoleName:  role.Name,
		Status:    entity.MembershipStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	err = s.membershipCommands.Change(ctx, tenantID, userID,
		func(state entity.MembershipState) (entity.MembershipChange, error) {
			if check != nil {
				if err := check(state.Current); err != nil {
					return entity.MembershipChange{}, err
				}
			}
			if err := state.CheckOwnership(userID, role.Name); err != nil {
				return entity.MembershipChange{}, err
			}
			if state.Current != nil {
				membership.CreatedAt = state.Current.CreatedAt
			}
			event, err := newMemberEvent(now, "tenant.member.added", tenantID, map[string]any{
				"tenant_id": tenantID,
				"user_id":   userID,
				"role_name": role.Name,
				"status":    membership.Status,
			})
			return entity.MembershipChange{Membership: &membership, Event: event}, err
		})
	if err != nil {
		return nil, err
	}
	return &membership, nil
}

func (s *interactor) RemoveMember(ctx context.Context, tenantID string, userID uint) error {
	if strings.TrimSpace(tenantID) == "" {
		return entity.ErrTenantNotFound
	}
	if userID == 0 {
		return entity.ErrInvalidUserID
	}
	return s.membershipCommands.Change(ctx, tenantID, userID,
		func(state entity.MembershipState) (entity.MembershipChange, error) {
			if state.Current == nil {
				return entity.MembershipChange{}, entity.ErrMembershipNotFound
			}
			if err := state.CheckOwnership(userID, ""); err != nil {
				return entity.MembershipChange{}, err
			}
			event, err := newMemberEvent(time.Now().UTC(), "tenant.member.removed", tenantID, map[string]any{
				"tenant_id": tenantID,
				"user_id":   userID,
			})
			return entity.MembershipChange{Event: event}, err
		})
}

// ListTenantMembers searches by name and email. Those belong to auth, so a
// search first asks auth which of the members match.
func (s *interactor) ListTenantMembers(
	ctx context.Context,
	tenantID string,
	query collection.Query,
) (entity.MemberPage, error) {
	if strings.TrimSpace(tenantID) == "" {
		return entity.MemberPage{}, entity.ErrTenantNotFound
	}
	query = query.Normalize()
	rootUserID, err := s.workspaceRootUserID(ctx, tenantID)
	if err != nil {
		return entity.MemberPage{}, err
	}

	if search := strings.TrimSpace(query.Search); search != "" {
		memberIDs, err := s.membershipQueries.ListUserIDsByTenant(ctx, tenantID)
		if err != nil {
			return entity.MemberPage{}, err
		}
		matches, err := s.usersByID(ctx, memberIDs, search)
		if err != nil {
			return entity.MemberPage{}, err
		}
		if len(matches) == 0 {
			empty := collection.NewPage([]entity.Membership{}, 0, query)
			return entity.MemberPage{Page: empty, RootUserID: rootUserID}, nil
		}
		matchedIDs := make([]string, 0, len(matches))
		for _, user := range matches {
			matchedIDs = append(matchedIDs, strconv.FormatUint(uint64(user.ID), 10))
		}
		query.Search = ""
		query.Filters = append(slices.Clone(query.Filters), collection.Filter{
			Field: "userId", Operator: collection.FilterIn, Values: matchedIDs,
		})
	}

	page, err := s.membershipQueries.ListPageByTenant(ctx, tenantID, query)
	if err != nil {
		return entity.MemberPage{}, err
	}
	pageIDs := make([]uint, 0, len(page.Items))
	for _, membership := range page.Items {
		pageIDs = append(pageIDs, membership.UserID)
	}
	users, err := s.usersByID(ctx, pageIDs, "")
	if err != nil {
		return entity.MemberPage{}, err
	}
	return entity.MemberPage{Page: page, Users: users, RootUserID: rootUserID}, nil
}

func (s *interactor) workspaceRootUserID(ctx context.Context, tenantID string) (uint, error) {
	tenant, err := s.tenantQueries.GetByID(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	if tenant.OrgID == "" {
		return 0, nil
	}
	organization, err := s.orgQueries.GetByID(ctx, tenant.OrgID)
	if err != nil {
		return 0, err
	}
	return organization.RootUserID, nil
}

// usersByID returns the users with these ids, only the matching ones when search
// is not empty.
func (s *interactor) usersByID(ctx context.Context, ids []uint, search string) ([]entity.User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if s.userDirectory == nil {
		return nil, entity.ErrUserDirectory
	}
	var users []entity.User
	for chunk := range slices.Chunk(ids, collection.MaxPageSize) {
		values := make([]string, 0, len(chunk))
		for _, id := range chunk {
			values = append(values, strconv.FormatUint(uint64(id), 10))
		}
		page, err := s.userDirectory.List(ctx, collection.Query{
			PageSize: collection.MaxPageSize,
			Search:   search,
			Filters:  []collection.Filter{{Field: "id", Operator: collection.FilterIn, Values: values}},
		})
		if err != nil {
			return nil, fmt.Errorf("%w: %w", entity.ErrUserDirectory, err)
		}
		users = append(users, page.Items...)
	}
	return users, nil
}
