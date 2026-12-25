// Package history keeps the databases of workspaces from growing for ever: old months of the history of records go to
// the storage. metap does the work, and tenant-manager, to whom the tables belong, removes a month once it is there.
// See docs/09-pzep/PZEP-0068-data-for-years.md.
package history

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/audit"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/metap-org/metap/pkg/storage"
	"github.com/metap-org/metap/pkg/tenancy"
)

const (
	jobArchive = "history.archive"

	// Back is how long a month that somebody asked for stays.
	Back = 30 * 24 * time.Hour
)

// Service moves history.
type Service struct {
	Databases *tenancy.Router
	Files     storage.ObjectStore
	// Months is how many full months stay in the database. With 0 nothing goes away.
	Months int
}

// Jobs are the handlers for metap.
func (s *Service) Jobs() map[string]queue.Handler {
	return map[string]queue.Handler{jobArchive: {
		Run: func(ctx context.Context, asked queue.Job) error {
			return queue.WaitIfAway(s.archive(ctx, asked.Tenant))
		},
		// It goes on where it stopped, so a year of a large workspace may take several.
		MaxAttempts: 5, Timeout: 30 * time.Minute,
	}}
}

// Schedules is the job of each workspace, at night in Vietnam.
func Schedules() []queue.Schedule {
	return []queue.Schedule{{Kind: jobArchive, Cron: "37 18 * * *", Over: 2 * time.Hour}}
}

func (s *Service) archive(ctx context.Context, workspace uuid.UUID) error {
	if s.Months <= 0 {
		return nil
	}
	pool, err := s.Databases.PoolFor(ctx, workspace)
	if err != nil {
		return err
	}
	entries, err := audit.Archive(ctx, pool, s.Files, workspace, audit.MonthsAgo(time.Now(), s.Months))
	if entries > 0 {
		slog.InfoContext(ctx, "history: stored", "workspace", workspace, "entries", entries)
	}
	return err
}

// Restore puts a month of a workspace back for Back, such as "2026-01". It returns how many entries came.
func (s *Service) Restore(ctx context.Context, workspace uuid.UUID, month string) (int64, error) {
	from, err := time.Parse("2006-01", month)
	if err != nil {
		return 0, fmt.Errorf("%q is no month such as 2026-01", month)
	}
	pool, err := s.Databases.PoolFor(ctx, workspace)
	if err != nil {
		return 0, err
	}
	return audit.RestoreArchived(ctx, pool, s.Files, workspace, from, from.AddDate(0, 1, 0), time.Now().Add(Back))
}

// Check reads all that a workspace has in the storage, and tells how many entries are there and unchanged.
func (s *Service) Check(ctx context.Context, workspace uuid.UUID) (int64, error) {
	pool, err := s.Databases.PoolFor(ctx, workspace)
	if err != nil {
		return 0, err
	}
	return audit.VerifyArchive(ctx, pool, s.Files, workspace)
}
