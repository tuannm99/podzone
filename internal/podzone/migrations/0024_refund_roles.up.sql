-- What the roles may do with payments to buyers, see internal/podzone/roles.

INSERT INTO meta_policies (entity, action, roles) VALUES
    ('pod.refunds', 'read', '["store_manager"]'),
    ('pod.refunds', 'create', '["store_manager"]'),
    ('pod.refunds', 'update', '["store_manager"]'),
    ('pod.refunds', 'read', '["operator"]'),
    ('pod.refunds', 'create', '["operator"]'),
    ('pod.refunds', 'update', '["operator"]');

-- Nobody noted whether the orders from before were paid back, so a person has to look.
UPDATE "pod"."pod_orders" SET "refundStatus" = 'owed' WHERE "refund" > 0 AND "refundStatus" IS NULL;
