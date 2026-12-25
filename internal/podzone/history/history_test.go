package history_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/audit"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/history"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

func TestAnOldMonthGoesAndComesBack(t *testing.T) {
	ctx, shop := context.Background(), shoptest.New(t, "history")
	old := audit.MonthsAgo(time.Now(), 5).Add(time.Hour)
	_, err := shop.Pool.Exec(ctx, `SELECT meta_ensure_audit_partitions($1, 0)`, old)
	require.NoError(t, err)
	partner := uuid.New()
	trail := audit.NewPostgresStore(shop.Pool)
	entries := func() int {
		rows, err := trail.Query(ctx, shop.Tenant, audit.Query{Entity: entities.Partners, RecordID: partner})
		require.NoError(t, err)
		return len(rows)
	}
	// The chain has the shop of today first, so a chain of its own begins here.
	_, err = shop.Pool.Exec(ctx, `TRUNCATE meta_audit_trail_entries`)
	require.NoError(t, err)
	_, err = shop.Pool.Exec(ctx, `UPDATE meta_audit_chain_heads SET seq = 0, hash = '\x00'`)
	require.NoError(t, err)
	require.NoError(t, trail.Record(ctx, shop.Tenant, audit.Entry{
		TenantID: shop.Tenant, Entity: entities.Partners, RecordID: partner, OccurredAt: old,
	}))
	require.Equal(t, 1, entries())

	service := &history.Service{Databases: shop.Router, Files: shop.Files}
	night := func() {
		job := service.Jobs()[history.Schedules()[0].Kind]
		require.NoError(t, job.Run(ctx, queue.Job{Tenant: shop.Tenant}))
	}
	night()
	kept, err := service.Check(ctx, shop.Tenant)
	require.NoError(t, err)
	require.Zero(t, kept, "without a number of months all stays")

	service.Months = 3
	night()
	night()
	kept, err = service.Check(ctx, shop.Tenant)
	require.NoError(t, err)
	require.EqualValues(t, 1, kept)

	// As tenant-manager does it.
	removed, err := audit.DropArchived(ctx, shop.Pool, audit.MonthsAgo(time.Now(), 3))
	require.NoError(t, err)
	require.Positive(t, removed)
	require.Zero(t, entries())

	_, err = service.Restore(ctx, shop.Tenant, "last year")
	require.ErrorContains(t, err, "no month")
	back, err := service.Restore(ctx, shop.Tenant, old.Format("2006-01"))
	require.NoError(t, err)
	require.EqualValues(t, 1, back)
	require.Equal(t, 1, entries())
}

