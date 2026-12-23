-- Products with variants, orders with lines, and amounts as numbers. See
-- docs/09-pzep/PZEP-0025-product-and-order-model.md. The tables product_setup_*
-- and the text columns replaced here stay, unused, for a rollback.

-- Amount text to cents of USD, NULL for text that is not an amount. Dropped at the
-- end. shared.ParseMoney reads the same forms.
CREATE FUNCTION pzep0025_cents(raw TEXT) RETURNS BIGINT LANGUAGE sql IMMUTABLE AS $fn$
	SELECT CASE WHEN amount ~ '^(-?\$?|\$-)(\d{1,10}|\d{1,3}(,\d{3}){1,2})(\.\d{1,2})?$' THEN
		(CASE WHEN amount LIKE '%-%' THEN -1 ELSE 1 END
			* regexp_replace(amount, '[^0-9.]', '', 'g')::numeric * 100)::bigint
	END
	FROM (
		SELECT btrim(regexp_replace(upper(btrim(raw)), '^USD|USD$', '', 'g')) AS amount
	) AS cleaned
$fn$;

CREATE FUNCTION pzep0025_product_type(title TEXT) RETURNS TEXT LANGUAGE sql IMMUTABLE AS $fn$
	SELECT CASE
		WHEN title ILIKE '%hoodie%' THEN 'hoodie'
		WHEN title ILIKE '%poster%' THEN 'poster'
		WHEN title ILIKE '%tote%' THEN 'tote'
		WHEN title ILIKE '%tee%' OR title ILIKE '%shirt%' THEN 't-shirt'
		ELSE ''
	END
$fn$;

