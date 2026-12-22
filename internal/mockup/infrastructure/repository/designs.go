package repository

import (
	"context"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"

	"github.com/tuannm99/podzone/internal/mockup/domain"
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
}

func (row designRow) toDomain() domain.Design {
	return domain.Design{
		ID:        row.ID,
		Scope:     domain.Scope{TenantID: row.TenantID, StoreID: row.StoreID},
		Name:      row.Name,
		Status:    row.Status,
		Error:     row.Error,
		UploadKey: row.UploadKey,
		Bytes:     row.UploadBytes,
		Image: domain.DesignImage{
			Key: row.ImageKey, PreviewKey: row.PreviewKey, SHA256: row.SHA256, Width: row.Width, Height: row.Height,
			PreviewWidth: row.PreviewWidth, PreviewHeight: row.PreviewHeight,
		},
		CreatedAt: row.CreatedAt,
	}
}

func (r *Repository) CreateDesign(ctx context.Context, design domain.Design) error {
	_, err := execBuilder(ctx, r.db, psql.Insert("designs").
		Columns("id", "tenant_id", "store_id", "name", "status", "upload_key", "upload_bytes", "created_at").
		Values(
			design.ID, design.Scope.TenantID, design.Scope.StoreID, design.Name, design.Status,
			design.UploadKey, design.Bytes, design.CreatedAt,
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

func (r *Repository) ListReadyDesigns(
	ctx context.Context,
	scope domain.Scope,
	query collection.Query,
) (collection.Page[domain.Design], error) {
	query, where, orderBy, err := designSpec.Compile(
		query, inScope(scope), sq.Eq{"status": domain.DesignReady},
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

func (r *Repository) StartCheck(ctx context.Context, job domain.Job, maxWaiting int) error {
	return r.inTx(ctx, func(tx *sqlx.Tx) error {
		started, err := execBuilder(ctx, tx, psql.Update("designs").
			Set("status", domain.DesignChecking).
			Where(inScope(job.Scope)).
			Where(sq.Eq{"id": job.DesignID, "status": domain.DesignUploading}))
		if err != nil || started == 0 {
			return err
		}
		return queueJobs(ctx, tx, job.Scope.TenantID, maxWaiting, func() error {
			_, err := insertJob(ctx, tx, job)
			return err
		})
	})
}

func (r *Repository) FinishCheck(ctx context.Context, job domain.Job, design domain.Design) error {
	return r.inTx(ctx, func(tx *sqlx.Tx) error {
		if err := finishJob(ctx, tx, job); err != nil {
			return err
		}
		image := design.Image
		_, err := execBuilder(ctx, tx, psql.Update("designs").
			Set("status", design.Status).
			Set("error", design.Error).
			Set("image_key", image.Key).
			Set("preview_key", image.PreviewKey).
			Set("sha256", image.SHA256).
			Set("width", image.Width).
			Set("height", image.Height).
			Set("preview_width", image.PreviewWidth).
			Set("preview_height", image.PreviewHeight).
			Where(sq.Eq{"id": design.ID, "status": domain.DesignChecking}))
		return err
	})
}
