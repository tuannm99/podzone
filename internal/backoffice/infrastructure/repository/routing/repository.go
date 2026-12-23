package routing

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"

	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/internal/backoffice/infrastructure/repository/sqlrow"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
	"github.com/tuannm99/podzone/pkg/pdtenantdb"
	"github.com/tuannm99/podzone/pkg/toolkit"
)

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

type OrderRoutingRepositoryImpl struct {
	mgr pdtenantdb.Manager
}

var (
	_ routingctx.OrderRoutingRepository  = (*OrderRoutingRepositoryImpl)(nil)
	_ routingctx.CustomerOrderRepository = (*OrderRoutingRepositoryImpl)(nil)
)

func New(mgr pdtenantdb.Manager) *OrderRoutingRepositoryImpl {
	return &OrderRoutingRepositoryImpl{mgr: mgr}
}

type routedOrderRow struct {
	ID                     string         `db:"id"`
	AggregateVersion       ddd.Version    `db:"aggregate_version"`
	StoreID                string         `db:"store_id"`
	CustomerOrderID        sql.NullString `db:"customer_order_id"`
	Currency               string         `db:"currency"`
	PartnerID              sql.NullString `db:"partner_id"`
	ProductTitle           string         `db:"product_title"`
	Partner                string         `db:"partner"`
	Quantity               int            `db:"quantity"`
	Total                  *int64         `db:"total_amount"`
	CustomerName           string         `db:"customer_name"`
	Status                 string         `db:"status"`
	TimelineJSON           string         `db:"timeline_json"`
	ExceptionType          string         `db:"exception_type"`
	ExceptionStatus        string         `db:"exception_status"`
	ShipmentStatus         string         `db:"shipment_status"`
	ShipmentCarrier        string         `db:"shipment_carrier"`
	ShipmentTrackingNumber string         `db:"shipment_tracking_number"`
	ShipmentTrackingURL    string         `db:"shipment_tracking_url"`
	ShipmentNotes          string         `db:"shipment_notes"`
	OperatorAssignee       string         `db:"operator_assignee"`
	ShipmentSlaDueAt       sql.NullTime   `db:"shipment_sla_due_at"`
	IssueSlaDueAt          sql.NullTime   `db:"issue_sla_due_at"`
	RoutingBlockCode       string         `db:"routing_block_code"`
	RoutingBlockReason     string         `db:"routing_block_reason"`
	BaseCostSnapshot       *int64         `db:"base_cost_amount"`
	FulfillmentCost        *int64         `db:"fulfillment_cost_amount"`
	ShippingCost           *int64         `db:"shipping_cost_amount"`
	IssueCost              *int64         `db:"issue_cost_amount"`
	IssueResolution        string         `db:"issue_resolution"`
	IssueNotes             string         `db:"issue_notes"`
	RealizedMargin         *int64         `db:"realized_margin_amount"`
	SettlementStatus       string         `db:"settlement_status"`
	SettlementNotes        string         `db:"settlement_notes"`
	ShippedAt              sql.NullTime   `db:"shipped_at"`
	DeliveredAt            sql.NullTime   `db:"delivered_at"`
	CreatedAt              time.Time      `db:"created_at"`
	UpdatedAt              time.Time      `db:"updated_at"`
}

type routedOrderActivityRow struct {
	ID               int64     `db:"id"`
	StoreID          string    `db:"store_id"`
	OrderID          string    `db:"order_id"`
	ProductTitle     string    `db:"product_title"`
	Partner          string    `db:"partner"`
	OperatorAssignee string    `db:"operator_assignee"`
	ActivityType     string    `db:"activity_type"`
	Actor            string    `db:"actor"`
	Message          string    `db:"message"`
	DetailsJSON      string    `db:"details_json"`
	CreatedAt        time.Time `db:"created_at"`
}

