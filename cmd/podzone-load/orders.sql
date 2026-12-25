-- $1 is the order that is copied, and $2 how often: one for each five minutes back from it.
INSERT INTO pod.pod_orders
SELECT (jsonb_populate_record(o, jsonb_build_object('id', md5(o.id || ':' || n)::uuid,
    'requestId', md5(o."requestId" || ':' || n)::uuid, 'customerName', 'Buyer ' || n,
    'created_at', o.created_at - n * interval '5 minutes', 'updated_at', o.updated_at - n * interval '5 minutes'))).*
FROM pod.pod_orders o, generate_series(1, $2::int) n
WHERE o.id = $1::uuid
ON CONFLICT DO NOTHING;

INSERT INTO pod.pod_order_contacts
SELECT (jsonb_populate_record(c, jsonb_build_object('id', md5(c.id || ':' || n)::uuid,
    'orderId', md5(c."orderId" || ':' || n)::uuid))).*
FROM pod.pod_order_contacts c, generate_series(1, $2::int) n
WHERE c."orderId" = $1::uuid
ON CONFLICT DO NOTHING;

INSERT INTO pod.pod_fulfillments
SELECT (jsonb_populate_record(f, jsonb_build_object('id', md5(f.id || ':' || n)::uuid,
    'orderId', md5(f."orderId" || ':' || n)::uuid, 'customerName', 'Buyer ' || n,
    'created_at', f.created_at - n * interval '5 minutes', 'updated_at', f.updated_at - n * interval '5 minutes'))).*
FROM pod.pod_fulfillments f, generate_series(1, $2::int) n
WHERE f."orderId" = $1::uuid
ON CONFLICT DO NOTHING;

INSERT INTO pod.pod_order_lines
SELECT (jsonb_populate_record(l, jsonb_build_object('id', md5(l.id || ':' || n)::uuid,
    'orderId', md5(l."orderId" || ':' || n)::uuid, 'fulfillmentId', md5(l."fulfillmentId" || ':' || n)::uuid))).*
FROM pod.pod_order_lines l, generate_series(1, $2::int) n
WHERE l."orderId" = $1::uuid
ON CONFLICT DO NOTHING;
