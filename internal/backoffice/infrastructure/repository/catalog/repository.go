package catalog

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/internal/backoffice/infrastructure/repository/sqlrow"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/pdtenantdb"
	"github.com/tuannm99/podzone/pkg/toolkit"
)

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

const (
	uniqueViolation  = "23505"
	uniqueSKUIndex   = "uq_product_variants_store_sku"
	uniqueOptionsKey = "uq_product_variants_options"
)

type Repository struct {
	mgr pdtenantdb.Manager
}

var _ catalogctx.ProductRepository = (*Repository)(nil)

func New(mgr pdtenantdb.Manager) *Repository {
	return &Repository{mgr: mgr}
}

type productRow struct {
	ID                 string         `db:"id"`
	StoreID            string         `db:"store_id"`
	Version            int64          `db:"version"`
	Title              string         `db:"title"`
	Description        string         `db:"description"`
	ProductType        string         `db:"product_type"`
	PreferredPartnerID sql.NullString `db:"preferred_partner_id"`
	Currency           string         `db:"currency"`
	Status             string         `db:"status"`
	ApprovedDesign     sql.NullString `db:"approved_design_revision_id"`
	CreatedAt          time.Time      `db:"created_at"`
	UpdatedAt          time.Time      `db:"updated_at"`
}

type variantRow struct {
	ID          string `db:"id"`
	ProductID   string `db:"product_id"`
	SKU         string `db:"sku"`
	Color       string `db:"color"`
	Size        string `db:"size"`
	BaseCost    *int64 `db:"base_cost_amount"`
	RetailPrice *int64 `db:"retail_price_amount"`
	Status      string `db:"status"`
}

func (r *Repository) ListPage(
	ctx context.Context,
	storeID string,
	query collection.Query,
) (collection.Page[catalogctx.Product], error) {
	normalized, where, orderBy, err := buildProductCollectionQuery(storeID, query)
	if err != nil {
		return collection.Page[catalogctx.Product]{}, err
	}
	count := psql.Select("COUNT(*)").From("products")
	rows := sqlrow.SelectFrom[productRow](psql, "products")
	for _, predicate := range where {
		count = count.Where(predicate)
		rows = rows.Where(predicate)
	}
	countSQL, countArgs, err := count.ToSql()
	if err != nil {
		return collection.Page[catalogctx.Product]{}, err
	}
	rows = rows.OrderBy(orderBy, "id").
		Limit(uint64(normalized.PageSize)).
		Offset(uint64(normalized.Offset()))

	var total int64
	var products []catalogctx.Product
	if err := r.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		if err := tx.GetContext(ctx, &total, countSQL, countArgs...); err != nil {
			return err
		}
		products, err = loadProducts(ctx, tx, rows)
		return err
	}); err != nil {
		return collection.Page[catalogctx.Product]{}, err
	}
	return collection.NewPage(products, total, normalized), nil
}

func (r *Repository) Get(ctx context.Context, storeID string, id string) (*catalogctx.Product, error) {
	products, err := r.find(ctx, sq.Eq{"store_id": storeID, "id": id})
	if err != nil {
		return nil, err
	}
	if len(products) == 0 {
		return nil, catalogctx.ErrProductNotFound
	}
	return &products[0], nil
}

func (r *Repository) ListByVariantIDs(
	ctx context.Context,
	storeID string,
	variantIDs []string,
) ([]catalogctx.Product, error) {
	return r.find(ctx, sq.And{
		sq.Eq{"store_id": storeID},
		sq.Expr(
			"id IN (SELECT product_id FROM product_variants WHERE store_id = ? AND id = ANY(?))",
			storeID,
			pq.Array(variantIDs),
		),
	})
}

func (r *Repository) find(ctx context.Context, where sq.Sqlizer) ([]catalogctx.Product, error) {
	var products []catalogctx.Product
	err := r.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		var err error
		products, err = loadProducts(ctx, tx, sqlrow.SelectFrom[productRow](psql, "products").Where(where))
		return err
	})
	return products, err
}

func (r *Repository) Create(ctx context.Context, product catalogctx.Product) error {
	return r.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		if err := execBuilder(ctx, tx, psql.
			Insert("products").
			Columns(sqlrow.ColumnsOf[productRow]()...).
			Values(
				product.ID, product.StoreID, product.Version, product.Title, product.Description,
				product.ProductType, nullable(product.PreferredPartnerID), product.Currency, product.Status,
				nullable(product.ApprovedDesignRevisionID),
				product.CreatedAt, product.UpdatedAt,
			)); err != nil {
			return err
		}
		return saveVariants(ctx, tx, product)
	})
}

func (r *Repository) Update(ctx context.Context, product catalogctx.Product) error {
	return r.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		// This also locks the product, so a new order cannot copy it half changed.
		query, args, err := psql.
			Update("products").
			Set("version", product.Version+1).
			Set("title", product.Title).
			Set("description", product.Description).
			Set("product_type", product.ProductType).
			Set("preferred_partner_id", nullable(product.PreferredPartnerID)).
			Set("currency", product.Currency).
			Set("status", product.Status).
			Set("approved_design_revision_id", nullable(product.ApprovedDesignRevisionID)).
			Set("updated_at", product.UpdatedAt).
			Where(sq.Eq{"id": product.ID, "store_id": product.StoreID, "version": product.Version}).
			ToSql()
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		if updated, err := result.RowsAffected(); err != nil {
			return err
		} else if updated == 0 {
			return catalogctx.ErrProductStale
		}
		if err := removeVariants(ctx, tx, product); err != nil {
			return err
		}
		return saveVariants(ctx, tx, product)
	})
}