func (r *OrderRoutingRepositoryImpl) ListPageByStore(
	ctx context.Context,
	storeID string,
	queryArg collection.Query,
) (collection.Page[routingctx.RoutedOrder], error) {
	normalized, where, orderBy, err := buildRoutedOrderCollectionQuery(
		strings.TrimSpace(storeID),
		queryArg,
	)
	if err != nil {
		return collection.Page[routingctx.RoutedOrder]{}, err
	}
	countBuilder := psql.Select("COUNT(*)").From("routed_orders")
	rowsBuilder := selectRoutedOrders()
	for _, predicate := range where {
		countBuilder = countBuilder.Where(predicate)
		rowsBuilder = rowsBuilder.Where(predicate)
	}
	countSQL, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return collection.Page[routingctx.RoutedOrder]{}, err
	}
	rowsSQL, rowsArgs, err := rowsBuilder.
		OrderBy(orderBy, "id").
		Limit(uint64(normalized.PageSize)).
		Offset(uint64(normalized.Offset())).
		ToSql()
	if err != nil {
		return collection.Page[routingctx.RoutedOrder]{}, err
	}

	var total int64
	var items []routingctx.RoutedOrder
	if err := r.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		if err := tx.GetContext(ctx, &total, countSQL, countArgs...); err != nil {
			return err
		}
		items, err = loadRoutedOrders(ctx, tx, rowsSQL, rowsArgs, true)
		return err
	}); err != nil {
		return collection.Page[routingctx.RoutedOrder]{}, err
	}
	return collection.NewPage(items, total, normalized), nil
}

func (r *OrderRoutingRepositoryImpl) GetByID(
	ctx context.Context,
	storeID string,
	id string,
) (*routingctx.RoutedOrder, error) {
	query, args, err := selectRoutedOrders().Where(sq.Eq{"id": id, "store_id": storeID}).ToSql()
	if err != nil {
		return nil, err
	}
	var orders []routingctx.RoutedOrder
	if err := r.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		orders, err = loadRoutedOrders(ctx, tx, query, args, true)
		return err
	}); err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return nil, routingctx.ErrRoutedOrderNotFound
	}
	return &orders[0], nil
}

func selectRoutedOrders() sq.SelectBuilder {
	return sqlrow.SelectFrom[routedOrderRow](psql, "routed_orders").Column(
		"COALESCE((SELECT co.country FROM customer_orders co " +
			"WHERE co.id = routed_orders.customer_order_id), '') AS ship_country",
	)
}

// loadRoutedOrders runs a query made with selectRoutedOrders and adds the lines and,
// if asked, the activity logs.
func loadRoutedOrders(
	ctx context.Context,
	tx *sqlx.Tx,
	query string,
	args []any,
	withActivities bool,
) ([]routingctx.RoutedOrder, error) {
	var rows []struct {
		routedOrderRow
		Country string `db:"ship_country"`
	}
	if err := tx.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	currencies := make(map[string]string, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
		currencies[row.ID] = row.Currency
	}
	lines, err := loadLines(ctx, tx, "routed_order_id", ids)
	if err != nil {
		return nil, err
	}
	linesByOrder := make(map[string][]orderctx.Line, len(rows))
	for _, line := range lines {
		linesByOrder[line.RoutedOrderID] = append(
			linesByOrder[line.RoutedOrderID],
			line.toLine(currencies[line.RoutedOrderID]),
		)
	}
	activities := map[string][]routingctx.RoutedOrderActivity{}
	if withActivities {
		if activities, err = loadOrderActivitiesByOrderIDs(ctx, tx, ids); err != nil {
			return nil, err
		}
	}
	orders := make([]routingctx.RoutedOrder, 0, len(rows))
	for _, row := range rows {
		order, err := mapRoutedOrderRow(row.routedOrderRow, activities[row.ID])
		if err != nil {
			return nil, err
		}
		order.Country = row.Country
		order.Lines = linesByOrder[row.ID]
		orders = append(orders, order)
	}
	return orders, nil
}

