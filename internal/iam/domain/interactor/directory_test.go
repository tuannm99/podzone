package interactor_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	entity "github.com/tuannm99/podzone/internal/iam/domain/entity"
	iaminteractor "github.com/tuannm99/podzone/internal/iam/domain/interactor"
	outputportmocks "github.com/tuannm99/podzone/internal/iam/domain/outputport/mocks"
	"github.com/tuannm99/podzone/pkg/collection"
)

func TestListDirectoryUsers_StaysInScope(t *testing.T) {
	ctx := context.Background()
	organizations := outputportmocks.NewMockOrganizationRepository(t)
	memberships := outputportmocks.NewMockMembershipRepository(t)
	directory := outputportmocks.NewMockUserDirectory(t)
	svc := iaminteractor.NewIAMUsecase(nil, nil, nil, nil, organizations, nil, memberships, nil, nil, directory)

	outsider := collection.Filter{Field: "id", Operator: collection.FilterIn, Values: []string{"99"}}
	query := collection.Query{Search: "a", Filters: []collection.Filter{outsider}}
	members := func(ids ...string) collection.Filter {
		return collection.Filter{Field: "id", Operator: collection.FilterIn, Values: ids}
	}
	memberships.EXPECT().ListUserIDsByTenant(mock.Anything, "t1").Return([]uint{1, 2}, nil)
	memberships.EXPECT().ListUserIDsByTenant(mock.Anything, "empty").Return(nil, nil)
	organizations.EXPECT().ListMemberUserIDs(mock.Anything, "o1").Return([]uint{3}, nil)

	for name, tc := range map[string]struct {
		scope entity.DirectoryScope
		want  []collection.Filter
	}{
		"tenant": {
			entity.DirectoryScope{Scope: entity.PolicyScopeTenant, TenantID: "t1"},
			[]collection.Filter{outsider, members("1", "2")},
		},
		"organization": {
			entity.DirectoryScope{Scope: entity.PolicyScopeOrganization, OrgID: "o1"},
			[]collection.Filter{outsider, members("3")},
		},
		"platform": {entity.DirectoryScope{Scope: entity.PolicyScopePlatform}, []collection.Filter{outsider}},
	} {
		t.Run(name, func(t *testing.T) {
			directory.EXPECT().List(mock.Anything, mock.MatchedBy(func(q collection.Query) bool {
				return q.Search == "a"
			})).RunAndReturn(func(_ context.Context, q collection.Query) (collection.Page[entity.User], error) {
				require.Equal(t, tc.want, q.Filters)
				return collection.Page[entity.User]{}, nil
			}).Once()
			_, err := svc.ListDirectoryUsers(ctx, tc.scope, query)
			require.NoError(t, err)
		})
	}

	// Neither may reach auth: an empty id list would mean no restriction.
	page, err := svc.ListDirectoryUsers(
		ctx, entity.DirectoryScope{Scope: entity.PolicyScopeTenant, TenantID: "empty"}, query,
	)
	require.NoError(t, err)
	require.Empty(t, page.Items)
	_, err = svc.ListDirectoryUsers(ctx, entity.DirectoryScope{}, query)
	require.ErrorIs(t, err, collection.ErrInvalidQuery)
}
