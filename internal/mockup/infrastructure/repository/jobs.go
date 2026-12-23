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

	"github.com/tuannm99/podzone/internal/mockup/domain"
)

const (
	// The pause grows with each attempt.
	retryPause = 5 * time.Second

	checkFailed = "the file could not be checked; upload it again"
)

var jobColumns = []string{
	"id", "tenant_id", "store_id", "kind", "input_hash", "design_id", "COALESCE(revision_id, '') AS revision_id",
	"side", "color", "scene", "status", "attempts", "lease_token", "result_key", "error",
}

type jobRow struct {
	ID         string `db:"id"`
	TenantID   string `db:"tenant_id"`
	StoreID    string `db:"store_id"`
	Kind       string `db:"kind"`
	InputHash  string `db:"input_hash"`
	DesignID   string `db:"design_id"`
	RevisionID string `db:"revision_id"`
	Side       string `db:"side"`
	Color      string `db:"color"`
	Scene      string `db:"scene"`
	Status     string `db:"status"`
	Attempts   int    `db:"attempts"`
	LeaseToken string `db:"lease_token"`
	ResultKey  string `db:"result_key"`
	Error      string `db:"error"`
}

func (row jobRow) toDomain() domain.Job {
	return domain.Job{
		ID:         row.ID,
		Scope:      domain.Scope{TenantID: row.TenantID, StoreID: row.StoreID},
		Kind:       row.Kind,
		InputHash:  row.InputHash,
		DesignID:   row.DesignID,
		RevisionID: row.RevisionID,
		Side:       row.Side,
		Color:      row.Color,
		Scene:      row.Scene,
		Status:     row.Status,
		Attempts:   row.Attempts,
		LeaseToken: row.LeaseToken,
		ResultKey:  row.ResultKey,
		Error:      row.Error,
	}
}

