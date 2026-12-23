-- The blank products that designs are printed on. They are the same for all workspaces: only the database of
-- the service has rows here, written by `podzone import-templates`. A row never changes.
CREATE TABLE pod.mockup_templates (
    id uuid PRIMARY KEY,
    key text NOT NULL,
    version integer NOT NULL,
    content jsonb NOT NULL,
    -- The hash of the folder that it was made from.
    source text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (key, version)
);

-- What the roles may do with designs, see internal/podzone/roles.
INSERT INTO meta_policies (entity, action, roles) VALUES
    ('pod.pictures', 'read', '["store_manager"]'),
    ('pod.pictures', 'read', '["designer"]'),
    ('pod.pictures', 'read', '["operator"]'),
    ('pod.pictures', 'read', '["viewer"]'),
    ('pod.pictures', 'create', '["store_manager"]'),
    ('pod.pictures', 'update', '["store_manager"]'),
    ('pod.pictures', 'create', '["designer"]'),
    ('pod.pictures', 'update', '["designer"]'),
    ('pod.designs', 'read', '["store_manager"]'),
    ('pod.designs', 'read', '["designer"]'),
    ('pod.designs', 'read', '["operator"]'),
    ('pod.designs', 'read', '["viewer"]'),
    ('pod.designs', 'create', '["store_manager"]'),
    ('pod.designs', 'update', '["store_manager"]'),
    ('pod.designs', 'create', '["designer"]'),
    ('pod.designs', 'update', '["designer"]'),
    ('pod.revisions', 'read', '["store_manager"]'),
    ('pod.revisions', 'read', '["designer"]'),
    ('pod.revisions', 'read', '["operator"]'),
    ('pod.revisions', 'read', '["viewer"]'),
    ('pod.revisions', 'create', '["store_manager"]'),
    ('pod.revisions', 'update', '["store_manager"]'),
    ('pod.revisions', 'create', '["designer"]'),
    ('pod.revisions', 'update', '["designer"]'),
    ('pod.images', 'read', '["store_manager"]'),
    ('pod.images', 'read', '["designer"]'),
    ('pod.images', 'read', '["operator"]'),
    ('pod.images', 'read', '["viewer"]'),
    ('pod.images', 'create', '["store_manager"]'),
    ('pod.images', 'update', '["store_manager"]'),
    ('pod.images', 'create', '["designer"]'),
    ('pod.images', 'update', '["designer"]');
