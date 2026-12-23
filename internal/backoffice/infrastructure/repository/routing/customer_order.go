package routing

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/internal/backoffice/infrastructure/repository/sqlrow"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/collection/sqlspec"
)

const (
	uniqueViolation      = "23505"
	uniqueRequestIDIndex = "uq_customer_orders_request_id"
	activeProductStatus  = "active"
	customerOrderStatus  = `(SELECT CASE
		WHEN bool_or(ro.status = 'routing_blocked' OR ro.exception_status IN ('open', 'escalated'))
			THEN 'needs_attention'
		WHEN bool_and(ro.status = 'shipped') THEN 'shipped'
		WHEN bool_or(ro.status = 'shipped') THEN 'partially_shipped'
		WHEN bool_or(ro.status = 'in_production') THEN 'in_production'
		ELSE 'queued'
	END FROM routed_orders ro WHERE ro.customer_order_id = customer_orders.id)`
	customerOrderTitles = `(SELECT string_agg(l.title || ' ' || l.sku, ' ')
		FROM customer_order_lines l WHERE l.order_id = customer_orders.id)`
)

// The status has the same rules as routing.Order.Status.
var customerOrderSpec = sqlspec.Spec{
	Entity:      "order",
	DefaultSort: "createdAt",
	SearchOrder: []string{"id", "customerName", "product"},
	Fields: map[string]sqlspec.Field{
		"id":           {Column: "id", Kind: sqlspec.KindText},
		"customerName": {Column: "customer_name", Kind: sqlspec.KindText},
		"country":      {Column: "country", Kind: sqlspec.KindText},
		"product":      {Column: customerOrderTitles, Kind: sqlspec.KindText},
		"status":       {Column: customerOrderStatus, Kind: sqlspec.KindText},
		"createdAt":    {Column: "created_at"},
	},
}

type customerOrderRow struct {
	ID              string         `db:"id"`
	StoreID         string         `db:"store_id"`
	RequestID       sql.NullString `db:"request_id"`
	CustomerName    string         `db:"customer_name"`
	CustomerEmail   sql.NullString `db:"customer_email"`
	CustomerPhone   sql.NullString `db:"customer_phone"`
	AddressLine1    sql.NullString `db:"address_line1"`
	AddressLine2    sql.NullString `db:"address_line2"`
	City            sql.NullString `db:"city"`
	Region          sql.NullString `db:"region"`
	PostalCode      sql.NullString `db:"postal_code"`
	Country         sql.NullString `db:"country"`
	Currency        string         `db:"currency"`
	ShippingCharged int64          `db:"shipping_charged_amount"`
	Discount        int64          `db:"discount_amount"`
	Tax             int64          `db:"tax_amount"`
	CreatedAt       time.Time      `db:"created_at"`
	UpdatedAt       time.Time      `db:"updated_at"`
}

type orderLineRow struct {
	ID            string `db:"id"`
	StoreID       string `db:"store_id"`
	OrderID       string `db:"order_id"`
	RoutedOrderID string `db:"routed_order_id"`
	Position      int    `db:"position"`
	ProductID     string `db:"product_id"`
	VariantID     string `db:"variant_id"`
	Quantity      int    `db:"quantity"`
	Title         string `db:"title"`
	ProductType   string `db:"product_type"`
	SKU           string `db:"sku"`
	Color         string `db:"color"`
	Size          string `db:"size"`
	UnitPrice     *int64 `db:"unit_price_amount"`
	UnitBaseCost  *int64 `db:"base_cost_amount"`
	Discount      *int64 `db:"discount_amount"`

	DesignRevisionID sql.NullString `db:"design_revision_id"`
}

func (l orderLineRow) toLine(currency string) orderctx.Line {
	return orderctx.Line{
		ID:            l.ID,
		RoutedOrderID: l.RoutedOrderID,
		ProductID:     l.ProductID,
		VariantID:     l.VariantID,
		Quantity:      l.Quantity,
		Title:         l.Title,
		ProductType:   l.ProductType,
		SKU:           l.SKU,
		Color:         l.Color,
		Size:          l.Size,
		UnitPrice:     shared.MoneyFromMinorUnits(currency, l.UnitPrice),
		UnitBaseCost:  shared.MoneyFromMinorUnits(currency, l.UnitBaseCost),
		Discount:      shared.MoneyFromMinorUnits(currency, l.Discount),

		DesignRevisionID: l.DesignRevisionID.String,
	}
}

