//go:build ignore

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/internal/backoffice/migrations"
	"github.com/tuannm99/podzone/pkg/toolkit"
)

type cfg struct {
	TenantID       string
	StoreName      string
	StoreSubdomain string
	SchemaName     string
	BackofficeDB   string
	PGHost         string
	PGPort         string
	PGUser         string
	PGPassword     string
	PGSSLMode      string
}

type activityDetail struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type orderActivity struct {
	Type      string           `json:"type"`
	Actor     string           `json:"actor"`
	Message   string           `json:"message"`
	Details   []activityDetail `json:"details"`
	CreatedAt time.Time        `json:"createdAt"`
}

func main() {
	cfg := loadCfg()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	backofficeDB, err := openPostgres(cfg, cfg.BackofficeDB)
	if err != nil {
		fail("open backoffice db", err)
	}
	defer backofficeDB.Close()

	if err := seedBackoffice(ctx, backofficeDB, cfg); err != nil {
		fail("seed backoffice", err)
	}

	partnerDB, err := openPostgres(cfg, "partner")
	if err != nil {
		fail("open partner db", err)
	}
	defer partnerDB.Close()

	if err := seedPartners(ctx, partnerDB, cfg); err != nil {
		fail("seed partners", err)
	}

	fmt.Printf("Seeded sample POD data for tenant=%s schema=%s\n", cfg.TenantID, cfg.SchemaName)
}

func loadCfg() cfg {
	tenantID := envOr("TENANT_ID", "tenant-dev")
	return cfg{
		TenantID:       tenantID,
		StoreName:      envOr("STORE_NAME", "Demo POD Store"),
		StoreSubdomain: envOr("STORE_SUBDOMAIN", "demo-pod-store"),
		SchemaName:     envOr("SCHEMA_NAME", toolkit.SchemaName("t_", tenantID)),
		BackofficeDB:   envOr("DB_NAME", "podzone_tenants"),
		PGHost:         envOr("PG_HOST", "localhost"),
		PGPort:         envOr("PG_PORT", "5432"),
		PGUser:         envOr("PG_USER", "postgres"),
		PGPassword:     envOr("PG_PASSWORD", "postgres"),
		PGSSLMode:      envOr("PG_SSL_MODE", "disable"),
	}
}

func envOr(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func openPostgres(cfg cfg, dbName string) (*sqlx.DB, error) {
	if dbName != "postgres" {
		if err := ensureDatabase(cfg, dbName); err != nil {
			return nil, err
		}
	}

	dsn := (&url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.PGUser, cfg.PGPassword),
		Host:   fmt.Sprintf("%s:%s", cfg.PGHost, cfg.PGPort),
		Path:   "/" + dbName,
		RawQuery: url.Values{
			"sslmode": []string{cfg.PGSSLMode},
		}.Encode(),
	}).String()

	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func ensureDatabase(cfg cfg, dbName string) error {
	admin, err := openPostgres(cfg, "postgres")
	if err != nil {
		return fmt.Errorf("open postgres admin database: %w", err)
	}
	defer admin.Close()

	var exists bool
	if err := admin.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, dbName).Scan(&exists); err != nil {
		return fmt.Errorf("check database %q: %w", dbName, err)
	}
	if exists {
		return nil
	}
	if _, err := admin.Exec(`CREATE DATABASE ` + quoteIdent(dbName)); err != nil {
		return fmt.Errorf("create database %q: %w", dbName, err)
	}
	return nil
}

