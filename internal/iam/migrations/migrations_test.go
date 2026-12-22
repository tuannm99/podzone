package migrations

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/pkg/testkit"
)

// Access is decided from policy statements. A migration that only adds a row to
// iam_role_permissions grants nothing.
func TestRolePermissionsAreInTheRolePolicies(t *testing.T) {
	db := testkit.PostgresDB(t)
	require.NoError(t, Apply(context.Background(), db.DB, "postgres"))

	var missing []string
	require.NoError(t, db.Select(&missing, `
		SELECT r.name || ' ' || p.name
		FROM iam_role_permissions rp
		JOIN iam_roles r ON r.id = rp.role_id
		JOIN iam_permissions p ON p.id = rp.permission_id
		WHERE r.scope IN ('platform', 'tenant')
		  AND NOT EXISTS (
		    SELECT 1
		    FROM iam_role_policy_attachments a
		    JOIN iam_policy_statements s ON s.policy_id = a.policy_id
		    WHERE a.role_id = r.id AND s.effect = 'allow' AND s.action_pattern = p.name
		  )`))
	require.Empty(t, missing)
}