CREATE TABLE products (
	id TEXT PRIMARY KEY,
	store_id TEXT NOT NULL,
	version BIGINT NOT NULL DEFAULT 1,
	title TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	product_type TEXT NOT NULL DEFAULT '',
	preferred_partner_id TEXT NULL,
	currency TEXT NOT NULL,
	status TEXT NOT NULL CHECK (status IN ('draft', 'active', 'archived')),
	created_at TIMESTAMPTZ NOT NULL,
	updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_products_store_id ON products (store_id, created_at DESC);

CREATE TABLE product_variants (
	id TEXT PRIMARY KEY,
	store_id TEXT NOT NULL,
	product_id TEXT NOT NULL REFERENCES products (id),
	position INTEGER NOT NULL,
	sku TEXT NOT NULL,
	color TEXT NOT NULL DEFAULT '',
	size TEXT NOT NULL DEFAULT '',
	base_cost_amount BIGINT NULL,
	retail_price_amount BIGINT NULL,
	status TEXT NOT NULL CHECK (status IN ('active', 'archived'))
);

DO $$
BEGIN
	-- Some old schemas never got the product setup tables, as in 0015.
	IF to_regclass('product_setup_drafts') IS NOT NULL AND to_regclass('product_setup_candidates') IS NOT NULL THEN
		-- Candidates first, then drafts that were never promoted.
		INSERT INTO products (
			id, store_id, title, description, product_type, currency, status, created_at, updated_at
		)
		SELECT
			c.id,
			c.store_id,
			c.title,
			CASE WHEN c.merchandising_notes = 'No extra merchandising notes yet.' THEN '' ELSE c.merchandising_notes END,
			pzep0025_product_type(c.title),
			'USD',
			CASE
				WHEN c.status = 'archived' THEN 'archived'
				WHEN pzep0025_cents(c.retail_price) >= 0 THEN 'active'
				ELSE 'draft'
			END,
			COALESCE(d.created_at, c.updated_at),
			c.updated_at
		FROM product_setup_candidates c
		LEFT JOIN product_setup_drafts d ON d.id = c.draft_id;

		INSERT INTO products (
			id, store_id, title, description, product_type, currency, status, created_at, updated_at
		)
		SELECT d.id, d.store_id, d.name, d.notes, pzep0025_product_type(d.name), 'USD', 'draft', d.created_at, d.updated_at
		FROM product_setup_drafts d
		WHERE NOT EXISTS (SELECT 1 FROM product_setup_candidates c WHERE c.draft_id = d.id);

		-- Every candidate had one variant. A SKU used twice in a store gets a number.
		INSERT INTO product_variants (
			id, store_id, product_id, position, sku, color, size, base_cost_amount, retail_price_amount, status
		)
		SELECT
			source.product_id || '_variant',
			source.store_id,
			source.product_id,
			0,
			source.sku || CASE WHEN source.repeat > 1 THEN '-' || source.product_id ELSE '' END,
			source.color,
			source.size,
			CASE WHEN source.base_cost >= 0 THEN source.base_cost END,
			CASE WHEN source.retail_price >= 0 THEN source.retail_price END,
			'active'
		FROM (
			SELECT
				listed.*,
				ROW_NUMBER() OVER (PARTITION BY listed.store_id, lower(listed.sku) ORDER BY listed.product_id) AS repeat
			FROM (
				SELECT
					c.id AS product_id,
					c.store_id,
					COALESCE(NULLIF(btrim(c.sku), ''), 'SKU-' || c.id) AS sku,
					COALESCE(c.variants_json::jsonb -> 0 ->> 'color', '') AS color,
					COALESCE(c.variants_json::jsonb -> 0 ->> 'size', '') AS size,
					pzep0025_cents(c.base_cost) AS base_cost,
					pzep0025_cents(c.retail_price) AS retail_price
				FROM product_setup_candidates c
				UNION ALL
				SELECT
					d.id,
					d.store_id,
					'SKU-' || d.id,
					'',
					'',
					pzep0025_cents(d.base_cost),
					pzep0025_cents(d.retail_price)
				FROM product_setup_drafts d
				WHERE NOT EXISTS (SELECT 1 FROM product_setup_candidates c WHERE c.draft_id = d.id)
			) AS listed
		) AS source;
	END IF;
END $$;

CREATE UNIQUE INDEX uq_product_variants_store_sku ON product_variants (store_id, lower(sku));
CREATE UNIQUE INDEX uq_product_variants_options ON product_variants (product_id, lower(color), lower(size));

-- Orders. New rows no longer fill the old columns, so those get a default.
ALTER TABLE customer_orders
	ALTER COLUMN candidate_id SET DEFAULT '',
	ALTER COLUMN product_title SET DEFAULT '',
	ALTER COLUMN quantity SET DEFAULT 0,
	ALTER COLUMN total SET DEFAULT '',
	ALTER COLUMN status SET DEFAULT '',
	ADD COLUMN request_id TEXT NULL,
	ADD COLUMN customer_email TEXT NULL,
	ADD COLUMN customer_phone TEXT NULL,
	ADD COLUMN address_line1 TEXT NULL,
	ADD COLUMN address_line2 TEXT NULL,
	ADD COLUMN city TEXT NULL,
	ADD COLUMN region TEXT NULL,
	ADD COLUMN postal_code TEXT NULL,
	ADD COLUMN country TEXT NULL,
	ADD COLUMN currency TEXT NOT NULL DEFAULT 'USD',
	ADD COLUMN shipping_charged_amount BIGINT NOT NULL DEFAULT 0,
	ADD COLUMN discount_amount BIGINT NOT NULL DEFAULT 0,
	ADD COLUMN tax_amount BIGINT NOT NULL DEFAULT 0;

CREATE UNIQUE INDEX uq_customer_orders_request_id
	ON customer_orders (store_id, request_id)
	WHERE request_id IS NOT NULL;

ALTER TABLE routed_orders
	ALTER COLUMN candidate_id SET DEFAULT '',
	ALTER COLUMN total SET DEFAULT '',
	ADD COLUMN customer_order_id TEXT NULL REFERENCES customer_orders (id),
	ADD COLUMN partner_id TEXT NULL,
	ADD COLUMN aggregate_version BIGINT NOT NULL DEFAULT 0,
	ADD COLUMN currency TEXT NOT NULL DEFAULT 'USD',
	ADD COLUMN total_amount BIGINT NULL,
	ADD COLUMN base_cost_amount BIGINT NULL,
	ADD COLUMN fulfillment_cost_amount BIGINT NULL,
	ADD COLUMN shipping_cost_amount BIGINT NULL,
	ADD COLUMN issue_cost_amount BIGINT NULL,
	ADD COLUMN realized_margin_amount BIGINT NULL;

-- 0017 already copied every order into customer_orders under the same id.
UPDATE routed_orders ro
SET
	customer_order_id = co.id,
	aggregate_version = co.aggregate_version,
	total_amount = pzep0025_cents(ro.total),
	base_cost_amount = pzep0025_cents(ro.base_cost_snapshot),
	fulfillment_cost_amount = pzep0025_cents(ro.fulfillment_cost),
	shipping_cost_amount = pzep0025_cents(ro.shipping_cost),
	issue_cost_amount = pzep0025_cents(ro.issue_cost),
	realized_margin_amount = pzep0025_cents(ro.realized_margin)
FROM customer_orders co
WHERE co.id = ro.id;

CREATE INDEX idx_routed_orders_customer_order_id ON routed_orders (customer_order_id);

CREATE TABLE customer_order_lines (
	id TEXT PRIMARY KEY,
	store_id TEXT NOT NULL,
	order_id TEXT NOT NULL REFERENCES customer_orders (id),
	routed_order_id TEXT NOT NULL REFERENCES routed_orders (id),
	position INTEGER NOT NULL,
	product_id TEXT NOT NULL,
	variant_id TEXT NOT NULL,
	quantity INTEGER NOT NULL CHECK (quantity > 0),
	title TEXT NOT NULL,
	product_type TEXT NOT NULL DEFAULT '',
	sku TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '',
	size TEXT NOT NULL DEFAULT '',
	unit_price_amount BIGINT NULL,
	base_cost_amount BIGINT NULL,
	discount_amount BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX idx_customer_order_lines_order_id ON customer_order_lines (order_id, position);
CREATE INDEX idx_customer_order_lines_routed_order_id ON customer_order_lines (routed_order_id, position);
CREATE INDEX idx_customer_order_lines_variant_id ON customer_order_lines (variant_id);

INSERT INTO customer_order_lines (
	id, store_id, order_id, routed_order_id, position, product_id, variant_id, quantity,
	title, product_type, sku, color, size, unit_price_amount, base_cost_amount
)
SELECT
	ro.id || '_line',
	ro.store_id,
	ro.id,
	ro.id,
	0,
	ro.candidate_id,
	COALESCE(v.id, ''),
	GREATEST(ro.quantity, 1),
	ro.product_title,
	COALESCE(
		(
			SELECT detail ->> 'value'
			FROM routed_order_activities activity
			CROSS JOIN LATERAL jsonb_array_elements(activity.details_json::jsonb) AS detail
			WHERE activity.order_id = ro.id
				AND detail ->> 'key' = 'product_type'
				AND detail ->> 'value' <> ''
			ORDER BY activity.id
			LIMIT 1
		),
		pzep0025_product_type(ro.product_title)
	),
	COALESCE(v.sku, ''),
	COALESCE(v.color, ''),
	COALESCE(v.size, ''),
	-- The total was always the price of one times the quantity.
	CASE WHEN ro.total_amount % GREATEST(ro.quantity, 1) = 0
		THEN ro.total_amount / GREATEST(ro.quantity, 1) END,
	CASE WHEN ro.base_cost_amount % GREATEST(ro.quantity, 1) = 0
		THEN ro.base_cost_amount / GREATEST(ro.quantity, 1) END
FROM routed_orders ro
LEFT JOIN product_variants v ON v.product_id = ro.candidate_id
WHERE ro.customer_order_id IS NOT NULL;

DROP FUNCTION pzep0025_cents(TEXT);
DROP FUNCTION pzep0025_product_type(TEXT);