func (r *Repository) QueueRenders(
	ctx context.Context,
	revision domain.Revision,
	jobs []domain.Job,
	maxWaiting int,
) error {
	return r.inTx(ctx, func(tx *sqlx.Tx) error {
		return queueJobs(ctx, tx, revision.Scope.TenantID, maxWaiting, func() error {
			for _, job := range jobs {
				id, err := insertJob(ctx, tx, job)
				if err != nil {
					return err
				}
				if _, err := execBuilder(ctx, tx, psql.Insert("revision_renders").
					Columns("revision_id", "job_id", "tenant_id", "store_id").
					Values(revision.ID, id, revision.Scope.TenantID, revision.Scope.StoreID).
					Suffix("ON CONFLICT DO NOTHING")); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

// queueJobs keeps the workspace under its limit while requests run at the same time.
func queueJobs(ctx context.Context, tx *sqlx.Tx, tenantID string, maxWaiting int, add func() error) error {
	if _, err := tx.ExecContext(
		ctx, `SELECT pg_advisory_xact_lock(hashtextextended('mockup-jobs:' || $1, 0))`, tenantID,
	); err != nil {
		return err
	}
	before, err := countWaiting(ctx, tx, tenantID)
	if err != nil {
		return err
	}
	if err := add(); err != nil {
		return err
	}
	after, err := countWaiting(ctx, tx, tenantID)
	if err != nil {
		return err
	}
	if after > before && after > maxWaiting {
		return &domain.ExhaustedError{Message: fmt.Sprintf(
			"this workspace has %d images waiting, and at most %d may wait; try again when they are done",
			before, maxWaiting,
		)}
	}
	return nil
}

func countWaiting(ctx context.Context, tx *sqlx.Tx, tenantID string) (int, error) {
	var count int
	err := tx.GetContext(ctx, &count,
		`SELECT COUNT(*) FROM render_jobs WHERE tenant_id = $1 AND status IN ('queued', 'running')`, tenantID)
	return count, err
}

// insertJob returns the id of the existing job when there is one.
func insertJob(ctx context.Context, tx *sqlx.Tx, job domain.Job) (string, error) {
	var id string
	err := tx.GetContext(ctx, &id, `
		INSERT INTO render_jobs AS jobs (
			id, tenant_id, store_id, kind, input_hash, design_id, revision_id, side, color, scene, status
		) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10, 'queued')
		ON CONFLICT (tenant_id, input_hash) DO UPDATE SET
			updated_at   = NOW(),
			status       = CASE jobs.status WHEN 'failed' THEN 'queued' ELSE jobs.status END,
			attempts     = CASE jobs.status WHEN 'failed' THEN 0 ELSE jobs.attempts END,
			available_at = CASE jobs.status WHEN 'failed' THEN NOW() ELSE jobs.available_at END,
			error        = CASE jobs.status WHEN 'failed' THEN '' ELSE jobs.error END
		RETURNING id`,
		job.ID, job.Scope.TenantID, job.Scope.StoreID, job.Kind, job.InputHash, job.DesignID, job.RevisionID,
		job.Side, job.Color, job.Scene,
	)
	return id, err
}

func (r *Repository) RendersOf(
	ctx context.Context,
	revisionIDs []string,
) (map[string][]domain.Job, error) {
	var rows []struct {
		jobRow
		LinkedRevisionID string `db:"linked_revision_id"`
	}
	columns := make([]string, 0, len(jobColumns)+1)
	columns = append(columns, "links.revision_id AS linked_revision_id")
	for _, column := range jobColumns {
		if column == "COALESCE(revision_id, '') AS revision_id" {
			column = "COALESCE(jobs.revision_id, '') AS revision_id"
		} else {
			column = "jobs." + column
		}
		columns = append(columns, column)
	}
	if err := selectBuilder(ctx, r.db, &rows, psql.Select(columns...).
		From("revision_renders links").
		Join("render_jobs jobs ON jobs.id = links.job_id").
		Where(sq.Eq{"links.revision_id": revisionIDs}).
		OrderBy("jobs.kind", "jobs.side", "jobs.scene", "jobs.color")); err != nil {
		return nil, err
	}
	out := make(map[string][]domain.Job, len(revisionIDs))
	for _, row := range rows {
		out[row.LinkedRevisionID] = append(out[row.LinkedRevisionID], row.toDomain())
	}
	return out, nil
}

func (r *Repository) ClaimJob(ctx context.Context, lease time.Duration) (*domain.Job, error) {
	for {
		var claimed *domain.Job
		found := false
		err := r.inTx(ctx, func(tx *sqlx.Tx) error {
			job, err := nextJob(ctx, tx)
			if err != nil || job == nil {
				return err
			}
			found = true
			if job.Attempts >= domain.MaxJobAttempts {
				// Its workers stopped without a word, probably for lack of memory.
				return failForGood(ctx, tx, *job, "the worker stopped while it made this image")
			}
			job.LeaseToken = uuid.NewString()
			if err := tx.GetContext(ctx, &job.Attempts, `
				UPDATE render_jobs SET
					status = 'running', attempts = attempts + 1, lease_token = $2, updated_at = NOW(),
					available_at = NOW() + $3 * INTERVAL '1 millisecond'
				WHERE id = $1
				RETURNING attempts`, job.ID, job.LeaseToken, lease.Milliseconds()); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO render_turns (tenant_id, last_taken_at) VALUES ($1, clock_timestamp())
				ON CONFLICT (tenant_id) DO UPDATE SET last_taken_at = EXCLUDED.last_taken_at`,
				job.Scope.TenantID); err != nil {
				return err
			}
			job.Status = domain.JobRunning
			claimed = job
			return nil
		})
		if err != nil {
			return nil, err
		}
		if claimed != nil || !found {
			return claimed, nil
		}
	}
}

// nextJob takes the workspace that has waited longest, and its checks first, because
// somebody is looking at the upload.
func nextJob(ctx context.Context, tx *sqlx.Tx) (*domain.Job, error) {
	var row jobRow
	err := tx.GetContext(ctx, &row, `
		SELECT jobs.id, jobs.tenant_id, jobs.store_id, jobs.kind, jobs.input_hash, jobs.design_id,
			COALESCE(jobs.revision_id, '') AS revision_id, jobs.side, jobs.color, jobs.scene, jobs.status,
			jobs.attempts, jobs.lease_token, jobs.result_key, jobs.error
		FROM render_jobs jobs
		LEFT JOIN render_turns turns ON turns.tenant_id = jobs.tenant_id
		WHERE jobs.status IN ('queued', 'running') AND jobs.available_at <= NOW()
		ORDER BY turns.last_taken_at NULLS FIRST, jobs.kind = 'check' DESC, jobs.created_at, jobs.id
		LIMIT 1
		FOR UPDATE OF jobs SKIP LOCKED`)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	job := row.toDomain()
	return &job, nil
}

func leasedJob(job domain.Job) sq.Eq {
	return sq.Eq{"id": job.ID, "lease_token": job.LeaseToken, "status": domain.JobRunning}
}

func oneLeased(updated int64, err error) error {
	if err == nil && updated == 0 {
		return domain.ErrLeaseLost
	}
	return err
}

func (r *Repository) RenewLease(ctx context.Context, job domain.Job, lease time.Duration) error {
	return oneLeased(execBuilder(ctx, r.db, psql.Update("render_jobs").
		Set("available_at", sq.Expr("NOW() + ? * INTERVAL '1 millisecond'", lease.Milliseconds())).
		Where(leasedJob(job))))
}

func (r *Repository) FinishRender(ctx context.Context, job domain.Job) error {
	return finishJob(ctx, r.db, job)
}

func finishJob(ctx context.Context, db sqlx.ExecerContext, job domain.Job) error {
	return oneLeased(execBuilder(ctx, db, psql.Update("render_jobs").
		Set("status", domain.JobDone).
		Set("result_key", job.ResultKey).
		Set("error", "").
		Set("lease_token", "").
		Set("updated_at", sq.Expr("NOW()")).
		Where(leasedJob(job))))
}

func (r *Repository) FailJob(ctx context.Context, job domain.Job, reason string, retry bool) error {
	return r.inTx(ctx, func(tx *sqlx.Tx) error {
		if retry && job.Attempts < domain.MaxJobAttempts {
			pause := time.Duration(job.Attempts) * retryPause
			return oneLeased(execBuilder(ctx, tx, psql.Update("render_jobs").
				Set("status", domain.JobQueued).
				Set("available_at", sq.Expr("NOW() + ? * INTERVAL '1 millisecond'", pause.Milliseconds())).
				Set("lease_token", "").
				Set("error", reason).
				Set("updated_at", sq.Expr("NOW()")).
				Where(leasedJob(job))))
		}
		return failForGood(ctx, tx, job, reason)
	})
}

func failForGood(ctx context.Context, tx *sqlx.Tx, job domain.Job, reason string) error {
	if err := oneLeased(execBuilder(ctx, tx, psql.Update("render_jobs").
		Set("status", domain.JobFailed).
		Set("lease_token", "").
		Set("error", reason).
		Set("updated_at", sq.Expr("NOW()")).
		Where(leasedJob(job)))); err != nil {
		return err
	}
	if job.Kind != domain.JobCheck {
		return nil
	}
	_, err := execBuilder(ctx, tx, psql.Update("designs").
		Set("status", domain.DesignRejected).
		Set("error", checkFailed).
		Where(sq.Eq{"id": job.DesignID, "status": domain.DesignChecking}))
	return err
}
