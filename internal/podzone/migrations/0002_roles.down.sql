DELETE FROM meta_policies
WHERE entity LIKE 'pod.%'
    AND roles IN ('["member"]', '["store_manager"]', '["designer"]', '["operator"]', '["viewer"]');

DELETE FROM meta_role_assignments WHERE role IN ('store_manager', 'designer', 'operator', 'viewer');
DELETE FROM meta_user_roles WHERE role IN ('member', 'store_manager', 'designer', 'operator', 'viewer');
DELETE FROM meta_roles WHERE name IN ('member', 'store_manager', 'designer', 'operator', 'viewer');
