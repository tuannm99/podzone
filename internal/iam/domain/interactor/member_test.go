package interactor_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	entity "github.com/tuannm99/podzone/internal/iam/domain/entity"
	iaminteractor "github.com/tuannm99/podzone/internal/iam/domain/interactor"
	outputportmocks "github.com/tuannm99/podzone/internal/iam/domain/outputport/mocks"
	"github.com/tuannm99/podzone/pkg/collection"
)

const (
	ownerID  = uint(1)
	viewerID = uint(2)
	newID    = uint(3)
)

func workspaceRoles() map[string]entity.Role {
	return map[string]entity.Role{
		entity.RoleTenantOwner:   {ID: 1, Name: entity.RoleTenantOwner},
		entity.RoleTenantAdmin:   {ID: 2, Name: entity.RoleTenantAdmin},
		entity.RoleTenantEditor:  {ID: 3, Name: entity.RoleTenantEditor},
		entity.RoleTenantViewer:  {ID: 4, Name: entity.RoleTenantViewer},
		entity.RolePlatformAdmin: {ID: 6, Name: entity.RolePlatformAdmin},
	}
}

func TestMemberRules(t *testing.T) {
	const tenantID = "t1"
	type usecase interface {
		AddMember(ctx context.Context, tenantID string, userID uint, roleName string) error
		AddNewMember(ctx context.Context, tenantID string, userID uint, roleName string) error
		UpdateMemberRole(
			ctx context.Context, tenantID string, userID uint, roleName string,
		) (*entity.Membership, error)
		RemoveMember(ctx context.Context, tenantID string, userID uint) error
		CreateInvite(
			ctx context.Context, tenantID, email, roleName string, invitedByUserID uint,
		) (*entity.TenantInvite, string, error)
		AcceptInvite(ctx context.Context, token string, userID uint, email string) (*entity.Membership, error)
	}
	update := func(userID uint, role string) func(usecase) error {
		return func(u usecase) error {
			_, err := u.UpdateMemberRole(context.Background(), tenantID, userID, role)
			return err
		}
	}
	remove := func(userID uint) func(usecase) error {
		return func(u usecase) error { return u.RemoveMember(context.Background(), tenantID, userID) }
	}
	cases := map[string]struct {
		root        uint
		secondOwner bool
		run         func(usecase) error
		want        error
		event       string
	}{
		"add new": {
			run:   func(u usecase) error { return u.AddNewMember(context.Background(), tenantID, newID, "tenant_editor") },
			event: "tenant.member.added",
		},
		"add new refuses a member": {
			run:  func(u usecase) error { return u.AddNewMember(context.Background(), tenantID, viewerID, "tenant_admin") },
			want: entity.ErrMemberExists,
		},
		"a platform role is not a workspace role": {
			run:  func(u usecase) error { return u.AddMember(context.Background(), tenantID, newID, "platform_admin") },
			want: entity.ErrInvalidMemberRole,
		},
		"change a role":               {run: update(viewerID, "tenant_admin"), event: "tenant.member.added"},
		"change a role of a stranger": {run: update(newID, "tenant_admin"), want: entity.ErrMembershipNotFound},
		"remove":                      {run: remove(viewerID), event: "tenant.member.removed"},
		"remove a stranger":           {run: remove(newID), want: entity.ErrMembershipNotFound},
		"demote the last owner":       {run: update(ownerID, "tenant_admin"), want: entity.ErrLastOwner},
		"remove the last owner":       {run: remove(ownerID), want: entity.ErrLastOwner},
		"keep the last owner":         {run: update(ownerID, "tenant_owner"), event: "tenant.member.added"},
		"demote one of two owners": {
			secondOwner: true, run: update(ownerID, "tenant_admin"), event: "tenant.member.added",
		},
		"remove one of two owners": {secondOwner: true, run: remove(ownerID), event: "tenant.member.removed"},
		"demote the creator": {
			root: ownerID, secondOwner: true, run: update(ownerID, "tenant_admin"), want: entity.ErrWorkspaceCreator,
		},
		"remove the creator": {
			root: ownerID, secondOwner: true, run: remove(ownerID), want: entity.ErrWorkspaceCreator,
		},
		"the older add demotes the last owner": {
			run:  func(u usecase) error { return u.AddMember(context.Background(), tenantID, ownerID, "tenant_viewer") },
			want: entity.ErrLastOwner,
		},
		"an invite demotes the last owner": {
			run: func(u usecase) error {
				_, token, err := u.CreateInvite(context.Background(), tenantID, "a@x.io", "tenant_viewer", ownerID)
				if err != nil {
					return err
				}
				_, err = u.AcceptInvite(context.Background(), token, ownerID, "a@x.io")
				return err
			},
			want: entity.ErrLastOwner,
		},
		"an accepted invite publishes an event": {
			run: func(u usecase) error {
				_, token, err := u.CreateInvite(context.Background(), tenantID, "a@x.io", "tenant_viewer", ownerID)
				if err != nil {
					return err
				}
				_, err = u.AcceptInvite(context.Background(), token, newID, "a@x.io")
				return err
			},
			event: "tenant.member.added",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, state := newIAMTestUsecase(t)
			state.roleByName = workspaceRoles()
			state.tenants[tenantID] = entity.Tenant{ID: tenantID}
			state.rootUserID = tc.root
			put := func(userID uint, role string) {
				state.memberships.items[membershipKey(tenantID, userID)] = entity.Membership{
					TenantID: tenantID, UserID: userID, RoleName: role, Status: entity.MembershipStatusActive,
				}
			}
			put(ownerID, entity.RoleTenantOwner)
			put(viewerID, entity.RoleTenantViewer)
			if tc.secondOwner {
				put(viewerID, entity.RoleTenantOwner)
			}

			err := tc.run(svc)
			require.ErrorIs(t, err, tc.want)
			if tc.want != nil {
				require.Empty(t, state.outboxRecords)
				return
			}
			require.Len(t, state.outboxRecords, 1)
			require.Equal(t, tc.event, state.outboxRecords[0].Envelope.Type)
			require.Equal(t, "pending", state.outboxRecords[0].Status)
		})
	}
}

