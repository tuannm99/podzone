package routing

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	sq "github.com/Masterminds/squirrel"

	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/collection/sqlspec"
)

// See docs/07-problems/repository-query-layer-2026-07-24.md RQ2, which
// closes RQ1: previously FilterContains/FilterStartsWith had no text-column
// guard here (unlike store's), so e.g. `createdAt contains "2026"` built
// `LOWER(created_at) LIKE ...` against a TIMESTAMPTZ column and Postgres
// rejected it as a 500. sqlspec.Spec applies the same guard store already
// had - that request now fails validation (collection.ErrInvalidQuery)
// before a query is ever built. This is a visible API behavior change
// (500 -> 400-class validation error) - see the changelog entry and
// frontend check called out in the RQ2 write-up.
var routedOrderSpec = sqlspec.Spec{
	Entity:      "routed order",
	DefaultSort: "createdAt",
	SearchOrder: []string{
		"id",
		"productTitle",
		"partner",
		"customerName",
		"status",
		"operatorAssignee",
		"settlementStatus",
	},
	Fields: map[string]sqlspec.Field{
		"id":               {Column: "id", Kind: sqlspec.KindText},
		"productTitle":     {Column: "product_title", Kind: sqlspec.KindText},
		"partner":          {Column: "partner", Kind: sqlspec.KindText},
		"customerName":     {Column: "customer_name", Kind: sqlspec.KindText},
		"status":           {Column: "status", Kind: sqlspec.KindText},
		"exceptionType":    {Column: "exception_type", Kind: sqlspec.KindText},
		"exceptionStatus":  {Column: "exception_status", Kind: sqlspec.KindText},
		"shipmentStatus":   {Column: "shipment_status", Kind: sqlspec.KindText},
		"operatorAssignee": {Column: "operator_assignee", Kind: sqlspec.KindText},
		"settlementStatus": {Column: "settlement_status", Kind: sqlspec.KindText},
		"createdAt":        {Column: "created_at"},
		"updatedAt":        {Column: "updated_at"},
		"shipmentSlaDueAt": {Column: "shipment_sla_due_at"},
		"issueSlaDueAt":    {Column: "issue_sla_due_at"},
	},
	CustomFilters: map[string]func(filter collection.Filter) (sq.Sqlizer, error){
		"queueView":      routedOrderQueueViewClause,
		"realizedMargin": realizedMarginClause,
	},
	CustomSorts: map[string]string{
		"realizedMargin": realizedMarginExpr,
		"priority": `CASE
			WHEN exception_status = 'escalated' THEN 0
			WHEN exception_status = 'open' THEN 1
			WHEN settlement_status = 'disputed' THEN 2
			WHEN shipment_status = 'delivery_issue' THEN 3
			ELSE 4
		END`,
	},
}

// realizedMarginExpr is the margin in whole units of the currency, so that orders in
// different currencies are at least compared by the number people read.
var realizedMarginExpr = "realized_margin_amount / CASE WHEN currency IN ('" +
	strings.Join(shared.ZeroDecimalCurrencies(), "', '") + "') THEN 1.0 ELSE 100.0 END"

func realizedMarginClause(filter collection.Filter) (sq.Sqlizer, error) {
	if len(filter.Values) != 1 {
		return nil, fmt.Errorf("%w: realizedMargin requires one value", collection.ErrInvalidQuery)
	}
	value, err := strconv.ParseFloat(filter.Values[0], 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, fmt.Errorf("%w: realizedMargin requires a number", collection.ErrInvalidQuery)
	}
	switch filter.Operator {
	case collection.FilterEqual:
		return sq.Eq{realizedMarginExpr: value}, nil
	case collection.FilterGreaterThan:
		return sq.Gt{realizedMarginExpr: value}, nil
	case collection.FilterGreaterThanOrEqual:
		return sq.GtOrEq{realizedMarginExpr: value}, nil
	case collection.FilterLessThan:
		return sq.Lt{realizedMarginExpr: value}, nil
	case collection.FilterLessThanOrEqual:
		return sq.LtOrEq{realizedMarginExpr: value}, nil
	default:
		return nil, fmt.Errorf(
			"%w: unsupported operator %q for realizedMargin",
			collection.ErrInvalidQuery,
			filter.Operator,
		)
	}
}

func buildRoutedOrderCollectionQuery(
	storeID string,
	query collection.Query,
) (collection.Query, []sq.Sqlizer, string, error) {
	return routedOrderSpec.Compile(query, sq.Eq{"store_id": storeID})
}

func routedOrderQueueViewClause(filter collection.Filter) (sq.Sqlizer, error) {
	if filter.Operator != collection.FilterEqual || len(filter.Values) == 0 {
		return nil, fmt.Errorf(
			"%w: queueView requires one EQ value",
			collection.ErrInvalidQuery,
		)
	}
	switch filter.Values[0] {
	case "", "all", "my_queue":
		return nil, nil
	case "overdue":
		return sq.Or{
			sq.And{
				sq.Expr("shipment_sla_due_at < CURRENT_TIMESTAMP"),
				sq.NotEq{"shipment_status": "delivered"},
			},
			sq.And{
				sq.Expr("issue_sla_due_at < CURRENT_TIMESTAMP"),
				sq.Eq{"exception_status": []string{"open", "escalated"}},
			},
		}, nil
	case "delivery_issues":
		return sq.Eq{"shipment_status": "delivery_issue"}, nil
	case "settlement_pending":
		return sq.Eq{"settlement_status": "pending"}, nil
	case "finance_review":
		return sq.Or{
			sq.Eq{"settlement_status": []string{"pending", "disputed"}},
			sq.Lt{"realized_margin_amount": 0},
			sq.Gt{"issue_cost_amount": 0},
		}, nil
	default:
		return nil, fmt.Errorf(
			"%w: unsupported queue view %q",
			collection.ErrInvalidQuery,
			filter.Values[0],
		)
	}
}
