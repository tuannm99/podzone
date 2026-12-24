DELETE FROM meta_policies
WHERE roles IN ('["store_manager"]', '["operator"]') AND entity = 'pod.order_notes' AND action = 'update';