func (r *OrderRoutingRepositoryImpl) CreateOrder(
	ctx context.Context,
	order routingctx.Order,
	productVersions map[string]int64,
) error {
	return r.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		if err := lockProducts(ctx, tx, order.StoreID, productVersions); err != nil {
			return err
		}
		if err := insertCustomerOrder(ctx, tx, order.CustomerOrder); err != nil {
			return err
		}
		for _, part := range order.FulfillmentOrders {
			if err := insertRoutedOrder(ctx, tx, part); err != nil {
				return err
			}
		}
		return insertLines(ctx, tx, order.CustomerOrder)
	})
}

// lockProducts keeps the products from changing until the order is saved, and
// checks that they are the ones the lines were copied from.
func lockProducts(ctx context.Context, tx *sqlx.Tx, storeID string, versions map[string]int64) error {
	ids := make([]string, 0, len(versions))
	for id := range versions {
		ids = append(ids, id)
	}
	var rows []struct {
		ID      string `db:"id"`
		Version int64  `db:"version"`
	}
	if err := tx.SelectContext(ctx, &rows, `
		SELECT id, version FROM products
		WHERE store_id = $1 AND id = ANY($2) AND status = $3
		ORDER BY id
		FOR SHARE`, storeID, pq.Array(ids), activeProductStatus); err != nil {
		return err
	}
	if len(rows) != len(versions) {
		return routingctx.ErrProductsChanged
	}
	for _, row := range rows {
		if versions[row.ID] != row.Version {
			return routingctx.ErrProductsChanged
		}
	}
	return nil
}

func insertCustomerOrder(ctx context.Context, tx *sqlx.Tx, order orderctx.CustomerOrder) error {
	query, args, err := psql.
		Insert("customer_orders").
		Columns(sqlrow.ColumnsOf[customerOrderRow]()...).
		Values(
			order.ID, order.StoreID, nullable(order.RequestID), order.Buyer.Name, nullable(order.Buyer.Email),
			nullable(order.Buyer.Phone), nullable(order.Address.Line1), nullable(order.Address.Line2),
			nullable(order.Address.City), nullable(order.Address.Region), nullable(order.Address.PostalCode),
			nullable(order.Address.Country), order.Currency, order.ShippingCharged.MinorUnits(),
			order.Discount.MinorUnits(), order.Tax.MinorUnits(), order.CreatedAt, order.UpdatedAt,
		).
		ToSql()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, query, args...)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == uniqueViolation && pqErr.Constraint == uniqueRequestIDIndex {
		return routingctx.ErrRequestIDUsed
	}
	return err
}

func insertLines(ctx context.Context, tx *sqlx.Tx, order orderctx.CustomerOrder) error {
	insert := psql.Insert("customer_order_lines").Columns(sqlrow.ColumnsOf[orderLineRow]()...)
	for position, line := range order.Lines {
		insert = insert.Values(
			line.ID, order.StoreID, order.ID, line.RoutedOrderID, position, line.ProductID, line.VariantID,
			line.Quantity, line.Title, line.ProductType, line.SKU, line.Color, line.Size,
			line.UnitPrice.MinorUnits(), line.UnitBaseCost.MinorUnits(), line.Discount.MinorUnits(),
			sql.NullString{String: line.DesignRevisionID, Valid: line.DesignRevisionID != ""},
		)
	}
	query, args, err := insert.ToSql()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, query, args...)
	return err
}

func (r *OrderRoutingRepositoryImpl) GetOrder(
	ctx context.Context,
	storeID string,
	id string,
) (*routingctx.Order, error) {
	order, err := r.findOrder(ctx, sq.Eq{"store_id": storeID, "id": id})
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, routingctx.ErrOrderNotFound
	}
	return order, nil
}

func (r *OrderRoutingRepositoryImpl) FindOrderByRequestID(
	ctx context.Context,
	storeID string,
	requestID string,
) (*routingctx.Order, error) {
	return r.findOrder(ctx, sq.Eq{"store_id": storeID, "request_id": requestID})
}

func (r *OrderRoutingRepositoryImpl) findOrder(ctx context.Context, where sq.Sqlizer) (*routingctx.Order, error) {
	var orders []routingctx.Order
	if err := r.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		var err error
		orders, err = loadOrders(ctx, tx, selectCustomerOrders().Where(where), true)
		return err
	}); err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return nil, nil
	}
	return &orders[0], nil
}

