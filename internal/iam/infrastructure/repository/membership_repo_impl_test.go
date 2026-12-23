package repository

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/iam/domain/entity"
	"github.com/tuannm99/podzone/internal/iam/migrations"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/messaging"
	"github.com/tuannm99/podzone/pkg/testkit"
)

func TestMembershipRepository(t *testing.T) {
	ctx := context.Background()
	db := testkit.PostgresDB(t)
	require.NoError(t, migrations.Apply(ctx, db.DB, "postgres"))
	repo, err := NewMembershipRepository(repoParams{DB: db})
	require.NoError(t, err)

	roles := map[string]uint64{}
	for _, name := range []string{entity.RoleTenantOwner, entity.RoleTenantViewer} {
		var id uint64
		require.NoError(t, db.Get(&id, `SELECT id FROM iam_roles WHERE name = $1`, name))
		roles[name] = id
	}
	exec := func(query string, args ...any) {
		_, err := db.Exec(query, args...)
		require.NoError(t, err)
	}
	newTenant := func(id string, members map[uint]string) {
		exec(`INSERT INTO tenants (id, slug, name) VALUES ($1, $1, $1)`, id)
		for userID, role := range members {
			require.NoError(t, repo.Upsert(ctx, entity.Membership{
				TenantID: id, UserID: userID, RoleID: roles[role], Status: entity.MembershipStatusActive,
				CreatedAt: time.Now(), UpdatedAt: time.Now(),
			}))
		}
	}
	removal := func(userID uint, eventID string) func(entity.MembershipState) (entity.MembershipChange, error) {
		return func(state entity.MembershipState) (entity.MembershipChange, error) {
			return entity.MembershipChange{Event: messaging.OutboxRecord{ID: eventID, Status: "pending"}},
				state.CheckOwnership(userID, "")
		}
	}
	count := func(query string, args ...any) int {
		var n int
		require.NoError(t, db.Get(&n, query, args...))
		return n
	}

	t.Run("two owners removing each other leave one", func(t *testing.T) {
		newTenant("race", map[uint]string{1: entity.RoleTenantOwner, 2: entity.RoleTenantOwner})
		results := make(chan error, 2)
		for _, userID := range []uint{1, 2} {
			go func() {
				results <- repo.Change(ctx, "race", userID,
					func(state entity.MembershipState) (entity.MembershipChange, error) {
						// Long enough for the other removal to read a stale count without the lock.
						time.Sleep(100 * time.Millisecond)
						return removal(userID, "race-"+string(rune('0'+userID)))(state)
					})
			}()
		}
		first, second := <-results, <-results
		if first != nil {
			first, second = second, first
		}
		require.NoError(t, first)
		require.ErrorIs(t, second, entity.ErrLastOwner)
		require.Equal(t, 1, count(`SELECT COUNT(*) FROM tenant_memberships WHERE tenant_id = 'race'`))
		require.Equal(t, 1, count(`SELECT COUNT(*) FROM message_outbox WHERE id LIKE 'race-%'`))
	})

	t.Run("removal deletes every grant in this tenant only", func(t *testing.T) {
		for _, id := range []string{"gone", "kept"} {
			newTenant(id, map[uint]string{1: entity.RoleTenantOwner, 2: entity.RoleTenantViewer})
			exec(`INSERT INTO iam_tenant_user_policy_attachments (tenant_id, user_id, policy_id)
			      SELECT $1, 2, id FROM iam_policies WHERE name = 'managed/tenant_admin'`, id)
			exec(`INSERT INTO iam_tenant_user_permission_boundaries (tenant_id, user_id, policy_id)
			      SELECT $1, 2, id FROM iam_policies WHERE name = 'managed/tenant_admin'`, id)
			exec(`INSERT INTO iam_tenant_user_inline_policies (tenant_id, user_id, name) VALUES ($1, 2, 'p')`, id)
			exec(`INSERT INTO iam_groups (scope, tenant_id, name) VALUES ('tenant', $1, 'g')`, id)
			exec(`INSERT INTO iam_group_members (group_id, user_id)
			      SELECT id, 2 FROM iam_groups WHERE tenant_id = $1`, id)
		}
		require.NoError(t, repo.Change(ctx, "gone", 2, removal(2, "gone-2")))

		for id, want := range map[string]int{"gone": 0, "kept": 1} {
			for _, table := range []string{
				"tenant_memberships",
				"iam_tenant_user_policy_attachments",
				"iam_tenant_user_permission_boundaries",
				"iam_tenant_user_inline_policies",
			} {
				require.Equal(t, want,
					count(`SELECT COUNT(*) FROM `+table+` WHERE tenant_id = $1 AND user_id = 2`, id), table)
			}
			require.Equal(t, want, count(`SELECT COUNT(*) FROM iam_group_members gm
				JOIN iam_groups g ON g.id = gm.group_id WHERE g.tenant_id = $1`, id))
		}
	})

	t.Run("state", func(t *testing.T) {
		exec(`INSERT INTO iam_organizations (id, slug, name, root_user_id, created_at, updated_at)
		      VALUES ('o1', 'o1', 'o1', 9, now(), now())`)
		newTenant("state", map[uint]string{1: entity.RoleTenantOwner, 2: entity.RoleTenantViewer})
		exec(`UPDATE tenants SET org_id = 'o1' WHERE id = 'state'`)
		var got entity.MembershipState
		stop := entity.ErrLastOwner
		require.ErrorIs(t, repo.Change(ctx, "state", 2,
			func(state entity.MembershipState) (entity.MembershipChange, error) {
				got = state
				return entity.MembershipChange{}, stop
			}), stop)
		require.Equal(t, uint(9), got.RootUserID)
		require.Equal(t, 1, got.OtherOwners)
		require.Equal(t, entity.RoleTenantViewer, got.Current.RoleName)
		require.ErrorIs(t, repo.Change(ctx, "missing", 2, removal(2, "x")), entity.ErrTenantNotFound)

		ids, err := repo.ListUserIDsByTenant(ctx, "state")
		require.NoError(t, err)
		require.Equal(t, []uint{1, 2}, ids)
		exec(`INSERT INTO iam_organization_memberships (org_id, user_id, role_id, status, created_at, updated_at)
		      SELECT 'o1', 4, id, 'active', now(), now() FROM iam_roles ORDER BY id LIMIT 1`)
		orgIDs, err := NewOrganizationRepository(repoParams{DB: db}).ListMemberUserIDs(ctx, "o1")
		require.NoError(t, err)
		require.Equal(t, []uint{4, 9}, orgIDs)
		page, err := repo.ListPageByTenant(ctx, "state", collection.Query{Filters: []collection.Filter{
			{Field: "userId", Operator: collection.FilterIn, Values: []string{"2", "77"}},
		}})
		require.NoError(t, err)
		require.Equal(t, int64(1), page.Total)
		require.Equal(t, uint(2), page.Items[0].UserID)
	})
}
