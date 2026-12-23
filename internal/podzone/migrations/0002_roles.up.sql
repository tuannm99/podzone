-- The roles of a workspace and what they may do, see internal/podzone/roles.

INSERT INTO meta_roles (name, label, description) VALUES
    ('member', 'Member', 'Works in the workspace. Reads partners. Has no store of its own.'),
    ('store_manager', 'Store manager', 'Everything in one store.'),
    ('designer', 'Designer', 'Products and designs of one store.'),
    ('operator', 'Operator', 'Orders and shipments of one store.'),
    ('viewer', 'Viewer', 'Reads one store.')
ON CONFLICT (name) DO NOTHING;

INSERT INTO meta_policies (entity, action, roles) VALUES
    ('pod.partners', 'read', '["member"]'),
    ('pod.stores', 'read', '["store_manager"]'),
    ('pod.stores', 'read', '["designer"]'),
    ('pod.stores', 'read', '["operator"]'),
    ('pod.stores', 'read', '["viewer"]'),
    ('pod.stores', 'update', '["store_manager"]'),
    ('pod.stores', 'transition', '["store_manager"]');
