-- $1 the address, $2 the pattern of the search or '', $3 how many products, $4 after how many
SELECT jsonb_build_object(
    'store', jsonb_build_object('id', s.id, 'name', s.name, 'description', coalesce(s.description, ''),
        'shippingPrices', s."shippingPrices"),
    'total', (
        SELECT count(*) FROM pod.pod_products p
        WHERE p."storeId" = s.id AND p.status = 'active' AND NOT p.deleted
          AND ($2 = '' OR p.title ILIKE $2 OR p."productType" ILIKE $2)
    ),
    'products', (
        SELECT coalesce(jsonb_agg(jsonb_build_object(
            'id', p.id, 'title', p.title, 'productType', p."productType", 'currency', p.currency,
            'fromPrice', (
                SELECT min(v."retailPrice") FROM pod.pod_variants v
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
        ) ORDER BY p.title, p.id), '[]')
        FROM (
            SELECT p.id, p.title, p."productType", p.currency FROM pod.pod_products p
            WHERE p."storeId" = s.id AND p.status = 'active' AND NOT p.deleted
              AND ($2 = '' OR p.title ILIKE $2 OR p."productType" ILIKE $2)
            ORDER BY p.title, p.id LIMIT $3 OFFSET $4
        ) p
    )
)
FROM pod.pod_stores s
WHERE s."shopAddress" = $1 AND s.status = 'active' AND NOT s.deleted
