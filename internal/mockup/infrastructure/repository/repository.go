// Package repository stores templates, designs, revisions and jobs in Postgres.
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
	"go.uber.org/fx"

	"github.com/tuannm99/podzone/internal/mockup/domain"
	"github.com/tuannm99/podzone/pkg/collection"
)

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

type Repository struct {
	db *sqlx.DB
}

var _ domain.Repository = (*Repository)(nil)

type Params struct {
	fx.In
	DB *sqlx.DB `name:"sql-mockup"`
}

func New(p Params) *Repository { return &Repository{db: p.DB} }

func (r *Repository) inTx(ctx context.Context, work func(tx *sqlx.Tx) error) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func execBuilder(ctx context.Context, db sqlx.ExecerContext, builder sq.Sqlizer) (int64, error) {
	query, args, err := builder.ToSql()
	if err != nil {
		return 0, err
	}
	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func selectBuilder(ctx context.Context, db sqlx.QueryerContext, out any, builder sq.Sqlizer) error {
	query, args, err := builder.ToSql()
	if err != nil {
		return err
	}
	return sqlx.SelectContext(ctx, db, out, query, args...)
}

func getBuilder(ctx context.Context, db sqlx.QueryerContext, out any, builder sq.Sqlizer) error {
	query, args, err := builder.ToSql()
	if err != nil {
		return err
	}
	return sqlx.GetContext(ctx, db, out, query, args...)
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}

func inScope(scope domain.Scope) sq.Eq {
	return sq.Eq{"tenant_id": scope.TenantID, "store_id": scope.StoreID}
}

// selectPage reads the rows of one page and the number of all rows.
func selectPage[Row any](
	ctx context.Context,
	db sqlx.QueryerContext,
	table string,
	columns []string,
	query collection.Query,
	where []sq.Sqlizer,
	orderBy string,
) ([]Row, int64, error) {
	count := psql.Select("COUNT(*)").From(table)
	page := psql.Select(columns...).From(table)
	for _, predicate := range where {
		count = count.Where(predicate)
		page = page.Where(predicate)
	}
	var total int64
	if err := getBuilder(ctx, db, &total, count); err != nil {
		return nil, 0, err
	}
	var rows []Row
	page = page.OrderBy(orderBy, "id").Limit(uint64(query.PageSize)).Offset(uint64(query.Offset()))
	if err := selectBuilder(ctx, db, &rows, page); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func toJSON(value any) (string, error) {
	encoded, err := json.Marshal(value)
	return string(encoded), err
}