func (r *OrderRoutingRepositoryImpl) ListOrderPage(
	ctx context.Context,
	storeID string,
	query collection.Query,
) (collection.Page[routingctx.Order], error) {
	normalized, where, orderBy, err := customerOrderSpec.Compile(query, sq.Eq{"store_id": storeID})
	if err != nil {
		return collection.Page[routingctx.Order]{}, err
	}
	count := psql.Select("COUNT(*)").From("customer_orders")
	rows := selectCustomerOrders()
	for _, predicate := range where {
		count = count.Where(predicate)
		rows = rows.Where(predicate)
	}
	countSQL, countArgs, err := count.ToSql()
	if err != nil {
		return collection.Page[routingctx.Order]{}, err
	}
	rows = rows.OrderBy(orderBy, "id").
		Limit(uint64(normalized.PageSize)).
		Offset(uint64(normalized.Offset()))

	var total int64
	var orders []routingctx.Order
	if err := r.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		if err := tx.GetContext(ctx, &total, countSQL, countArgs...); err != nil {
			return err
		}
		orders, err = loadOrders(ctx, tx, rows, false)
		return err
	}); err != nil {
		return collection.Page[routingctx.Order]{}, err
	}
	return collection.NewPage(orders, total, normalized), nil
}

func selectCustomerOrders() sq.SelectBuilder {
	return sqlrow.SelectFrom[customerOrderRow](psql, "customer_orders")
}

func loadOrders(
	ctx context.Context,
	tx *sqlx.Tx,
	builder sq.SelectBuilder,
	withActivities bool,
) ([]routingctx.Order, error) {
	query, args, err := builder.ToSql()
	if err != nil {
		return nil, err
	}
	var rows []customerOrderRow
	if err := tx.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	orders := make([]routingctx.Order, 0, len(rows))
	indexByID := make(map[string]int, len(rows))
	ids := make([]string, 0, len(rows))
	for index, row := range rows {
		orders = append(orders, routingctx.Order{CustomerOrder: row.toOrder()})
		indexByID[row.ID] = index
		ids = append(ids, row.ID)
	}
	if len(ids) == 0 {
		return orders, nil
	}

	lines, err := loadLines(ctx, tx, "order_id", ids)
	if err != nil {
		return nil, err
	}
	for _, line := range lines {
		order := &orders[indexByID[line.OrderID]]
		order.Lines = append(order.Lines, line.toLine(order.Currency))
	}
	query, args, err = selectRoutedOrders().
		Where("customer_order_id = ANY(?)", pq.Array(ids)).
		OrderBy("created_at", "id").
		ToSql()
	if err != nil {
		return nil, err
	}
	parts, err := loadRoutedOrders(ctx, tx, query, args, withActivities)
	if err != nil {
		return nil, err
	}
	for _, part := range parts {
		order := &orders[indexByID[part.CustomerOrderID]]
		order.FulfillmentOrders = append(order.FulfillmentOrders, part)
	}
	for index := range orders {
		sortByFirstLine(&orders[index])
	}
	return orders, nil
}

// sortByFirstLine puts the fulfillment orders in the order they were created in.
func sortByFirstLine(order *routingctx.Order) {
	firstLine := func(part routingctx.RoutedOrder) int {
		return slices.IndexFunc(order.Lines, func(line orderctx.Line) bool { return line.RoutedOrderID == part.ID })
	}
	slices.SortStableFunc(order.FulfillmentOrders, func(left, right routingctx.RoutedOrder) int {
		return cmp.Compare(firstLine(left), firstLine(right))
	})
}

func loadLines(ctx context.Context, tx *sqlx.Tx, column string, ids []string) ([]orderLineRow, error) {
	query, args, err := sqlrow.SelectFrom[orderLineRow](psql, "customer_order_lines").
		Where(column+" = ANY(?)", pq.Array(ids)).
		OrderBy("order_id", "position").
		ToSql()
	if err != nil {
		return nil, err
	}
	var rows []orderLineRow
	err = tx.SelectContext(ctx, &rows, query, args...)
	return rows, err
}

func (row customerOrderRow) toOrder() orderctx.CustomerOrder {
	return orderctx.CustomerOrder{
		ID:        row.ID,
		StoreID:   row.StoreID,
		RequestID: row.RequestID.String,
		Buyer: orderctx.Buyer{
			Name:  row.CustomerName,
			Email: row.CustomerEmail.String,
			Phone: row.CustomerPhone.String,
		},
		Address: orderctx.Address{
			Line1:      row.AddressLine1.String,
			Line2:      row.AddressLine2.String,
			City:       row.City.String,
			Region:     row.Region.String,
			PostalCode: row.PostalCode.String,
			Country:    row.Country.String,
		},
		Currency:        row.Currency,
		ShippingCharged: shared.MoneyFromMinorUnits(row.Currency, &row.ShippingCharged),
		Discount:        shared.MoneyFromMinorUnits(row.Currency, &row.Discount),
		Tax:             shared.MoneyFromMinorUnits(row.Currency, &row.Tax),
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func nullable(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}
