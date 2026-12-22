-- 0024 and 0030 gave these permissions to the platform roles but not to the
-- managed policies, and access is decided from the policies. No platform admin
-- could list or approve store requests.
-- +goose Up
-- +goose StatementBegin
INSERT INTO iam_policy_statements (policy_id, effect, action_pattern, resource_pattern)
SELECT policy.id, 'allow', permission.name, '*'
FROM iam_policies policy
JOIN iam_permissions permission
  ON permission.name IN ('store:approve', 'store:read_all')
WHERE policy.name IN ('managed/platform_owner', 'managed/platform_admin')
  AND NOT EXISTS (
    SELECT 1
    FROM iam_policy_statements statement
    WHERE statement.policy_id = policy.id
      AND statement.effect = 'allow'
      AND statement.action_pattern = permission.name
      AND statement.resource_pattern = '*'
  );
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM iam_policy_statements statement
USING iam_policies policy
WHERE statement.policy_id = policy.id
  AND policy.name IN ('managed/platform_owner', 'managed/platform_admin')
  AND statement.action_pattern IN ('store:approve', 'store:read_all');
-- +goose StatementEnd
