package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/tuannm99/podzone/internal/design/domain"
)

const (
	// The pause grows with each attempt.
	retryPause   = 5 * time.Second
	cleanupBatch = 100

	checkFailed = "the file could not be checked; upload it again"
)

func (r *Repository) StartCheck(ctx context.Context, scope domain.Scope, id string, maxWaiting int) error {
	return r.inTx(ctx, func(tx *sqlx.Tx) error {
		// Requests at the same time must not pass the limit together.
		if _, err := tx.ExecContext(
			ctx, `SELECT pg_advisory_xact_lock(hashtextextended('design-checks:' || $1, 0))`, scope.TenantID,
		); err != nil {
			return err
		}
		started, err := execBuilder(ctx, tx, psql.Update("designs").
			Set("status", domain.DesignChecking).
			Set("check_at", sq.Expr("NOW()")).
			Where(inScope(scope)).Where(sq.Eq{"id": id, "status": domain.DesignUploading}))
		if err != nil || started == 0 {
			return err
		}
		var waiting int
		if err := getBuilder(ctx, tx, &waiting, psql.Select("COUNT(*)").From("designs").
			Where(sq.Eq{"tenant_id": scope.TenantID, "status": domain.DesignChecking})); err != nil {
			return err
		}
		if waiting > maxWaiting {
			return &domain.ExhaustedError{Message: fmt.Sprintf(
				"this workspace has %d files waiting for their check; try again when they are done", waiting-1,
			)}
		}
		return nil
	})
}

func (r *Repository) ClaimCheck(ctx context.Context, lease time.Duration) (*domain.Design, error) {
	// Their workers stopped without a word, probably for lack of memory.
	if _, err := r.db.ExecContext(ctx, `
		UPDATE designs SET status = 'rejected', error = $1, lease_token = ''
		WHERE status = 'checking' AND check_at <= NOW() AND check_attempts >= $2`,
		checkFailed, domain.MaxCheckAttempts); err != nil {
		return nil, err
	}
	var row designRow
	err := r.db.GetContext(ctx, &row, `
		UPDATE designs SET
			check_attempts = check_attempts + 1, lease_token = $1, checked_at = clock_timestamp(),
			check_at = NOW() + $2 * INTERVAL '1 millisecond'
		WHERE id = (
			SELECT waiting.id FROM designs waiting
			WHERE waiting.status = 'checking' AND waiting.check_at <= NOW()
			ORDER BY
				(SELECT MAX(checked_at) FROM designs others WHERE others.tenant_id = waiting.tenant_id) NULLS FIRST,
				waiting.created_at, waiting.id
			LIMIT 1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING *`, uuid.NewString(), lease.Milliseconds())
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	design := row.toDomain()
	return &design, nil
}

// updateLeased changes the design only while the lease of the caller lasts.
func (r *Repository) updateLeased(ctx context.Context, design domain.Design, values map[string]any) error {
	updated, err := execBuilder(ctx, r.db, psql.Update("designs").SetMap(values).
		Where(sq.Eq{"id": design.ID, "lease_token": design.LeaseToken, "status": domain.DesignChecking}))
	if err == nil && updated == 0 {
		return domain.ErrLeaseLost
	}
	return err
}

func after(pause time.Duration) sq.Sqlizer {
	return sq.Expr("NOW() + ? * INTERVAL '1 millisecond'", pause.Milliseconds())
}

func (r *Repository) RenewLease(ctx context.Context, design domain.Design, lease time.Duration) error {
	return r.updateLeased(ctx, design, map[string]any{"check_at": after(lease)})
}

func (r *Repository) FinishCheck(ctx context.Context, design domain.Design) error {
	image := design.Image
	return r.updateLeased(ctx, design, map[string]any{
		"status": design.Status, "error": design.Error, "lease_token": "",
		"image_key": image.Key, "preview_key": image.PreviewKey, "sha256": image.SHA256,
		"width": image.Width, "height": image.Height,
		"preview_width": image.PreviewWidth, "preview_height": image.PreviewHeight,
	})
}

func (r *Repository) RetryCheck(ctx context.Context, design domain.Design) error {
	if design.Attempts >= domain.MaxCheckAttempts {
		return r.updateLeased(ctx, design, map[string]any{
			"status": domain.DesignRejected, "error": checkFailed, "lease_token": "",
		})
	}
	return r.updateLeased(ctx, design, map[string]any{
		"check_at": after(time.Duration(design.Attempts) * retryPause), "lease_token": "",
	})
}

func (r *Repository) RemoveUploads(
	ctx context.Context,
	before time.Time,
	remove domain.RemoveObjects,
) (int, error) {
	removed := 0
	err := r.inTx(ctx, func(tx *sqlx.Tx) error {
		var rows []designRow
		if err := tx.SelectContext(ctx, &rows, `
			SELECT * FROM designs
			WHERE upload_key <> '' AND created_at < $1 AND status <> 'checking'
			ORDER BY created_at LIMIT $2
			FOR UPDATE SKIP LOCKED`, before, cleanupBatch); err != nil || len(rows) == 0 {
			return err
		}
		ids, keys := make([]string, 0, len(rows)), make([]string, 0, len(rows))
		for _, row := range rows {
			ids, keys = append(ids, row.ID), append(keys, row.UploadKey)
			if row.Drawn && row.ImageKey != "" {
				keys = append(keys, row.ImageKey, row.PreviewKey)
			}
		}
		if err := remove(ctx, keys); err != nil {
			return err
		}
		if _, err := execBuilder(ctx, tx, psql.Delete("designs").Where(sq.Eq{"id": ids}).Where(sq.Or{
			sq.Eq{"status": []string{domain.DesignUploading, domain.DesignRejected}}, sq.Eq{"drawn": true},
		})); err != nil {
			return err
		}
		removed = len(rows)
		_, err := execBuilder(ctx, tx, psql.Update("designs").Set("upload_key", "").Where(sq.Eq{"id": ids}))
		return err
	})
	if err != nil {
		return 0, err
	}
	return removed, nil
}
