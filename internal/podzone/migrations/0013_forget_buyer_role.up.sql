-- Removing a buyer empties the notes of the order. Any other change of a note is refused by internal/podzone/guard.
INSERT INTO meta_policies (entity, action, roles) VALUES
    ('pod.order_notes', 'update', '["operator"]'),
    ('pod.order_notes', 'update', '["store_manager"]');
