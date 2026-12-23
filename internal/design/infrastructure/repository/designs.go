package repository

import (
	"context"
	"database/sql"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/tuannm99/podzone/internal/design/domain"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/collection/sqlspec"
)

var designSpec = sqlspec.Spec{
	Entity:      "design",
	DefaultSort: "createdAt",
	SearchOrder: []string{"name"},
	Fields: map[string]sqlspec.Field{
		"name":      {Column: "name", Kind: sqlspec.KindText},
		"createdAt": {Column: "created_at"},
	},
}

type designRow struct {
	ID            string    `db:"id"`
	TenantID      string    `db:"tenant_id"`
	StoreID       string    `db:"store_id"`
	Name          string    `db:"name"`
	Status        string    `db:"status"`
	Drawn         bool      `db:"drawn"`
	Error         string    `db:"error"`
	UploadKey     string    `db:"upload_key"`
	UploadBytes   int64     `db:"upload_bytes"`
	ImageKey      string    `db:"image_key"`
	PreviewKey    string    `db:"preview_key"`
	SHA256        string    `db:"sha256"`
	Width         int       `db:"width"`
	Height        int       `db:"height"`
	PreviewWidth  int       `db:"preview_width"`
	PreviewHeight int       `db:"preview_height"`
	CreatedAt     time.Time `db:"created_at"`

	Attempts   int          `db:"check_attempts"`
	CheckAt    time.Time    `db:"check_at"`
	LeaseToken string       `db:"lease_token"`
	CheckedAt  sql.NullTime `db:"checked_at"`
}

func (row designRow) toDomain() domain.Design {
	return domain.Design{
		ID:        row.ID,
		Scope:     domain.Scope{TenantID: row.TenantID, StoreID: row.StoreID},
		Name:      row.Name,
		Status:    row.Status,
		Drawn:     row.Drawn,
		Error:     row.Error,
		UploadKey: row.UploadKey,
		Bytes:     row.UploadBytes,
		Image: domain.DesignImage{
			Key: row.ImageKey, PreviewKey: row.PreviewKey, SHA256: row.SHA256, Width: row.Width, Height: row.Height,
			PreviewWidth: row.PreviewWidth, PreviewHeight: row.PreviewHeight,
		},
		CreatedAt:  row.CreatedAt,
		Attempts:   row.Attempts,
		LeaseToken: row.LeaseToken,
	}
}

func (r *Repository) CreateDesign(ctx context.Context, design domain.Design) error {
	_, err := execBuilder(ctx, r.db, psql.Insert("designs").
		Columns("id", "tenant_id", "store_id", "name", "status", "upload_key", "upload_bytes", "drawn", "created_at").
		Values(
			design.ID, design.Scope.TenantID, design.Scope.StoreID, design.Name, design.Status,
			design.UploadKey, design.Bytes, design.Drawn, design.CreatedAt,
		))
	return err
}

func (r *Repository) GetDesign(ctx context.Context, scope domain.Scope, id string) (*domain.Design, error) {
	var row designRow
	err := getBuilder(ctx, r.db, &row,
		psql.Select("*").From("designs").Where(inScope(scope)).Where(sq.Eq{"id": id}))
	if err != nil {
		return nil, notFound(err)
	}
	design := row.toDomain()
	return &design, nil
}

func (r *Repository) GetReadyDesigns(
	ctx context.Context,
	scope domain.Scope,
	ids []string,
) (map[string]domain.Design, error) {
	designs := make(map[string]domain.Design, len(ids))
	if len(ids) == 0 {
		return designs, nil
	}
	var rows []designRow
	err := selectBuilder(ctx, r.db, &rows, psql.Select("*").From("designs").
		Where(inScope(scope)).Where(sq.Eq{"id": ids, "status": domain.DesignReady}))
	for _, row := range rows {
		designs[row.ID] = row.toDomain()
	}
	return designs, err
}

func (r *Repository) ListReadyDesigns(
	ctx context.Context,
	scope domain.Scope,
	query collection.Query,
) (collection.Page[domain.Design], error) {
	query, where, orderBy, err := designSpec.Compile(
		query, inScope(scope), sq.Eq{"status": domain.DesignReady, "drawn": false},
	)
	if err != nil {
		return collection.Page[domain.Design]{}, err
	}
	rows, total, err := selectPage[designRow](ctx, r.db, "designs", []string{"*"}, query, where, orderBy)
	if err != nil {
		return collection.Page[domain.Design]{}, err
	}
	designs := make([]domain.Design, 0, len(rows))
	for _, row := range rows {
		designs = append(designs, row.toDomain())
	}
	return collection.NewPage(designs, total, query), nil
}
