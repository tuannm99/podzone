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

var revisionSpec = sqlspec.Spec{
	Entity:      "revision",
	DefaultSort: "createdAt",
	Fields: map[string]sqlspec.Field{
		"createdAt": {Column: "created_at"},
	},
}

var revisionColumns = []string{"id", "tenant_id", "store_id", "product_id", "template_id", "created_at"}

type revisionRow struct {
	ID         string    `db:"id"`
	TenantID   string    `db:"tenant_id"`
	StoreID    string    `db:"store_id"`
	ProductID  string    `db:"product_id"`
	TemplateID string    `db:"template_id"`
	CreatedAt  time.Time `db:"created_at"`
}

var placementColumns = []string{
	"revision_id", "side", "design_id", "center_x_mm", "center_y_mm", "width_mm", "rotation_degrees", "dpi",
	"art_name", "art_key", "art_preview_key", "art_sha256", "art_width", "art_height", "art_preview_width",
	"art_preview_height",
}

type placementRow struct {
	RevisionID      string  `db:"revision_id"`
	Side            string  `db:"side"`
	DesignID        string  `db:"design_id"`
	CenterXMM       float64 `db:"center_x_mm"`
	CenterYMM       float64 `db:"center_y_mm"`
	WidthMM         float64 `db:"width_mm"`
	RotationDegrees float64 `db:"rotation_degrees"`
	DPI             float64 `db:"dpi"`

	ArtName          string `db:"art_name"`
	ArtKey           string `db:"art_key"`
	ArtPreviewKey    string `db:"art_preview_key"`
	ArtSHA256        string `db:"art_sha256"`
	ArtWidth         int    `db:"art_width"`
	ArtHeight        int    `db:"art_height"`
	ArtPreviewWidth  int    `db:"art_preview_width"`
	ArtPreviewHeight int    `db:"art_preview_height"`
}

func (r *Repository) CreateRevision(ctx context.Context, revision domain.Revision) error {
	return r.inTx(ctx, func(tx *sqlx.Tx) error {
		scope := revision.Scope
		if _, err := execBuilder(ctx, tx, psql.Insert("design_revisions").
			Columns(revisionColumns...).
			Values(
				revision.ID, scope.TenantID, scope.StoreID, revision.ProductID, revision.TemplateID,
				revision.CreatedAt,
			)); err != nil {
			return err
		}
		insert := psql.Insert("design_placements").
			Columns("tenant_id", "store_id", "position").Columns(placementColumns...)
		for position, placement := range revision.Placements {
			art := placement.Art
			insert = insert.Values(
				scope.TenantID, scope.StoreID, position,
				revision.ID, placement.Side, placement.DesignID, placement.CenterXMM, placement.CenterYMM,
				placement.WidthMM, placement.RotationDegrees, placement.DPI,
				art.Name, art.Key, art.PreviewKey, art.SHA256, art.Width, art.Height, art.PreviewWidth,
				art.PreviewHeight,
			)
		}
		_, err := execBuilder(ctx, tx, insert)
		return err
	})
}

func (r *Repository) GetRevision(
	ctx context.Context,
	scope domain.Scope,
	id string,
) (*domain.Revision, error) {
	var row revisionRow
	err := getBuilder(ctx, r.db, &row, psql.Select(revisionColumns...).From("design_revisions").
		Where(inScope(scope)).Where(sq.Eq{"id": id}))
	if err != nil {
		return nil, notFound(err)
	}
	revisions, err := r.withPlacements(ctx, []revisionRow{row})
	if err != nil {
		return nil, err
	}
	return &revisions[0], nil
}

func (r *Repository) ListRevisions(
	ctx context.Context,
	scope domain.Scope,
	productID string,
	query collection.Query,
) (collection.Page[domain.Revision], error) {
	query, where, orderBy, err := revisionSpec.Compile(query, inScope(scope), sq.Eq{"product_id": productID})
	if err != nil {
		return collection.Page[domain.Revision]{}, err
	}
	rows, total, err := selectPage[revisionRow](
		ctx, r.db, "design_revisions", revisionColumns, query, where, orderBy,
	)
	if err != nil {
		return collection.Page[domain.Revision]{}, err
	}
	revisions, err := r.withPlacements(ctx, rows)
	if err != nil {
		return collection.Page[domain.Revision]{}, err
	}
	return collection.NewPage(revisions, total, query), nil
}

func (r *Repository) withPlacements(ctx context.Context, rows []revisionRow) ([]domain.Revision, error) {
	revisions := make([]domain.Revision, len(rows))
	byID := make(map[string]*domain.Revision, len(rows))
	ids := make([]string, len(rows))
	for index, row := range rows {
		revisions[index] = domain.Revision{
			ID:         row.ID,
			Scope:      domain.Scope{TenantID: row.TenantID, StoreID: row.StoreID},
			ProductID:  row.ProductID,
			TemplateID: row.TemplateID,
			CreatedAt:  row.CreatedAt,
		}
		byID[row.ID] = &revisions[index]
		ids[index] = row.ID
	}
	var placements []placementRow
	if err := selectBuilder(ctx, r.db, &placements, psql.Select(placementColumns...).
		From("design_placements").Where(sq.Eq{"revision_id": ids}).OrderBy("position")); err != nil {
		return nil, err
	}
	for _, row := range placements {
		revision := byID[row.RevisionID]
		revision.Placements = append(revision.Placements, domain.Placement{
			Side: row.Side, DesignID: row.DesignID, CenterXMM: row.CenterXMM, CenterYMM: row.CenterYMM,
			WidthMM: row.WidthMM, RotationDegrees: row.RotationDegrees, DPI: row.DPI,
			Art: domain.Art{
				Name: row.ArtName, Key: row.ArtKey, PreviewKey: row.ArtPreviewKey, SHA256: row.ArtSHA256,
				Width: row.ArtWidth, Height: row.ArtHeight,
				PreviewWidth: row.ArtPreviewWidth, PreviewHeight: row.ArtPreviewHeight,
			},
		})
	}
	return revisions, nil
}

func (r *Repository) KeepRevision(ctx context.Context, scope domain.Scope, id string, images int) error {
	return r.inTx(ctx, func(tx *sqlx.Tx) error {
		// The new time also stops a cleanup that has already read the old one.
		left, err := execBuilder(ctx, tx, psql.Update("render_jobs").
			Set("updated_at", sq.Expr("NOW()")).
			Where(inScope(scope)).
			Where(sq.Expr("id IN (SELECT job_id FROM revision_renders WHERE revision_id = ?)", id)))
		if err != nil {
			return err
		}
		if left < int64(images) {
			return domain.ErrNotFound
		}
		_, err = execBuilder(ctx, tx, psql.Update("design_revisions").
			Set("kept_at", sq.Expr("COALESCE(kept_at, NOW())")).
			Where(inScope(scope)).Where(sq.Eq{"id": id}))
		return err
	})
}
