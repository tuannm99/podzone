package migrations

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/pkg/testkit"
)

// PZEP-0025: 0019 turns product drafts, candidates and orders with one product into
// products with variants and orders with lines.
func TestProductsAndOrderLinesKeepExistingData(t *testing.T) {
	if _, ok := os.LookupEnv("XDG_RUNTIME_DIR"); !ok {
		t.Skip("docker-backed integration test requires XDG_RUNTIME_DIR")
	}
	ctx := context.Background()
	tx, err := testkit.PostgresDB(t).BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()

	schema := fmt.Sprintf("t_products_%d", time.Now().UnixNano())
	exec := func(statement string) {
		t.Helper()
		_, err := tx.ExecContext(ctx, statement)
		require.NoError(t, err)
	}
	exec("CREATE SCHEMA " + schema)
	exec("SET LOCAL search_path TO " + schema)
	exec("CREATE TABLE backoffice_schema_migrations (version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ DEFAULT now())")
	entries, err := migrationsFS.ReadDir("sql")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() >= "0019" {
			break
		}
		content, err := migrationsFS.ReadFile("sql/" + entry.Name())
		require.NoError(t, err)
		exec(string(content))
		exec("INSERT INTO backoffice_schema_migrations VALUES ('" + strings.TrimSuffix(entry.Name(), ".sql") + "')")
	}

	exec(`
		INSERT INTO product_setup_drafts
			(id, store_id, name, partner, base_cost, retail_price, status, notes, created_at, updated_at)
		VALUES
			('d1', 's1', 'Vintage Tee', 'A', '$8.00', '$20.00', 'ready', '', '2026-01-01', '2026-01-02'),
			('d2', 's1', 'Old Tee', 'A', '$8.00', '$20.00', 'ready', '', '2026-01-01', '2026-01-02'),
			('d3', 's1', 'Poster', 'A', 'TBD', 'soon', 'ready', '', '2026-01-01', '2026-01-02'),
			('d4', 's1', 'Hoodie idea', 'A', '$15', '$1,045.5', 'draft', 'Warm', '2026-01-01', '2026-01-02'),
			('d5', 's2', 'Vintage Tee', 'A', '$8.00', '$20.00', 'ready', '', '2026-01-01', '2026-01-02')`)
	exec(`
		INSERT INTO product_setup_candidates
			(id, store_id, draft_id, title, sku, partner, base_cost, retail_price, estimated_margin, status,
				channel, variants_json, artwork_checklist_json, merchandising_notes, updated_at)
		VALUES
			('c1', 's1', 'd1', 'Vintage Tee', 'TEE', 'A', '$8.00', '$20.00', '$12.00', 'published_mock', 'shopify',
				'[{"id":"v","label":"Black / M","color":"Black","size":"M","status":"ready"}]', '{}',
				'No extra merchandising notes yet.', '2026-01-03'),
			('c2', 's1', 'd2', 'Old Tee', 'tee', 'A', '$8.00', '$20.00', '$12.00', 'archived', 'shopify', '[]', '{}',
				'Nice', '2026-01-03'),
			('c3', 's1', 'd3', 'Poster', ' ', 'A', 'TBD', 'soon', 'TBD', 'ready', 'shopify', '[]', '{}', '', '2026-01-03'),
			('c5', 's2', 'd5', 'Vintage Tee', 'TEE', 'A', '$8.00', '$20.00', '$12.00', 'ready', 'shopify', '[]', '{}',
				'', '2026-01-03')`)
	exec(`
		INSERT INTO routed_orders
			(id, store_id, candidate_id, product_title, partner, quantity, total, customer_name, status, timeline_json,
				base_cost_snapshot, fulfillment_cost, shipping_cost, issue_cost, realized_margin, created_at, updated_at)
		VALUES
			('o1', 's1', 'c1', 'Vintage Tee', 'A', 2, '$40.00', 'Alex', 'shipped', '[]',
				'$16.00', '$18.00', '$4.00', '$19.00', '$-1.00', '2026-02-01', '2026-02-02'),
			('o2', 's1', 'gone', 'Hoodie', '', 1, 'TBD', 'Sam', 'routing_blocked', '[]',
				'TBD', 'TBD', 'TBD', '$0.00', 'TBD', '2026-02-01', '2026-02-02')`)
	exec(`
		INSERT INTO routed_order_activities
			(store_id, order_id, product_title, activity_type, actor, message, details_json, created_at)
		VALUES
			('s1', 'o1', 'Vintage Tee', 'system', 'system', 'created',
				'[{"key":"product_type","value":"tshirt"},{"key":"ship_region","value":"us"}]', '2026-02-01')`)
	exec(`
		INSERT INTO customer_orders
			(id, aggregate_version, store_id, candidate_id, product_title, quantity, total, customer_name, status,
				created_at, updated_at)
		SELECT id, 5, store_id, candidate_id, product_title, quantity, total, customer_name, status, created_at, updated_at
		FROM routed_orders`)

	require.NoError(t, ApplyTx(ctx, tx))

	rows := func(query string) []string {
		t.Helper()
		var out []string
		require.NoError(t, tx.SelectContext(ctx, &out, query))
		return out
	}
	require.Equal(t, []string{
		"c1|s1|Vintage Tee||t-shirt|active|2026-01-01",
		"c2|s1|Old Tee|Nice|t-shirt|archived|2026-01-01",
		"c3|s1|Poster||poster|draft|2026-01-01",
		"c5|s2|Vintage Tee||t-shirt|active|2026-01-01",
		"d4|s1|Hoodie idea|Warm|hoodie|draft|2026-01-01",
	}, rows(`SELECT concat_ws('|', id, store_id, title, description, product_type, status, created_at::date)
		FROM products ORDER BY id`))
	require.Equal(t, []string{
		"c1|TEE|Black|M|800|2000",
		"c2|tee-c2|||800|2000",
		"c3|SKU-c3|||unknown|unknown",
		"c5|TEE|||800|2000",
		"d4|SKU-d4|||1500|104550",
	}, rows(`SELECT concat_ws('|', product_id, sku, color, size, COALESCE(base_cost_amount::text, 'unknown'),
			COALESCE(retail_price_amount::text, 'unknown'))
		FROM product_variants ORDER BY product_id`))
	require.Equal(t, []string{
		"o1|o1|5|USD|4000|1600|1800|400|1900|-100",
		"o2|o2|5|USD|?|?|?|?|0|?",
	}, rows(`SELECT concat_ws('|', id, customer_order_id, aggregate_version, currency, COALESCE(total_amount::text, '?'),
			COALESCE(base_cost_amount::text, '?'), COALESCE(fulfillment_cost_amount::text, '?'),
			COALESCE(shipping_cost_amount::text, '?'), COALESCE(issue_cost_amount::text, '?'),
			COALESCE(realized_margin_amount::text, '?'))
		FROM routed_orders ORDER BY id`))
	require.Equal(t, []string{
		"o1|o1|c1|c1_variant|2|Vintage Tee|tshirt|TEE|Black|2000|800|0",
		"o2|o2|gone||1|Hoodie|hoodie|||?|?|0",
	}, rows(`SELECT concat_ws('|', order_id, routed_order_id, product_id, variant_id, quantity, title, product_type, sku,
			color, COALESCE(unit_price_amount::text, '?'), COALESCE(base_cost_amount::text, '?'), discount_amount)
		FROM customer_order_lines ORDER BY order_id`))
	require.Equal(t, []string{"2"}, rows(
		`SELECT count(*) FROM customer_orders WHERE country IS NULL AND currency = 'USD'`,
	))
	require.Equal(t, []string{"0"}, rows(`SELECT count(*) FROM pg_proc WHERE proname LIKE 'pzep0025%'`))
}
