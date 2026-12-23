DELETE FROM meta_policies
WHERE entity IN (
        'pod.products', 'pod.variants', 'pod.orders', 'pod.order_contacts', 'pod.order_lines', 'pod.fulfillments'
    )
    AND roles IN ('["store_manager"]', '["designer"]', '["operator"]', '["viewer"]');
