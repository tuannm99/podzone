-- How often buyers opened a product, by day (UTC). Package views writes it from Kafka. It is no record of metap: a
-- number that changes all the time needs no history.
CREATE TABLE pod.product_views (
    product_id uuid NOT NULL REFERENCES "pod"."pod_products" (id) ON DELETE CASCADE,
    day date NOT NULL,
    count bigint NOT NULL,
    PRIMARY KEY (product_id, day)
);

-- Up to where this workspace counted each partition of a topic. It changes together with the counts, so a message
-- that comes twice counts once. A topic that is made anew has another id.
CREATE TABLE pod.view_offsets (
    topic_id text NOT NULL,
    partition integer NOT NULL,
    next bigint NOT NULL,
    PRIMARY KEY (topic_id, partition)
);