// One request for many stores must give the answers of one request for each.
func TestCheckPermissionForResources_AgreesWithTheSingleCheck(t *testing.T) {
	const tenantID = "t1"
	storeA, storeB := entity.ResourceStore(tenantID, "a"), entity.ResourceStore(tenantID, "b")
	allow := func(resource string) entity.PolicyStatement {
		return entity.PolicyStatement{
			Effect: entity.PolicyEffectAllow, ActionPattern: "store:read", ResourcePattern: resource,
		}
	}
	deny := func(resource string) entity.PolicyStatement {
		statement := allow(resource)
		statement.Effect = entity.PolicyEffectDeny
		return statement
	}
	cases := map[string]struct {
		setup func(*iamTestState)
		ctx   func(context.Context) context.Context
		want  []string
	}{
		"role permission": {
			setup: func(s *iamTestState) { s.rolePermissions[4] = map[string]bool{"store:read": true} },
			want:  []string{storeA, storeB},
		},
		"role policy": {
			setup: func(s *iamTestState) { s.roleStatements[4] = []entity.PolicyStatement{allow("*")} },
			want:  []string{storeA, storeB},
		},
		"nothing granted": {setup: func(*iamTestState) {}, want: []string{}},
		"one store granted": {
			setup: func(s *iamTestState) {
				s.tenantDirect[membershipKey(tenantID, viewerID)] = []entity.PolicyStatement{allow(storeA)}
			},
			want: []string{storeA},
		},
		"one store denied": {
			setup: func(s *iamTestState) {
				s.rolePermissions[4] = map[string]bool{"store:read": true}
				s.tenantDirect[membershipKey(tenantID, viewerID)] = []entity.PolicyStatement{deny(storeA)}
			},
			want: []string{storeB},
		},
		"permission boundary": {
			setup: func(s *iamTestState) {
				s.rolePermissions[4] = map[string]bool{"store:read": true}
				s.tenantBoundaryStmts[membershipKey(tenantID, viewerID)] = []entity.PolicyStatement{allow(storeB)}
			},
			want: []string{storeB},
		},
		"role boundary": {
			setup: func(s *iamTestState) {
				s.rolePermissions[4] = map[string]bool{"store:read": true}
				s.roleBoundaryStmts[4] = []entity.PolicyStatement{allow(storeB)}
			},
			want: []string{storeB},
		},
		"organization policy": {
			setup: func(s *iamTestState) {
				s.tenants[tenantID] = entity.Tenant{ID: tenantID, OrgID: "o1"}
				s.rolePermissions[4] = map[string]bool{"store:read": true}
				s.orgStatements = []entity.PolicyStatement{allow(storeA)}
			},
			want: []string{storeA},
		},
		"session policy": {
			setup: func(s *iamTestState) { s.rolePermissions[4] = map[string]bool{"store:read": true} },
			ctx: func(ctx context.Context) context.Context {
				return entity.WithSessionPolicyStatements(ctx, []entity.PolicyStatement{allow(storeA)})
			},
			want: []string{storeA},
		},
		"assumed role": {
			setup: func(s *iamTestState) { s.roleStatements[9] = []entity.PolicyStatement{allow(storeB)} },
			ctx: func(ctx context.Context) context.Context {
				return entity.WithAssumedRole(ctx, entity.AssumedRole{
					RoleID: 9, RoleScope: entity.PolicyScopeTenant, TenantID: tenantID,
				})
			},
			want: []string{storeB},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, state := newIAMTestUsecase(t)
			state.tenants[tenantID] = entity.Tenant{ID: tenantID}
			state.memberships.items[membershipKey(tenantID, viewerID)] = entity.Membership{
				TenantID: tenantID, UserID: viewerID, RoleID: 4, Status: entity.MembershipStatusActive,
			}
			tc.setup(state)
			ctx := context.Background()
			if tc.ctx != nil {
				ctx = tc.ctx(ctx)
			}

			got, err := svc.CheckPermissionForResources(ctx, tenantID, viewerID, "store:read", []string{storeA, storeB})
			require.NoError(t, err)
			require.Equal(t, tc.want, got)

			single := []string{}
			for _, resource := range []string{storeA, storeB} {
				allowed, err := svc.CheckPermissionForResource(ctx, tenantID, viewerID, "store:read", resource)
				require.NoError(t, err)
				if allowed {
					single = append(single, resource)
				}
			}
			require.Equal(t, tc.want, single)
		})
	}

	svc, _ := newIAMTestUsecase(t)
	_, err := svc.CheckPermissionForResources(
		context.Background(), tenantID, viewerID, "store:read", make([]string, entity.MaxResourcesPerCheck+1),
	)
	require.ErrorIs(t, err, entity.ErrTooManyResources)
}

