-- Who may see what buyers want to order, and try again to place it. See internal/podzone/roles.

INSERT INTO meta_policies (entity, action, roles) VALUES
    ('pod.checkouts', 'read', '["store_manager"]'),
    ('pod.checkouts', 'update', '["store_manager"]'),
    ('pod.checkouts', 'read', '["operator"]'),
    ('pod.checkouts', 'update', '["operator"]');