func seedBackoffice(ctx context.Context, db *sqlx.DB, cfg cfg) error {
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS %s`, quoteIdent(cfg.SchemaName))); err != nil {
		return err
	}

	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`SET LOCAL search_path TO %s, public`, quoteIdent(cfg.SchemaName))); err != nil {
		return err
	}
	if err := migrations.ApplyTx(ctx, tx); err != nil {
		return err
	}

	now := time.Now().UTC()
	storeID := envOr("STORE_ID", "seed-store-main")
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO stores (id, name, description, owner_id, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			description = EXCLUDED.description,
			owner_id = EXCLUDED.owner_id,
			status = EXCLUDED.status,
			updated_at = EXCLUDED.updated_at
	`, storeID, cfg.StoreName, "Seeded POD operations store", "dev-owner", "active", now.Add(-72*time.Hour), now); err != nil {
		return err
	}

	type variant struct {
		id, sku, color, size string
	}
	type product struct {
		id, title, description, productType, partnerID, baseCost, retailPrice string
		variants                                                              []variant
		createdAt, updatedAt                                                  time.Time
	}
	products := []product{
		{
			id:          "seed-candidate-classic-tee",
			title:       "Classic POD Tee",
			description: "Primary bestseller lane for quick-turn POD samples.",
			productType: "t-shirt",
			partnerID:   "seed-partner-print-a",
			baseCost:    "$12.40",
			retailPrice: "$29.99",
			variants: []variant{
				{id: "seed-variant-tee-black-m", sku: "TEE-CLASSIC-BLK-M", color: "Black", size: "M"},
				{id: "seed-variant-tee-white-l", sku: "TEE-CLASSIC-WHT-L", color: "White", size: "L"},
			},
			createdAt: now.Add(-48 * time.Hour),
			updatedAt: now.Add(-20 * time.Hour),
		},
		{
			id:          "seed-candidate-heavy-hoodie",
			title:       "Heavy Hoodie",
			description: "Higher order value, for settlement testing.",
			productType: "hoodie",
			partnerID:   "seed-partner-rapid-fulfillment",
			baseCost:    "$24.10",
			retailPrice: "$54.00",
			variants: []variant{
				{id: "seed-variant-hoodie-ash-xl", sku: "HOOD-HEAVY-ASH-XL", color: "Ash", size: "XL"},
			},
			createdAt: now.Add(-36 * time.Hour),
			updatedAt: now.Add(-12 * time.Hour),
		},
	}
	productByID := make(map[string]product, len(products))
	for _, item := range products {
		productByID[item.id] = item
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO products (
				id, store_id, title, description, product_type, preferred_partner_id, currency, status, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, 'USD', 'active', $7, $8)
			ON CONFLICT (id) DO UPDATE SET
				store_id = EXCLUDED.store_id,
				version = products.version + 1,
				title = EXCLUDED.title,
				description = EXCLUDED.description,
				product_type = EXCLUDED.product_type,
				preferred_partner_id = EXCLUDED.preferred_partner_id,
				currency = EXCLUDED.currency,
				status = EXCLUDED.status,
				updated_at = EXCLUDED.updated_at
		`, item.id, storeID, item.title, item.description, item.productType, item.partnerID,
			item.createdAt, item.updatedAt); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM product_variants WHERE product_id = $1`, item.id); err != nil {
			return err
		}
		for position, v := range item.variants {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO product_variants (
					id, store_id, product_id, position, sku, color, size, base_cost_amount, retail_price_amount, status
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'active')
			`, v.id, storeID, item.id, position, v.sku, v.color, v.size,
				cents(item.baseCost), cents(item.retailPrice)); err != nil {
				return err
			}
		}
	}

	type order struct {
		id, productID, productTitle, partner, total, customerName, status, exceptionType, exceptionStatus string
		quantity                                                                                          int
		timelineJSON                                                                                      string
		shipmentStatus, shipmentCarrier, shipmentTrackingNumber, shipmentTrackingURL, shipmentNotes       string
		operatorAssignee, baseCostSnapshot, fulfillmentCost, shippingCost, issueCost, issueResolution     string
		issueNotes, realizedMargin, settlementStatus, settlementNotes                                     string
		shipmentSlaDueAt, issueSlaDueAt, shippedAt, deliveredAt                                           *time.Time
		createdAt, updatedAt                                                                              time.Time
		activities                                                                                        []orderActivity
	}
	order1ShipmentSLA := now.Add(-4 * time.Hour)
	order2IssueSLA := now.Add(-2 * time.Hour)
	order3ShipmentSLA := now.Add(6 * time.Hour)
	order3ShippedAt := now.Add(-8 * time.Hour)
	order4IssueSLA := now.Add(-10 * time.Hour)
	order4ShippedAt := now.Add(-30 * time.Hour)
	order5ShippedAt := now.Add(-50 * time.Hour)
	order5DeliveredAt := now.Add(-20 * time.Hour)
	orders := []order{
		{
			id:               "seed-order-001",
			productID:        "seed-candidate-classic-tee",
			productTitle:     "Classic POD Tee",
			partner:          "Print Partner A",
			quantity:         1,
			total:            "$29.99",
			customerName:     "Ava Martinez",
			status:           "queued",
			timelineJSON:     `["Order imported from Etsy","Artwork approved","Waiting label handoff"]`,
			exceptionType:    "",
			exceptionStatus:  "",
			shipmentStatus:   "awaiting_label",
			shipmentCarrier:  "",
			shipmentNotes:    "Label queue waiting on morning pickup batch.",
			operatorAssignee: "unassigned",
			shipmentSlaDueAt: &order1ShipmentSLA,
			baseCostSnapshot: "$12.40",
			fulfillmentCost:  "$0.00",
			shippingCost:     "$0.00",
			issueCost:        "$0.00",
			issueResolution:  "monitor",
			issueNotes:       "",
			realizedMargin:   "$17.59",
			settlementStatus: "pending",
			settlementNotes:  "Awaiting carrier label cost.",
			createdAt:        now.Add(-10 * time.Hour),
			updatedAt:        now.Add(-90 * time.Minute),
			activities: []orderActivity{
				{
					Type:      "system",
					Actor:     "system",
					Message:   "Seeded queued order for SLA testing",
					CreatedAt: now.Add(-10 * time.Hour),
				},
				{
					Type:      "shipment_note",
					Actor:     "user:ops.seed",
					Message:   "Queued for label creation",
					Details:   []activityDetail{{Key: "shipment_status", Value: "awaiting_label"}},
					CreatedAt: now.Add(-2 * time.Hour),
				},
				{
					Type:      "settlement_note",
					Actor:     "user:finance.seed",
					Message:   "Settlement still pending shipping rate",
					Details:   []activityDetail{{Key: "settlement_status", Value: "pending"}},
					CreatedAt: now.Add(-90 * time.Minute),
				},
			},
		},
		{
			id:                     "seed-order-002",
			productID:              "seed-candidate-heavy-hoodie",
			productTitle:           "Heavy Hoodie",
			partner:                "Rapid Fulfillment",
			quantity:               2,
			total:                  "$108.00",
			customerName:           "Mia Carter",
			status:                 "in_production",
			timelineJSON:           `["Order routed to partner","QC exception opened","Reprint approved"]`,
			exceptionType:          "reprint_request",
			exceptionStatus:        "open",
			shipmentStatus:         "label_ready",
			shipmentCarrier:        "UPS",
			shipmentTrackingNumber: "1Z999SEED002",
			shipmentTrackingURL:    "https://tracking.example.com/1Z999SEED002",
			shipmentNotes:          "Label prepared while reprint unit clears final QC.",
			operatorAssignee:       "ops.linh",
			issueSlaDueAt:          &order2IssueSLA,
			baseCostSnapshot:       "$48.20",
			fulfillmentCost:        "$52.00",
			shippingCost:           "$12.00",
			issueCost:              "$26.00",
			issueResolution:        "reprint",
			issueNotes:             "Front print density failed first pass.",
			realizedMargin:         "$18.00",
			settlementStatus:       "disputed",
			settlementNotes:        "Reprint surcharge under review with partner.",
			createdAt:              now.Add(-28 * time.Hour),
			updatedAt:              now.Add(-75 * time.Minute),
			activities: []orderActivity{
				{
					Type:      "system",
					Actor:     "system",
					Message:   "Seeded production order with exception",
					CreatedAt: now.Add(-28 * time.Hour),
				},
				{
					Type:    "issue_note",
					Actor:   "user:ops.linh",
					Message: "Reprint approved after QC failure",
					Details: []activityDetail{
						{Key: "issue_resolution", Value: "reprint"},
						{Key: "issue_cost", Value: "$26.00"},
					},
					CreatedAt: now.Add(-3 * time.Hour),
				},
				{
					Type:      "settlement_note",
					Actor:     "user:finance.seed",
					Message:   "Partner surcharge disputed",
					Details:   []activityDetail{{Key: "settlement_status", Value: "disputed"}},
					CreatedAt: now.Add(-75 * time.Minute),
				},
			},
		},
		{
			id:                     "seed-order-003",
			productID:              "seed-candidate-classic-tee",
			productTitle:           "Classic POD Tee",
			partner:                "Print Partner A",
			quantity:               2,
			total:                  "$59.98",
			customerName:           "Noah Kim",
			status:                 "shipped",
			timelineJSON:           `["Order packed","Carrier handoff complete","In transit to customer"]`,
			exceptionType:          "",
			exceptionStatus:        "",
			shipmentStatus:         "in_transit",
			shipmentCarrier:        "USPS",
			shipmentTrackingNumber: "9400SEED003",
			shipmentTrackingURL:    "https://tracking.example.com/9400SEED003",
			shipmentNotes:          "Tracking updated from carrier scan.",
			operatorAssignee:       "ops.pack",
			shipmentSlaDueAt:       &order3ShipmentSLA,
			baseCostSnapshot:       "$24.80",
			fulfillmentCost:        "$24.80",
			shippingCost:           "$7.20",
			issueCost:              "$0.00",
			issueResolution:        "monitor",
			issueNotes:             "",
			realizedMargin:         "$27.98",
			settlementStatus:       "reconciled",
			settlementNotes:        "Carrier cost posted cleanly.",
			shippedAt:              &order3ShippedAt,
			createdAt:              now.Add(-22 * time.Hour),
			updatedAt:              now.Add(-4 * time.Hour),
			activities: []orderActivity{
				{
					Type:      "system",
					Actor:     "system",
					Message:   "Seeded in-transit order",
					CreatedAt: now.Add(-22 * time.Hour),
				},
				{
					Type:    "shipment_note",
					Actor:   "user:ops.pack",
					Message: "Handed off to USPS",
					Details: []activityDetail{
						{Key: "shipment_status", Value: "in_transit"},
						{Key: "carrier", Value: "USPS"},
					},
					CreatedAt: now.Add(-8 * time.Hour),
				},
				{
					Type:      "settlement_note",
					Actor:     "user:finance.seed",
					Message:   "Settlement reconciled",
					Details:   []activityDetail{{Key: "settlement_status", Value: "reconciled"}},
					CreatedAt: now.Add(-4 * time.Hour),
				},
			},
		},
		{
			id:                     "seed-order-004",
			productID:              "seed-candidate-heavy-hoodie",
			productTitle:           "Heavy Hoodie",
			partner:                "Rapid Fulfillment",
			quantity:               1,
			total:                  "$54.00",
			customerName:           "Elena Rossi",
			status:                 "shipped",
			timelineJSON:           `["Order shipped","Carrier exception detected","Claims follow-up opened"]`,
			exceptionType:          "carrier_delay",
			exceptionStatus:        "escalated",
			shipmentStatus:         "delivery_issue",
			shipmentCarrier:        "DHL eCommerce",
			shipmentTrackingNumber: "DHLSEED004",
			shipmentTrackingURL:    "https://tracking.example.com/DHLSEED004",
			shipmentNotes:          "Carrier reports delay at regional hub.",
			operatorAssignee:       "ops.claims",
			issueSlaDueAt:          &order4IssueSLA,
			baseCostSnapshot:       "$24.10",
			fulfillmentCost:        "$24.10",
			shippingCost:           "$8.40",
			issueCost:              "$8.50",
			issueResolution:        "carrier_claim",
			issueNotes:             "Claim packet prepared for late delivery rebate.",
			realizedMargin:         "$13.00",
			settlementStatus:       "disputed",
			settlementNotes:        "Hold payout until carrier claim resolves.",
			shippedAt:              &order4ShippedAt,
			createdAt:              now.Add(-44 * time.Hour),
			updatedAt:              now.Add(-40 * time.Minute),
			activities: []orderActivity{
				{
					Type:      "system",
					Actor:     "system",
					Message:   "Seeded delivery issue order",
					CreatedAt: now.Add(-44 * time.Hour),
				},
				{
					Type:    "shipment_note",
					Actor:   "user:ops.claims",
					Message: "Carrier marked shipment delayed",
					Details: []activityDetail{
						{Key: "shipment_status", Value: "delivery_issue"},
						{Key: "carrier", Value: "DHL eCommerce"},
					},
					CreatedAt: now.Add(-6 * time.Hour),
				},
				{
					Type:    "issue_note",
					Actor:   "user:ops.claims",
					Message: "Carrier claim opened",
					Details: []activityDetail{
						{Key: "issue_resolution", Value: "carrier_claim"},
						{Key: "issue_cost", Value: "$8.50"},
					},
					CreatedAt: now.Add(-40 * time.Minute),
				},
			},
		},
		{
			id:                     "seed-order-005",
			productID:              "seed-candidate-classic-tee",
			productTitle:           "Classic POD Tee",
			partner:                "Print Partner A",
			quantity:               1,
			total:                  "$29.99",
			customerName:           "Jordan Lee",
			status:                 "shipped",
			timelineJSON:           `["Order shipped","Delivered","Settlement paid"]`,
			exceptionType:          "",
			exceptionStatus:        "resolved",
			shipmentStatus:         "delivered",
			shipmentCarrier:        "USPS",
			shipmentTrackingNumber: "9400SEED005",
			shipmentTrackingURL:    "https://tracking.example.com/9400SEED005",
			shipmentNotes:          "Delivered with no incident.",
			operatorAssignee:       "ops.pack",
			baseCostSnapshot:       "$12.40",
			fulfillmentCost:        "$12.40",
			shippingCost:           "$4.20",
			issueCost:              "$0.00",
			issueResolution:        "monitor",
			issueNotes:             "",
			realizedMargin:         "$13.39",
			settlementStatus:       "paid",
			settlementNotes:        "Closed and paid.",
			shippedAt:              &order5ShippedAt,
			deliveredAt:            &order5DeliveredAt,
			createdAt:              now.Add(-60 * time.Hour),
			updatedAt:              now.Add(-18 * time.Hour),
			activities: []orderActivity{
				{
					Type:      "system",
					Actor:     "system",
					Message:   "Seeded delivered order",
					CreatedAt: now.Add(-60 * time.Hour),
				},
				{
					Type:      "shipment_note",
					Actor:     "user:ops.pack",
					Message:   "Delivered successfully",
					Details:   []activityDetail{{Key: "shipment_status", Value: "delivered"}},
					CreatedAt: now.Add(-20 * time.Hour),
				},
				{
					Type:      "settlement_note",
					Actor:     "user:finance.seed",
					Message:   "Settlement paid out",
					Details:   []activityDetail{{Key: "settlement_status", Value: "paid"}},
					CreatedAt: now.Add(-18 * time.Hour),
				},
			},
		},
	}

	orderIDs := make([]string, 0, len(orders))
	for _, item := range orders {
		orderIDs = append(orderIDs, item.id)
	}
	if err := deleteActivities(ctx, tx, orderIDs); err != nil {
		return err
	}

	for _, item := range orders {
		sold := productByID[item.productID]
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO customer_orders (
				id, store_id, customer_name, customer_email, address_line1, city, region, postal_code, country,
				currency, created_at, updated_at
			) VALUES ($1, $2, $3, $4, '1 Sample Street', 'Austin', 'TX', '78701', 'US', 'USD', $5, $6)
			ON CONFLICT (id) DO UPDATE SET
				store_id = EXCLUDED.store_id,
				customer_name = EXCLUDED.customer_name,
				customer_email = EXCLUDED.customer_email,
				address_line1 = EXCLUDED.address_line1,
				city = EXCLUDED.city,
				region = EXCLUDED.region,
				postal_code = EXCLUDED.postal_code,
				country = EXCLUDED.country,
				updated_at = EXCLUDED.updated_at
		`, item.id, storeID, item.customerName, item.id+"@example.com", item.createdAt, item.updatedAt); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO routed_orders (
				id, store_id, customer_order_id, partner_id, product_title,
				partner, quantity, total_amount, customer_name, status,
				timeline_json, exception_type, exception_status, shipment_status, shipment_carrier,
				shipment_tracking_number, shipment_tracking_url, shipment_notes, operator_assignee, shipment_sla_due_at,
				issue_sla_due_at, base_cost_amount, fulfillment_cost_amount, shipping_cost_amount, issue_cost_amount,
				issue_resolution, issue_notes, realized_margin_amount, settlement_status, settlement_notes,
				shipped_at, delivered_at, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
				$11, $12, $13, $14, $15, $16, $17, $18, $19, $20,
				$21, $22, $23, $24, $25, $26, $27, $28, $29, $30,
				$31, $32, $33, $34
			)
			ON CONFLICT (id) DO UPDATE SET
				aggregate_version = routed_orders.aggregate_version + 1,
				store_id = EXCLUDED.store_id,
				customer_order_id = EXCLUDED.customer_order_id,
				partner_id = EXCLUDED.partner_id,
				product_title = EXCLUDED.product_title,
				partner = EXCLUDED.partner,
				quantity = EXCLUDED.quantity,
				total_amount = EXCLUDED.total_amount,
				customer_name = EXCLUDED.customer_name,
				status = EXCLUDED.status,
				timeline_json = EXCLUDED.timeline_json,
				exception_type = EXCLUDED.exception_type,
				exception_status = EXCLUDED.exception_status,
				shipment_status = EXCLUDED.shipment_status,
				shipment_carrier = EXCLUDED.shipment_carrier,
				shipment_tracking_number = EXCLUDED.shipment_tracking_number,
				shipment_tracking_url = EXCLUDED.shipment_tracking_url,
				shipment_notes = EXCLUDED.shipment_notes,
				operator_assignee = EXCLUDED.operator_assignee,
				shipment_sla_due_at = EXCLUDED.shipment_sla_due_at,
				issue_sla_due_at = EXCLUDED.issue_sla_due_at,
				base_cost_amount = EXCLUDED.base_cost_amount,
				fulfillment_cost_amount = EXCLUDED.fulfillment_cost_amount,
				shipping_cost_amount = EXCLUDED.shipping_cost_amount,
				issue_cost_amount = EXCLUDED.issue_cost_amount,
				issue_resolution = EXCLUDED.issue_resolution,
				issue_notes = EXCLUDED.issue_notes,
				realized_margin_amount = EXCLUDED.realized_margin_amount,
				settlement_status = EXCLUDED.settlement_status,
				settlement_notes = EXCLUDED.settlement_notes,
				shipped_at = EXCLUDED.shipped_at,
				delivered_at = EXCLUDED.delivered_at,
				updated_at = EXCLUDED.updated_at
		`, item.id, storeID, item.id, sold.partnerID, item.productTitle, item.partner, item.quantity,
			cents(item.total), item.customerName, item.status, item.timelineJSON, item.exceptionType,
			item.exceptionStatus, item.shipmentStatus, item.shipmentCarrier, item.shipmentTrackingNumber,
			item.shipmentTrackingURL, item.shipmentNotes, item.operatorAssignee, item.shipmentSlaDueAt,
			item.issueSlaDueAt, cents(item.baseCostSnapshot), cents(item.fulfillmentCost), cents(item.shippingCost),
			cents(item.issueCost), item.issueResolution, item.issueNotes, cents(item.realizedMargin),
			item.settlementStatus, item.settlementNotes, item.shippedAt, item.deliveredAt, item.createdAt,
			item.updatedAt); err != nil {
			return err
		}
		line := sold.variants[0]
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO customer_order_lines (
				id, store_id, order_id, routed_order_id, position, product_id, variant_id, quantity,
				title, product_type, sku, color, size, unit_price_amount, base_cost_amount
			) VALUES ($1, $2, $3, $3, 0, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			ON CONFLICT (id) DO UPDATE SET
				store_id = EXCLUDED.store_id,
				variant_id = EXCLUDED.variant_id,
				quantity = EXCLUDED.quantity,
				title = EXCLUDED.title,
				product_type = EXCLUDED.product_type,
				sku = EXCLUDED.sku,
				color = EXCLUDED.color,
				size = EXCLUDED.size,
				unit_price_amount = EXCLUDED.unit_price_amount,
				base_cost_amount = EXCLUDED.base_cost_amount
		`, item.id+"_line", storeID, item.id, sold.id, line.id, item.quantity, sold.title, sold.productType,
			line.sku, line.color, line.size, cents(sold.retailPrice), cents(sold.baseCost)); err != nil {
			return err
		}
		for _, activity := range item.activities {
			detailsJSON, err := json.Marshal(activity.Details)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO routed_order_activities (
					store_id, order_id, product_title, partner, operator_assignee, activity_type, actor, message,
					details_json, created_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			`, storeID, item.id, item.productTitle, item.partner, item.operatorAssignee, activity.Type, activity.Actor, activity.Message, string(detailsJSON), activity.CreatedAt); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// cents reads an amount of USD such as "$12.40".
func cents(amount string) int64 {
	money, err := shared.ParseMoney(amount, shared.CurrencyUSD)
	if err != nil {
		fail("read amount "+amount, err)
	}
	return *money.MinorUnits()
}

func deleteActivities(ctx context.Context, tx *sqlx.Tx, orderIDs []string) error {
	if len(orderIDs) == 0 {
		return nil
	}
	args := make([]any, 0, len(orderIDs))
	placeholders := make([]string, 0, len(orderIDs))
	for i, id := range orderIDs {
		args = append(args, id)
		placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
	}
	_, err := tx.ExecContext(ctx,
		fmt.Sprintf(`DELETE FROM routed_order_activities WHERE order_id IN (%s)`, strings.Join(placeholders, ", ")),
		args...,
	)
	return err
}

func seedPartners(ctx context.Context, db *sqlx.DB, cfg cfg) error {
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS partners (
			id TEXT PRIMARY KEY,
			tenant_id TEXT NOT NULL,
			code TEXT NOT NULL,
			name TEXT NOT NULL,
			contact_name TEXT NOT NULL DEFAULT '',
			contact_email TEXT NOT NULL DEFAULT '',
			notes TEXT NOT NULL DEFAULT '',
			partner_type TEXT NOT NULL DEFAULT 'print_on_demand',
			status TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL,
			updated_at TIMESTAMPTZ NOT NULL,
			CONSTRAINT uq_partners_tenant_code UNIQUE (tenant_id, code)
		)
	`); err != nil {
		return err
	}

	now := time.Now().UTC()
	type partner struct {
		id, code, name, contactName, contactEmail, notes, partnerType, status string
	}
	partners := []partner{
		{
			id:           "seed-partner-print-a",
			code:         "print-partner-a",
			name:         "Print Partner A",
			contactName:  "Alicia Tran",
			contactEmail: "alicia@printpartnera.dev",
			notes:        "Primary POD printer for apparel fast lane.",
			partnerType:  "print_on_demand",
			status:       "active",
		},
		{
			id:           "seed-partner-rapid-fulfillment",
			code:         "rapid-fulfillment",
			name:         "Rapid Fulfillment",
			contactName:  "Marco Silva",
			contactEmail: "marco@rapidfulfillment.dev",
			notes:        "Escalation partner for premium blanks and reprints.",
			partnerType:  "fulfillment",
			status:       "active",
		},
		{
			id:           "seed-partner-carrier-claims",
			code:         "carrier-claims-desk",
			name:         "Carrier Claims Desk",
			contactName:  "Daria Nguyen",
			contactEmail: "claims@carrierdesk.dev",
			notes:        "Used for delay and refund follow-up examples.",
			partnerType:  "dropship_supplier",
			status:       "active",
		},
	}

	for _, item := range partners {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO partners (
				id, tenant_id, code, name, contact_name, contact_email, notes, partner_type, status, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
			)
			ON CONFLICT (id) DO UPDATE SET
				tenant_id = EXCLUDED.tenant_id,
				code = EXCLUDED.code,
				name = EXCLUDED.name,
				contact_name = EXCLUDED.contact_name,
				contact_email = EXCLUDED.contact_email,
				notes = EXCLUDED.notes,
				partner_type = EXCLUDED.partner_type,
				status = EXCLUDED.status,
				updated_at = EXCLUDED.updated_at
		`, item.id, cfg.TenantID, item.code, item.name, item.contactName, item.contactEmail, item.notes, item.partnerType, item.status, now.Add(-72*time.Hour), now); err != nil {
			return err
		}
	}
	return nil
}

func quoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func fail(step string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", step, err)
	os.Exit(1)
}
