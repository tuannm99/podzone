-- $1 is the store that is copied, and $2 how often. The id of a copy is that of copyOf.
INSERT INTO pod.pod_stores
SELECT (jsonb_populate_record(s, jsonb_build_object('id', md5(s.id || ':' || n)::uuid, 'name', 'Shop ' || n,
    'shopAddress', s."shopAddress" || '-' || n))).*
FROM pod.pod_stores s, generate_series(1, $2::int) n
WHERE s.id = $1::uuid
ON CONFLICT DO NOTHING;

INSERT INTO pod.pod_products
SELECT (jsonb_populate_record(p, jsonb_build_object('id', md5(p.id || ':' || n)::uuid,
    'storeId', md5(p."storeId" || ':' || n)::uuid))).*
FROM pod.pod_products p, generate_series(1, $2::int) n
WHERE p."storeId" = $1::uuid
ON CONFLICT DO NOTHING;

INSERT INTO pod.pod_variants
SELECT (jsonb_populate_record(v, jsonb_build_object('id', md5(v.id || ':' || n)::uuid,
    'storeId', md5(v."storeId" || ':' || n)::uuid, 'productId', md5(v."productId" || ':' || n)::uuid))).*
FROM pod.pod_variants v, generate_series(1, $2::int) n
WHERE v."storeId" = $1::uuid
ON CONFLICT DO NOTHING;