func (r *OrderRoutingRepositoryImpl) ListActivityFeed(
	ctx context.Context,
	query routingctx.RoutedOrderActivityFeedQuery,
) (*routingctx.RoutedOrderActivityFeedPage, error) {
	limit := query.Limit
	if limit <= 0 {
		limit = 50
	}

	builder := psql.
		Select(
			"id",
			"store_id",
			"order_id",
			"product_title",
			"partner",
			"operator_assignee",
			"activity_type",
			"actor",
			"message",
			"details_json",
			"created_at",
		).
		From("routed_order_activities")
	countBuilder := psql.Select("COUNT(*)").From("routed_order_activities")
	applyFilters := func(b sq.SelectBuilder) sq.SelectBuilder {
		if query.ActivityType == "notes" {
			b = b.Where(sq.NotEq{"activity_type": routingctx.RoutedOrderActivityTypeSystem})
		} else if query.ActivityType != "" && query.ActivityType != "all" {
			b = b.Where(sq.Eq{"activity_type": query.ActivityType})
		}
		if !query.IncludeSystem && query.ActivityType != "system" && query.ActivityType != "notes" {
			b = b.Where(sq.NotEq{"activity_type": routingctx.RoutedOrderActivityTypeSystem})
		}
		if query.Since != nil {
			b = b.Where(sq.GtOrEq{"created_at": query.Since.UTC()})
		}
		if actor := strings.ToLower(strings.TrimSpace(query.ActorContains)); actor != "" {
			b = b.Where("LOWER(actor) LIKE ?", "%"+actor+"%")
		}
		if orderID := strings.TrimSpace(query.OrderID); orderID != "" {
			b = b.Where(sq.Eq{"order_id": orderID})
		}
		if storeID := strings.TrimSpace(query.StoreID); storeID != "" {
			b = b.Where(sq.Eq{"store_id": storeID})
		}
		if partner := strings.ToLower(strings.TrimSpace(query.Partner)); partner != "" {
			b = b.Where("LOWER(partner) LIKE ?", "%"+partner+"%")
		}
		if assignee := strings.ToLower(strings.TrimSpace(query.Assignee)); assignee != "" {
			b = b.Where("LOWER(operator_assignee) LIKE ?", "%"+assignee+"%")
		}
		return b
	}
	builder = applyFilters(builder)
	countBuilder = applyFilters(countBuilder)

	if afterID, afterCreatedAt, ok := decodeActivityCursor(query.After); ok {
		builder = builder.Where(
			sq.Or{
				sq.Lt{"created_at": afterCreatedAt},
				sq.Expr("(created_at = ? AND id < ?)", afterCreatedAt, afterID),
			},
		)
	}

	countQuery, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, err
	}

	querySQL, args, err := builder.
		OrderBy("created_at DESC", "id DESC").
		Limit(uint64(limit)).
		ToSql()
	if err != nil {
		return nil, err
	}

	var rows []routedOrderActivityRow
	var total int
	if err := r.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		if err := tx.GetContext(ctx, &total, countQuery, countArgs...); err != nil {
			return err
		}
		return tx.SelectContext(ctx, &rows, querySQL, args...)
	}); err != nil {
		return nil, err
	}

	entries := make([]routingctx.RoutedOrderActivityFeedEntry, 0, len(rows))
	for _, row := range rows {
		entry, err := mapRoutedOrderActivityRow(row)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}

	var nextCursor *string
	if len(rows) == limit {
		value := encodeActivityCursor(rows[len(rows)-1].ID, rows[len(rows)-1].CreatedAt)
		nextCursor = &value
	}
	return &routingctx.RoutedOrderActivityFeedPage{
		Entries:    entries,
		Total:      total,
		NextCursor: nextCursor,
	}, nil
}

