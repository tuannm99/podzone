-- What the roles may do with notes, and who may correct the contact of a buyer. See internal/podzone/roles.

INSERT INTO meta_policies (entity, action, roles) VALUES
    ('pod.order_contacts', 'update', '["store_manager"]'),
    ('pod.order_contacts', 'update', '["operator"]'),
    ('pod.order_notes', 'read', '["store_manager"]'),
    ('pod.order_notes', 'create', '["store_manager"]'),
    ('pod.order_notes', 'read', '["operator"]'),
    ('pod.order_notes', 'create', '["operator"]');
