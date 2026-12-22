package interactor

import (
	"context"
	"strings"
	"sync"

	"github.com/tuannm99/podzone/internal/iam/domain/entity"
)

// decider answers for one resource. It reads what it needs from the database at
// most once, so one decider can answer for many resources.
type decider func(resource string) (bool, error)

// limit is a set of statements that can only narrow what is already allowed.
// It allows everything when it has none, and nothing when they cannot be read.
type limit func(request entity.AccessRequest) bool

func newLimit(load func() ([]entity.PolicyStatement, error)) limit {
	load = sync.OnceValues(load)
	return func(request entity.AccessRequest) bool {
		statements, err := load()
		if err != nil {
			return false
		}
		return len(statements) == 0 || evaluatePolicyStatements(request, statements)
	}
}

func withinLimits(request entity.AccessRequest, limits ...limit) bool {
	for _, allows := range limits {
		if !allows(request) {
			return false
		}
	}
	return true
}

// tenantDecider decides about resources of one tenant for one user and
// permission.
func (s *interactor) tenantDecider(
	ctx context.Context,
	tenantID string,
	userID uint,
	permission string,
) (decider, error) {
	request := entity.AccessRequest{
		TenantID:   tenantID,
		UserID:     userID,
		Action:     permission,
		Attributes: requestAttributesFromContext(ctx),
	}
	if assumedRole, ok := entity.GetAssumedRole(ctx); ok {
		if assumedRole.RoleScope == entity.PolicyScopeTenant && assumedRole.TenantID != strings.TrimSpace(tenantID) {
			return func(string) (bool, error) { return false, nil }, nil
		}
		return s.assumedRoleDecider(ctx, request, assumedRole.RoleID), nil
	}

	tenant, err := s.tenantQueries.GetByID(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	request.OrgID = tenant.OrgID
	membership, err := s.membershipForAuthorization(ctx, tenant, userID)
	if err != nil {
		return nil, err
	}
	if membership.Status != entity.MembershipStatusActive {
		return nil, entity.ErrInactiveMembership
	}
	identityStatements, err := s.policyQueries.ListTenantUserStatements(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	groupStatements, err := s.policyQueries.ListTenantGroupStatements(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	identityStatements = append(identityStatements, groupStatements...)

	roleAllows := s.roleDecider(ctx, membership.RoleID, permission)
	roleBoundary := s.roleBoundaryLimit(ctx, membership.RoleID)
	userBoundary := newLimit(func() ([]entity.PolicyStatement, error) {
		return s.policyQueries.GetTenantUserPermissionBoundaryStatements(ctx, tenantID, userID)
	})
	organizationPolicy := newLimit(func() ([]entity.PolicyStatement, error) {
		if strings.TrimSpace(tenant.OrgID) == "" {
			return nil, nil
		}
		return s.orgQueries.ListServiceControlPolicyStatements(ctx, tenant.OrgID)
	})
	session := sessionPolicyLimit(ctx)

	return func(resource string) (bool, error) {
		request := withResource(request, resource)
		identity := explainPolicyStatements("identity", request, identityStatements)
		if identity.Allowed {
			return withinLimits(request, userBoundary, organizationPolicy, session), nil
		}
		if identity.Reason == "explicit deny matched" {
			return false, nil
		}
		allowed, err := roleAllows(request)
		if err != nil || !allowed {
			return false, err
		}
		return withinLimits(request, roleBoundary, userBoundary, organizationPolicy, session), nil
	}, nil
}

// roleDecider allows what the role's policies allow or, failing that, what the
// role's permission list has.
func (s *interactor) roleDecider(
	ctx context.Context,
	roleID uint64,
	permission string,
) func(entity.AccessRequest) (bool, error) {
	loadStatements := sync.OnceValues(func() ([]entity.PolicyStatement, error) {
		return s.policyQueries.ListRoleStatements(ctx, roleID)
	})
	hasPermission := sync.OnceValues(func() (bool, error) {
		return s.roleQueries.RoleHasPermission(ctx, roleID, permission)
	})
	return func(request entity.AccessRequest) (bool, error) {
		statements, err := loadStatements()
		if err != nil {
			return false, err
		}
		if len(statements) > 0 && evaluatePolicyStatements(request, statements) {
			return true, nil
		}
		return hasPermission()
	}
}

// assumedRoleDecider uses the permission list only for a role without policies.
func (s *interactor) assumedRoleDecider(
	ctx context.Context,
	request entity.AccessRequest,
	roleID uint64,
) decider {
	loadStatements := sync.OnceValues(func() ([]entity.PolicyStatement, error) {
		return s.policyQueries.ListRoleStatements(ctx, roleID)
	})
	hasPermission := sync.OnceValues(func() (bool, error) {
		return s.roleQueries.RoleHasPermission(ctx, roleID, request.Action)
	})
	roleBoundary := s.roleBoundaryLimit(ctx, roleID)
	session := sessionPolicyLimit(ctx)
	return func(resource string) (bool, error) {
		request := withResource(request, resource)
		statements, err := loadStatements()
		if err != nil {
			return false, err
		}
		var allowed bool
		if len(statements) > 0 {
			allowed = evaluatePolicyStatements(request, statements)
		} else if allowed, err = hasPermission(); err != nil {
			return false, err
		}
		return allowed && withinLimits(request, roleBoundary, session), nil
	}
}

func (s *interactor) roleBoundaryLimit(ctx context.Context, roleID uint64) limit {
	return newLimit(func() ([]entity.PolicyStatement, error) {
		return s.roleQueries.GetPermissionBoundaryStatements(ctx, roleID)
	})
}

func sessionPolicyLimit(ctx context.Context) limit {
	return newLimit(func() ([]entity.PolicyStatement, error) {
		return entity.GetSessionPolicyStatements(ctx), nil
	})
}

func withResource(request entity.AccessRequest, resource string) entity.AccessRequest {
	request.Resource = strings.TrimSpace(resource)
	if request.Resource == "" {
		request.Resource = "*"
	}
	return request
}