func insertRoutedOrder(ctx context.Context, tx *sqlx.Tx, order routingctx.RoutedOrder) error {
	timelineJSON, err := json.Marshal(order.Timeline)
	if err != nil {
		return err
	}
	query, args, err := psql.
		Insert("routed_orders").
		Columns(
			"id", "aggregate_version", "store_id", "customer_order_id", "partner_id", "currency",
			"product_title", "partner", "quantity", "total_amount", "customer_name", "status",
			"timeline_json", "exception_type", "exception_status", "shipment_status", "shipment_carrier",
			"shipment_tracking_number", "shipment_tracking_url", "shipment_notes", "operator_assignee",
			"shipment_sla_due_at", "issue_sla_due_at", "routing_block_code", "routing_block_reason",
			"base_cost_amount", "fulfillment_cost_amount", "shipping_cost_amount", "issue_cost_amount",
			"issue_resolution", "issue_notes", "realized_margin_amount", "settlement_status", "settlement_notes",
			"shipped_at", "delivered_at", "created_at", "updated_at",
		).
		Values(
			order.ID, order.AggregateVersion, order.StoreID, nullable(order.CustomerOrderID),
			nullable(order.PartnerID), order.Currency, order.ProductTitle, order.Partner, order.Quantity,
			order.Total.MinorUnits(), order.CustomerName, order.Status, string(timelineJSON),
			order.ExceptionType, order.ExceptionStatus, order.ShipmentStatus, order.ShipmentCarrier,
			order.ShipmentTrackingNumber, order.ShipmentTrackingURL, order.ShipmentNotes,
			order.OperatorAssignee, order.ShipmentSlaDueAt, order.IssueSlaDueAt, order.RoutingBlockCode,
			order.RoutingBlockReason, order.BaseCostSnapshot.MinorUnits(), order.FulfillmentCost.MinorUnits(),
			order.ShippingCost.MinorUnits(), order.IssueCost.MinorUnits(), order.IssueResolution,
			order.IssueNotes, order.RealizedMargin.MinorUnits(), order.SettlementStatus, order.SettlementNotes,
			order.ShippedAt, order.DeliveredAt, order.CreatedAt, order.UpdatedAt,
		).
		ToSql()
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	return insertOrderActivities(
		ctx,
		tx,
		order.StoreID,
		order.ID,
		order.ProductTitle,
		order.Partner,
		order.OperatorAssignee,
		order.ActivityLog,
	)
}

