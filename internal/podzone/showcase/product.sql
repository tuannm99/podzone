-- $1 the address, $2 the id of the product
SELECT jsonb_build_object(
    'store', jsonb_build_object('id', s.id, 'name', s.name, 'shippingPrices', s."shippingPrices"),
    'product', (
        SELECT jsonb_build_object(
            'id', p.id, 'title', p.title, 'description', coalesce(p.description, ''),
            'productType', p."productType", 'currency', p.currency,
            'variants', (
                SELECT jsonb_agg(jsonb_build_object('id', v.id, 'color', coalesce(v.color, ''),
                    'size', coalesce(v.size, ''), 'price', v."retailPrice") ORDER BY v.sku COLLATE "C")
                FROM pod.pod_variants v
                WHERE v."productId" = p.id AND v.status = 'active' AND NOT v.deleted
            ),
            'designs', (
                SELECT jsonb_agg(jsonb_build_object('templateId', r."templateId", 'photos', (
                    SELECT jsonb_agg(jsonb_build_object('view', i.view, 'color', i.color, 'hash', i.hash)
                        ORDER BY i.created_at DESC, i.id)
                    FROM pod.pod_images i
                    WHERE i."revisionId" = r.id AND i.kind = 'mockup' AND i.status = 'done' AND NOT i.deleted
                )))
                FROM pod.pod_revisions r
                WHERE r."productId" = p.id AND r.status = 'approved' AND NOT r.deleted
            )
        )
        FROM pod.pod_products p
        WHERE p.id = $2 AND p."storeId" = s.id AND p.status = 'active' AND NOT p.deleted
    )
)
FROM pod.pod_stores s
WHERE s."shopAddress" = $1 AND s.status = 'active' AND NOT s.deleted