func removeVariants(ctx context.Context, tx *sqlx.Tx, product catalogctx.Product) error {
	kept := make([]string, 0, len(product.Variants))
	for _, variant := range product.Variants {
		kept = append(kept, variant.ID)
	}
	var ordered bool
	if err := tx.GetContext(ctx, &ordered, `
		SELECT EXISTS (
			SELECT 1
			FROM product_variants v
			JOIN customer_order_lines l ON l.variant_id = v.id
			WHERE v.product_id = $1 AND v.id <> ALL($2)
		)`, product.ID, pq.Array(kept)); err != nil {
		return err
	}
	if ordered {
		return catalogctx.ErrVariantOrdered
	}
	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM product_variants WHERE product_id = $1 AND id <> ALL($2)`,
		product.ID,
		pq.Array(kept),
	); err != nil {
		return err
	}
	// Two variants may swap SKU or options, and unique indexes check row by row.
	_, err := tx.ExecContext(
		ctx,
		`UPDATE product_variants SET sku = 'moving:' || id, color = 'moving:' || id WHERE product_id = $1`,
		product.ID,
	)
	return err
}

func saveVariants(ctx context.Context, tx *sqlx.Tx, product catalogctx.Product) error {
	if len(product.Variants) == 0 {
		return nil
	}
	insert := psql.Insert("product_variants").Columns(
		"id", "store_id", "product_id", "position", "sku", "color", "size",
		"base_cost_amount", "retail_price_amount", "status",
	)
	for position, variant := range product.Variants {
		insert = insert.Values(
			variant.ID, product.StoreID, product.ID, position, variant.SKU, variant.Color, variant.Size,
			variant.BaseCost.MinorUnits(), variant.RetailPrice.MinorUnits(), variant.Status,
		)
	}
	err := execBuilder(ctx, tx, insert.Suffix(`
		ON CONFLICT (id) DO UPDATE SET
			position = EXCLUDED.position,
			sku = EXCLUDED.sku,
			color = EXCLUDED.color,
			size = EXCLUDED.size,
			base_cost_amount = EXCLUDED.base_cost_amount,
			retail_price_amount = EXCLUDED.retail_price_amount,
			status = EXCLUDED.status`))
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == uniqueViolation {
		switch pqErr.Constraint {
		case uniqueSKUIndex:
			return catalogctx.ErrSKUUsed
		case uniqueOptionsKey:
			return catalogctx.ErrOptionsUsed
		}
	}
	return err
}

// loadProducts keeps the order of the query.
func loadProducts(ctx context.Context, tx *sqlx.Tx, builder sq.SelectBuilder) ([]catalogctx.Product, error) {
	query, args, err := builder.ToSql()
	if err != nil {
		return nil, err
	}
	var rows []productRow
	if err := tx.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	products := make([]catalogctx.Product, 0, len(rows))
	if len(rows) == 0 {
		return products, nil
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	query, args, err = sqlrow.SelectFrom[variantRow](psql, "product_variants").
		Where("product_id = ANY(?)", pq.Array(ids)).
		OrderBy("product_id", "position").
		ToSql()
	if err != nil {
		return nil, err
	}
	var variants []variantRow
	if err := tx.SelectContext(ctx, &variants, query, args...); err != nil {
		return nil, err
	}
	variantsByProduct := make(map[string][]variantRow, len(rows))
	for _, variant := range variants {
		variantsByProduct[variant.ProductID] = append(variantsByProduct[variant.ProductID], variant)
	}
	for _, row := range rows {
		products = append(products, toProduct(row, variantsByProduct[row.ID]))
	}
	return products, nil
}

func toProduct(row productRow, variants []variantRow) catalogctx.Product {
	product := catalogctx.Product{
		ID:                 row.ID,
		StoreID:            row.StoreID,
		Version:            row.Version,
		Title:              row.Title,
		Description:        row.Description,
		ProductType:        row.ProductType,
		PreferredPartnerID: row.PreferredPartnerID.String,
		Currency:           row.Currency,
		Status:             row.Status,

		ApprovedDesignRevisionID: row.ApprovedDesign.String,
		Variants:                 make([]catalogctx.Variant, 0, len(variants)),
		CreatedAt:                row.CreatedAt,
		UpdatedAt:                row.UpdatedAt,
	}
	for _, variant := range variants {
		product.Variants = append(product.Variants, catalogctx.Variant{
			ID:          variant.ID,
			SKU:         variant.SKU,
			Color:       variant.Color,
			Size:        variant.Size,
			BaseCost:    shared.MoneyFromMinorUnits(row.Currency, variant.BaseCost),
			RetailPrice: shared.MoneyFromMinorUnits(row.Currency, variant.RetailPrice),
			Status:      variant.Status,
		})
	}
	return product
}

func (r *Repository) withTenantTx(ctx context.Context, fn func(tx *sqlx.Tx) error) error {
	tenantID, err := toolkit.GetTenantID(ctx)
	if err != nil {
		return err
	}
	return r.mgr.WithTenantTx(ctx, tenantID, nil, fn)
}

func execBuilder(ctx context.Context, tx *sqlx.Tx, builder sq.InsertBuilder) error {
	query, args, err := builder.ToSql()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, query, args...)
	return err
}

func nullable(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}