func TestListTenantMembers_NamesAndSearch(t *testing.T) {
	tenants := outputportmocks.NewMockTenantRepository(t)
	organizations := outputportmocks.NewMockOrganizationRepository(t)
	memberships := outputportmocks.NewMockMembershipRepository(t)
	directory := outputportmocks.NewMockUserDirectory(t)
	svc := iaminteractor.NewIAMUsecase(
		tenants, nil, nil, nil, organizations, nil, memberships, nil, nil, directory,
	)
	ctx := context.Background()
	tenants.EXPECT().GetByID(mock.Anything, "t1").Return(&entity.Tenant{ID: "t1", OrgID: "o1"}, nil)
	organizations.EXPECT().GetByID(mock.Anything, "o1").Return(&entity.Organization{RootUserID: 1}, nil)
	isLookup := func(search string, ids ...string) any {
		return mock.MatchedBy(func(q collection.Query) bool {
			return q.Search == search && q.PageSize == collection.MaxPageSize && len(q.Filters) == 1 &&
				q.Filters[0].Field == "id" && len(q.Filters[0].Values) == len(ids) && q.Filters[0].Values[0] == ids[0]
		})
	}

	// 150 members need two questions to auth.
	ids := make([]uint, 150)
	for i := range ids {
		ids[i] = uint(i + 1)
	}
	memberships.EXPECT().ListUserIDsByTenant(mock.Anything, "t1").Return(ids, nil)
	directory.EXPECT().List(mock.Anything, isLookup("neo", make100("1")...)).
		Return(collection.Page[entity.User]{}, nil).Once()
	directory.EXPECT().List(mock.Anything, mock.MatchedBy(func(q collection.Query) bool {
		return q.Search == "neo" && len(q.Filters[0].Values) == 50 && q.Filters[0].Values[0] == "101"
	})).Return(collection.Page[entity.User]{Items: []entity.User{{ID: 120}}}, nil).Once()
	memberships.EXPECT().ListPageByTenant(mock.Anything, "t1", mock.MatchedBy(func(q collection.Query) bool {
		return q.Search == "" && len(q.Filters) == 1 && q.Filters[0].Field == "userId" && q.Filters[0].Values[0] == "120"
	})).Return(collection.Page[entity.Membership]{Items: []entity.Membership{{UserID: 120}}, Total: 1}, nil).Once()
	directory.EXPECT().List(mock.Anything, isLookup("", "120")).
		Return(collection.Page[entity.User]{Items: []entity.User{{ID: 120, Email: "neo@x.io"}}}, nil).Once()

	page, err := svc.ListTenantMembers(ctx, "t1", collection.Query{Search: " neo "})
	require.NoError(t, err)
	require.Equal(t, uint(1), page.RootUserID)
	require.Equal(t, int64(1), page.Total)
	require.Equal(t, "neo@x.io", page.Users[0].Email)

	directory.EXPECT().List(mock.Anything, mock.Anything).Return(collection.Page[entity.User]{}, nil).Twice()
	page, err = svc.ListTenantMembers(ctx, "t1", collection.Query{Search: "nobody"})
	require.NoError(t, err)
	require.Empty(t, page.Items)

	directory.EXPECT().List(mock.Anything, mock.Anything).
		Return(collection.Page[entity.User]{}, errors.New("down")).Once()
	_, err = svc.ListTenantMembers(ctx, "t1", collection.Query{Search: "neo"})
	require.ErrorIs(t, err, entity.ErrUserDirectory)
}

func make100(first string) []string {
	values := make([]string, 100)
	values[0] = first
	return values
}
