package repository

import (
	"context"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"

	"github.com/tuannm99/podzone/internal/mockup/domain"
)

const cleanupBatch = 100

func (r *Repository) RemoveUploads(
	ctx context.Context,
	before time.Time,
	remove domain.RemoveObjects,
) (int, error) {
	return r.removeBatch(ctx, remove, `
		SELECT id, upload_key AS key FROM designs
		WHERE upload_key <> '' AND created_at < $1 AND status <> 'checking'
		ORDER BY created_at LIMIT $2
		FOR UPDATE SKIP LOCKED`, before,
		func(tx *sqlx.Tx, ids []string) error {
			if _, err := execBuilder(ctx, tx, psql.Delete("designs").Where(sq.Eq{
				"id": ids, "status": []string{domain.DesignUploading, domain.DesignRejected},
			})); err != nil {
				return err
			}
			_, err := execBuilder(ctx, tx, psql.Update("designs").Set("upload_key", "").Where(sq.Eq{"id": ids}))
			return err
		})
}

func (r *Repository) RemoveRenders(
	ctx context.Context,
	before time.Time,
	remove domain.RemoveObjects,
) (int, error) {
	return r.removeBatch(ctx, remove, `
		SELECT id, result_key AS key FROM render_jobs jobs
		WHERE kind <> 'check' AND status IN ('done', 'failed') AND updated_at < $1
			AND NOT EXISTS (
				SELECT 1 FROM revision_renders links
				JOIN design_revisions revisions ON revisions.id = links.revision_id
				WHERE links.job_id = jobs.id AND revisions.kept_at IS NOT NULL
			)
		ORDER BY updated_at LIMIT $2
		FOR UPDATE OF jobs SKIP LOCKED`, before,
		func(tx *sqlx.Tx, ids []string) error {
			_, err := execBuilder(ctx, tx, psql.Delete("render_jobs").Where(sq.Eq{"id": ids}))
			return err
		})
}

func (r *Repository) removeBatch(
	ctx context.Context,
	remove domain.RemoveObjects,
	query string,
	before time.Time,
	forget func(tx *sqlx.Tx, ids []string) error,
) (int, error) {
	removed := 0
	err := r.inTx(ctx, func(tx *sqlx.Tx) error {
		var rows []struct {
			ID  string `db:"id"`
			Key string `db:"key"`
		}
		if err := tx.SelectContext(ctx, &rows, query, before, cleanupBatch); err != nil || len(rows) == 0 {
			return err
		}
		ids, keys := make([]string, 0, len(rows)), make([]string, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
			if row.Key != "" {
				keys = append(keys, row.Key)
			}
		}
		if err := remove(ctx, keys); err != nil {
			return err
		}
		removed = len(rows)
		return forget(tx, ids)
	})
	if err != nil {
		return 0, err
	}
	return removed, nil
}