func (r *OrderRoutingRepositoryImpl) Update(
	ctx context.Context,
	order routingctx.RoutedOrder,
) (*routingctx.RoutedOrder, error) {
	timelineJSON, err := json.Marshal(order.Timeline)
	if err != nil {
		return nil, err
	}
	query, args, err := psql.
		Update("routed_orders").
		Set("aggregate_version", order.AggregateVersion+1).
		Set("partner_id", nullable(order.PartnerID)).
		Set("partner", order.Partner).
		Set("status", order.Status).
		Set("timeline_json", string(timelineJSON)).
		Set("exception_type", order.ExceptionType).
		Set("exception_status", order.ExceptionStatus).
		Set("shipment_status", order.ShipmentStatus).
		Set("shipment_carrier", order.ShipmentCarrier).
		Set("shipment_tracking_number", order.ShipmentTrackingNumber).
		Set("shipment_tracking_url", order.ShipmentTrackingURL).
		Set("shipment_notes", order.ShipmentNotes).
		Set("operator_assignee", order.OperatorAssignee).
		Set("shipment_sla_due_at", order.ShipmentSlaDueAt).
		Set("issue_sla_due_at", order.IssueSlaDueAt).
		Set("routing_block_code", order.RoutingBlockCode).
		Set("routing_block_reason", order.RoutingBlockReason).
		Set("fulfillment_cost_amount", order.FulfillmentCost.MinorUnits()).
		Set("shipping_cost_amount", order.ShippingCost.MinorUnits()).
		Set("issue_cost_amount", order.IssueCost.MinorUnits()).
		Set("issue_resolution", order.IssueResolution).
		Set("issue_notes", order.IssueNotes).
		Set("realized_margin_amount", order.RealizedMargin.MinorUnits()).
		Set("settlement_status", order.SettlementStatus).
		Set("settlement_notes", order.SettlementNotes).
		Set("shipped_at", order.ShippedAt).
		Set("delivered_at", order.DeliveredAt).
		Set("updated_at", order.UpdatedAt).
		Where(sq.Eq{
			"id":                order.ID,
			"store_id":          order.StoreID,
			"aggregate_version": order.AggregateVersion,
		}).
		ToSql()
	if err != nil {
		return nil, err
	}
	if err := r.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		var existingActivityCount int
		if err := tx.GetContext(
			ctx,
			&existingActivityCount,
			`SELECT COUNT(*) FROM routed_order_activities WHERE order_id = $1`,
			order.ID,
		); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		rows, _ := res.RowsAffected()
		if rows == 0 {
			var exists bool
			if checkErr := tx.GetContext(
				ctx,
				&exists,
				`SELECT EXISTS (SELECT 1 FROM routed_orders WHERE id = $1 AND store_id = $2)`,
				order.ID,
				order.StoreID,
			); checkErr != nil {
				return checkErr
			}
			if exists {
				return ddd.ErrVersionConflict
			}
			return routingctx.ErrRoutedOrderNotFound
		}
		if len(order.ActivityLog) > existingActivityCount {
			return insertOrderActivities(
				ctx,
				tx,
				order.StoreID,
				order.ID,
				order.ProductTitle,
				order.Partner,
				order.OperatorAssignee,
				order.ActivityLog[existingActivityCount:],
			)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	order.AggregateVersion++
	return &order, nil
}

func (r *OrderRoutingRepositoryImpl) withTenantTx(ctx context.Context, fn func(tx *sqlx.Tx) error) error {
	tenantID, err := toolkit.GetTenantID(ctx)
	if err != nil {
		return err
	}
	return r.mgr.WithTenantTx(ctx, tenantID, nil, fn)
}

func mapRoutedOrderRow(
	row routedOrderRow,
	activities []routingctx.RoutedOrderActivity,
) (routingctx.RoutedOrder, error) {
	var timeline []string
	if err := json.Unmarshal([]byte(row.TimelineJSON), &timeline); err != nil {
		return routingctx.RoutedOrder{}, err
	}
	var shippedAt *time.Time
	if row.ShippedAt.Valid {
		shippedAt = &row.ShippedAt.Time
	}
	var deliveredAt *time.Time
	if row.DeliveredAt.Valid {
		deliveredAt = &row.DeliveredAt.Time
	}
	var shipmentSlaDueAt *time.Time
	if row.ShipmentSlaDueAt.Valid {
		shipmentSlaDueAt = &row.ShipmentSlaDueAt.Time
	}
	var issueSlaDueAt *time.Time
	if row.IssueSlaDueAt.Valid {
		issueSlaDueAt = &row.IssueSlaDueAt.Time
	}
	return routingctx.RoutedOrder{
		ID:                     row.ID,
		AggregateVersion:       row.AggregateVersion,
		StoreID:                row.StoreID,
		CustomerOrderID:        row.CustomerOrderID.String,
		Currency:               row.Currency,
		PartnerID:              row.PartnerID.String,
		ProductTitle:           row.ProductTitle,
		Partner:                row.Partner,
		Quantity:               row.Quantity,
		Total:                  shared.MoneyFromMinorUnits(row.Currency, row.Total),
		CustomerName:           row.CustomerName,
		Status:                 row.Status,
		Timeline:               timeline,
		ActivityLog:            activities,
		ExceptionType:          row.ExceptionType,
		ExceptionStatus:        row.ExceptionStatus,
		ShipmentStatus:         row.ShipmentStatus,
		ShipmentCarrier:        row.ShipmentCarrier,
		ShipmentTrackingNumber: row.ShipmentTrackingNumber,
		ShipmentTrackingURL:    row.ShipmentTrackingURL,
		ShipmentNotes:          row.ShipmentNotes,
		OperatorAssignee:       row.OperatorAssignee,
		ShipmentSlaDueAt:       shipmentSlaDueAt,
		IssueSlaDueAt:          issueSlaDueAt,
		RoutingBlockCode:       row.RoutingBlockCode,
		RoutingBlockReason:     row.RoutingBlockReason,
		BaseCostSnapshot:       shared.MoneyFromMinorUnits(row.Currency, row.BaseCostSnapshot),
		FulfillmentCost:        shared.MoneyFromMinorUnits(row.Currency, row.FulfillmentCost),
		ShippingCost:           shared.MoneyFromMinorUnits(row.Currency, row.ShippingCost),
		IssueCost:              shared.MoneyFromMinorUnits(row.Currency, row.IssueCost),
		IssueResolution:        row.IssueResolution,
		IssueNotes:             row.IssueNotes,
		RealizedMargin:         shared.MoneyFromMinorUnits(row.Currency, row.RealizedMargin),
		SettlementStatus:       row.SettlementStatus,
		SettlementNotes:        row.SettlementNotes,
		ShippedAt:              shippedAt,
		DeliveredAt:            deliveredAt,
		CreatedAt:              row.CreatedAt,
		UpdatedAt:              row.UpdatedAt,
	}, nil
}

func mapRoutedOrderActivityRow(row routedOrderActivityRow) (routingctx.RoutedOrderActivityFeedEntry, error) {
	var details []routingctx.RoutedOrderActivityDetail
	if row.DetailsJSON == "" {
		row.DetailsJSON = "[]"
	}
	if err := json.Unmarshal([]byte(row.DetailsJSON), &details); err != nil {
		return routingctx.RoutedOrderActivityFeedEntry{}, err
	}
	return routingctx.RoutedOrderActivityFeedEntry{
		StoreID:          row.StoreID,
		OrderID:          row.OrderID,
		ProductTitle:     row.ProductTitle,
		Partner:          row.Partner,
		OperatorAssignee: row.OperatorAssignee,
		Activity: routingctx.RoutedOrderActivity{
			Type:      row.ActivityType,
			Actor:     row.Actor,
			Message:   row.Message,
			Details:   details,
			CreatedAt: row.CreatedAt,
		},
	}, nil
}

func insertOrderActivities(
	ctx context.Context,
	tx *sqlx.Tx,
	storeID string,
	orderID, productTitle, partner, operatorAssignee string,
	activities []routingctx.RoutedOrderActivity,
) error {
	for _, activity := range activities {
		detailsJSON, err := json.Marshal(activity.Details)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO routed_order_activities (store_id, order_id, product_title, partner, operator_assignee,
				activity_type, actor, message, details_json, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			storeID,
			orderID,
			productTitle,
			partner,
			operatorAssignee,
			activity.Type,
			activity.Actor,
			activity.Message,
			string(detailsJSON),
			activity.CreatedAt,
		); err != nil {
			return err
		}
	}
	return nil
}

func loadOrderActivitiesByOrderIDs(
	ctx context.Context,
	tx *sqlx.Tx,
	orderIDs []string,
) (map[string][]routingctx.RoutedOrderActivity, error) {
	activitiesByOrderID := make(map[string][]routingctx.RoutedOrderActivity, len(orderIDs))
	if len(orderIDs) == 0 {
		return activitiesByOrderID, nil
	}
	query, args, err := psql.
		Select(
			"id",
			"store_id",
			"order_id",
			"product_title",
			"partner",
			"operator_assignee",
			"activity_type",
			"actor",
			"message",
			"details_json",
			"created_at",
		).
		From("routed_order_activities").
		Where(sq.Eq{"order_id": orderIDs}).
		OrderBy("created_at ASC", "id ASC").
		ToSql()
	if err != nil {
		return nil, err
	}
	var rows []routedOrderActivityRow
	if err := tx.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	for _, row := range rows {
		entry, err := mapRoutedOrderActivityRow(row)
		if err != nil {
			return nil, err
		}
		activitiesByOrderID[row.OrderID] = append(activitiesByOrderID[row.OrderID], entry.Activity)
	}
	return activitiesByOrderID, nil
}

func encodeActivityCursor(id int64, createdAt time.Time) string {
	return base64.StdEncoding.EncodeToString(
		[]byte(createdAt.UTC().Format(time.RFC3339Nano) + "|" + strconv.FormatInt(id, 10)),
	)
}

func decodeActivityCursor(cursor string) (int64, time.Time, bool) {
	if strings.TrimSpace(cursor) == "" {
		return 0, time.Time{}, false
	}
	raw, err := base64.StdEncoding.DecodeString(cursor)
	if err != nil {
		return 0, time.Time{}, false
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 {
		return 0, time.Time{}, false
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return 0, time.Time{}, false
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, time.Time{}, false
	}
	return id, createdAt, true
}
