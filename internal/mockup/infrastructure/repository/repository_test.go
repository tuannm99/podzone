package repository_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/mockup/domain"
	"github.com/tuannm99/podzone/internal/mockup/infrastructure/repository"
	"github.com/tuannm99/podzone/internal/mockup/migrations"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/testkit"
)

const lease = time.Minute

var (
	scopeA = domain.Scope{TenantID: "tenant_a", StoreID: "store_a"}
	scopeB = domain.Scope{TenantID: "tenant_b", StoreID: "store_b"}
)

func setup(t *testing.T) (*repository.Repository, *sqlx.DB) {
	t.Helper()
	testkit.EnsurePostgresDB(t, "mockup_repository_test")
	db, err := sqlx.Connect("postgres", testkit.PostgresDSNWithDB(t, "mockup_repository_test"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, migrations.Apply(t.Context(), db.DB, "postgres"))
	_, err = db.Exec(`TRUNCATE mockup_templates, designs, design_revisions, render_jobs, render_turns CASCADE`)
	require.NoError(t, err)
	return repository.New(repository.Params{DB: db}), db
}

func exec(t *testing.T, db *sqlx.DB, query string, args ...any) {
	t.Helper()
	_, err := db.Exec(query, args...)
	require.NoError(t, err)
}

func saveTemplate(t *testing.T, repo *repository.Repository, hash string) *domain.Template {
	t.Helper()
	template, _, err := repo.SaveTemplate(t.Context(), domain.Template{
		ID: "template_" + hash, Key: "shirt", ContentHash: hash, Name: "Shirt", ProductType: "T-Shirt",
		Source: "us", License: "ours",
		Sides: []domain.TemplateSide{{
			Name: "front", ImageWidth: 100, ImageHeight: 100, PrintWidthMM: 300, PrintHeightMM: 400,
			PrintCorners: [4]domain.Point{{X: 1, Y: 2}, {X: 3, Y: 4}, {X: 5, Y: 6}, {X: 7, Y: 8.5}},
			Layers:       domain.Layers{Base: "b", Mask: "m", Shading: "s", Displacement: "d"}, DisplacementPx: 3,
		}},
		Colors: []domain.TemplateColor{
			{Name: "White", Hex: "#ffffff", Bases: map[string]string{}},
			{Name: "Black", Hex: "#000000", Bases: map[string]string{"front": "dark"}},
		},
	})
	require.NoError(t, err)
	return template
}

// readyDesign goes through the upload and the check.
func readyDesign(t *testing.T, repo *repository.Repository, scope domain.Scope, id string) domain.Design {
	t.Helper()
	design := uploadedDesign(t, repo, scope, id)
	job, err := repo.ClaimJob(t.Context(), lease)
	require.NoError(t, err)
	require.Equal(t, id, job.DesignID)
	design.Status = domain.DesignReady
	design.Image = domain.DesignImage{
		Key: "k", PreviewKey: "p", SHA256: "sha-" + id, Width: 100, Height: 50, PreviewWidth: 10, PreviewHeight: 5,
	}
	require.NoError(t, repo.FinishCheck(t.Context(), *job, design))
	return design
}

func uploadedDesign(t *testing.T, repo *repository.Repository, scope domain.Scope, id string) domain.Design {
	t.Helper()
	design, err := domain.NewDesign(id, scope, "Design "+id, 10)
	require.NoError(t, err)
	design.CreatedAt = time.Now()
	require.NoError(t, repo.CreateDesign(t.Context(), *design))
	require.NoError(t, repo.StartCheck(t.Context(), domain.NewCheckJob("job_"+id, *design), 200))
	return *design
}

func saveRevision(
	t *testing.T,
	repo *repository.Repository,
	template *domain.Template,
	design domain.Design,
	id string,
) domain.Revision {
	t.Helper()
	revision, err := domain.NewRevision(id, design.Scope, "product", *template, []domain.Placement{{
		Side: "front", DesignID: design.ID, CenterXMM: 100, CenterYMM: 100, WidthMM: 50, RotationDegrees: 5,
	}}, map[string]domain.Design{design.ID: design})
	require.NoError(t, err)
	revision.CreatedAt = time.Now()
	require.NoError(t, repo.CreateRevision(t.Context(), *revision))
	return *revision
}

func renderJobs(revision domain.Revision, prefix string, count int) []domain.Job {
	jobs := make([]domain.Job, 0, count)
	for index := range count {
		jobs = append(jobs, domain.NewRenderJob(
			fmt.Sprintf("job_%s_%d", prefix, index), domain.JobMockup, revision, revision.Placements[0],
			fmt.Sprintf("Color %d", index), "", "sha",
		))
	}
	return jobs
}

func TestTemplateVersions(t *testing.T) {
	repo, _ := setup(t)
	first := saveTemplate(t, repo, "one")
	assert.Equal(t, 1, first.Version)
	assert.InDelta(t, 8.5, first.Sides[0].PrintCorners[3].Y, 0)
	assert.Equal(t, "dark", first.Colors[1].Bases["front"])
	assert.Equal(t, "d", first.Sides[0].Layers.Displacement)

	assert.Equal(t, first.ID, saveTemplate(t, repo, "one").ID, "the same content is the same version")
	second := saveTemplate(t, repo, "two")
	assert.Equal(t, 2, second.Version)

	latest, err := repo.ListLatestTemplates(t.Context())
	require.NoError(t, err)
	require.Len(t, latest, 1)
	assert.Equal(t, second.ID, latest[0].ID)
	old, err := repo.GetTemplate(t.Context(), first.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, old.Version)
	_, err = repo.GetTemplate(t.Context(), "other")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

// Acceptance criterion 7 of PZEP-0026.
func TestOtherWorkspacesAndStoresSeeNothing(t *testing.T) {
	repo, _ := setup(t)
	design := readyDesign(t, repo, scopeA, "design_a")
	revision := saveRevision(t, repo, saveTemplate(t, repo, "one"), design, "revision_a")

	for _, scope := range []domain.Scope{scopeB, {TenantID: scopeA.TenantID, StoreID: "other"}} {
		_, err := repo.GetDesign(t.Context(), scope, design.ID)
		require.ErrorIs(t, err, domain.ErrNotFound)
		_, err = repo.GetRevision(t.Context(), scope, revision.ID)
		require.ErrorIs(t, err, domain.ErrNotFound)
		designs, err := repo.ListReadyDesigns(t.Context(), scope, collection.Query{})
		require.NoError(t, err)
		assert.Empty(t, designs.Items)
		revisions, err := repo.ListRevisions(t.Context(), scope, revision.ProductID, collection.Query{})
		require.NoError(t, err)
		assert.Empty(t, revisions.Items)
	}

	found, err := repo.ListReadyDesigns(t.Context(), scopeA, collection.Query{Search: "DESIGN_A"})
	require.NoError(t, err)
	require.Len(t, found.Items, 1)
	assert.Equal(t, 100, found.Items[0].Image.Width)
	revisions, err := repo.ListRevisions(t.Context(), scopeA, revision.ProductID, collection.Query{})
	require.NoError(t, err)
	require.Len(t, revisions.Items, 1)
	assert.InDelta(t, 5, revisions.Items[0].Placements[0].RotationDegrees, 0)
}

func TestSameImageIsMadeOnce(t *testing.T) {
	repo, _ := setup(t)
	template := saveTemplate(t, repo, "one")
	design := readyDesign(t, repo, scopeA, "design_a")
	first := saveRevision(t, repo, template, design, "revision_1")
	second := saveRevision(t, repo, template, design, "revision_2")

	require.NoError(t, repo.QueueRenders(t.Context(), first, renderJobs(first, "first", 2), 200))
	require.NoError(t, repo.QueueRenders(t.Context(), first, renderJobs(first, "again", 2), 200))
	require.NoError(t, repo.QueueRenders(t.Context(), second, renderJobs(second, "second", 2), 200))
	renders, err := repo.RendersOf(t.Context(), []string{first.ID, second.ID})
	require.NoError(t, err)
	require.Len(t, renders[first.ID], 2)
	assert.Equal(t, renders[first.ID], renders[second.ID])

	job, err := repo.ClaimJob(t.Context(), lease)
	require.NoError(t, err)
	job.ResultKey = "result"
	require.NoError(t, repo.FinishRender(t.Context(), *job))
	require.ErrorIs(t, repo.FinishRender(t.Context(), *job), domain.ErrLeaseLost)
	require.NoError(t, repo.QueueRenders(t.Context(), first, renderJobs(first, "later", 2), 200))
	renders, err = repo.RendersOf(t.Context(), []string{first.ID})
	require.NoError(t, err)
	done := 0
	for _, render := range renders[first.ID] {
		if render.Status == domain.JobDone {
			assert.Equal(t, "result", render.ResultKey)
			done++
		}
	}
	assert.Equal(t, 1, done)
}

func TestTwoWorkersNeverShareAJob(t *testing.T) {
	repo, _ := setup(t)
	design := readyDesign(t, repo, scopeA, "design_a")
	revision := saveRevision(t, repo, saveTemplate(t, repo, "one"), design, "revision_a")
	const jobs = 20
	require.NoError(t, repo.QueueRenders(t.Context(), revision, renderJobs(revision, "a", jobs), 200))

	var (
		group   sync.WaitGroup
		mutex   sync.Mutex
		claimed = map[string]int{}
	)
	for range 6 {
		group.Go(func() {
			for {
				job, err := repo.ClaimJob(context.Background(), lease)
				if err != nil {
					t.Error(err)
				}
				if job == nil {
					return
				}
				mutex.Lock()
				claimed[job.ID]++
				mutex.Unlock()
			}
		})
	}
	group.Wait()
	// SKIP LOCKED may end a worker early, but never gives a job twice.
	for id, times := range claimed {
		assert.Equal(t, 1, times, id)
	}
	assert.Len(t, claimed, jobs)
}

func TestJobOfADeadWorkerIsTakenOver(t *testing.T) {
	repo, db := setup(t)
	design := readyDesign(t, repo, scopeA, "design_a")
	revision := saveRevision(t, repo, saveTemplate(t, repo, "one"), design, "revision_a")
	require.NoError(t, repo.QueueRenders(t.Context(), revision, renderJobs(revision, "a", 1), 200))
	endLease := func() { exec(t, db, `UPDATE render_jobs SET available_at = NOW() - INTERVAL '1 second'`) }

	first, err := repo.ClaimJob(t.Context(), lease)
	require.NoError(t, err)
	none, err := repo.ClaimJob(t.Context(), lease)
	require.NoError(t, err)
	assert.Nil(t, none)
	require.NoError(t, repo.RenewLease(t.Context(), *first, lease))

	endLease()
	second, err := repo.ClaimJob(t.Context(), lease)
	require.NoError(t, err)
	require.Equal(t, first.ID, second.ID)
	assert.Equal(t, 2, second.Attempts)
	// The first worker comes back and must not touch the job.
	require.ErrorIs(t, repo.RenewLease(t.Context(), *first, lease), domain.ErrLeaseLost)
	require.ErrorIs(t, repo.FinishRender(t.Context(), *first), domain.ErrLeaseLost)
	require.ErrorIs(t, repo.FailJob(t.Context(), *first, "x", true), domain.ErrLeaseLost)

	endLease()
	_, err = repo.ClaimJob(t.Context(), lease)
	require.NoError(t, err)
	endLease()
	none, err = repo.ClaimJob(t.Context(), lease)
	require.NoError(t, err)
	assert.Nil(t, none, "a job that stops its workers is given up")
	renders, err := repo.RendersOf(t.Context(), []string{revision.ID})
	require.NoError(t, err)
	assert.Equal(t, domain.JobFailed, renders[revision.ID][0].Status)

	require.NoError(t, repo.QueueRenders(t.Context(), revision, renderJobs(revision, "b", 1), 200))
	again, err := repo.ClaimJob(t.Context(), lease)
	require.NoError(t, err)
	assert.Equal(t, 1, again.Attempts, "a retry by hand starts from zero")
}

func TestFailedJobsWaitAndEnd(t *testing.T) {
	repo, db := setup(t)
	design := uploadedDesign(t, repo, scopeA, "design_a")
	for attempt := 1; attempt <= domain.MaxJobAttempts; attempt++ {
		job, err := repo.ClaimJob(t.Context(), lease)
		require.NoError(t, err)
		require.Equal(t, attempt, job.Attempts)
		require.NoError(t, repo.FailJob(t.Context(), *job, "storage is away", true))
		none, err := repo.ClaimJob(t.Context(), lease)
		require.NoError(t, err)
		assert.Nil(t, none, "there is a pause")
		exec(t, db, `UPDATE render_jobs SET available_at = NOW()`)
	}
	found, err := repo.GetDesign(t.Context(), scopeA, design.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.DesignRejected, found.Status)
	assert.NotEmpty(t, found.Error)
}

// Acceptance criterion 5.
func TestWorkspacesTakeTurns(t *testing.T) {
	repo, _ := setup(t)
	template := saveTemplate(t, repo, "one")
	designA, designB := readyDesign(t, repo, scopeA, "design_a"), readyDesign(t, repo, scopeB, "design_b")
	big := saveRevision(t, repo, template, designA, "revision_a")
	small := saveRevision(t, repo, template, designB, "revision_b")
	require.NoError(t, repo.QueueRenders(t.Context(), big, renderJobs(big, "a", 150), 200))
	require.NoError(t, repo.QueueRenders(t.Context(), small, renderJobs(small, "b", 2), 200))

	var turns []string
	for range 5 {
		job, err := repo.ClaimJob(t.Context(), lease)
		require.NoError(t, err)
		turns = append(turns, job.Scope.TenantID)
	}
	assert.Equal(t, []string{"tenant_a", "tenant_b", "tenant_a", "tenant_b", "tenant_a"}, turns)

	uploadedDesign(t, repo, scopeA, "design_new")
	job, err := repo.ClaimJob(t.Context(), lease)
	require.NoError(t, err)
	assert.Equal(t, domain.JobCheck, job.Kind, "an upload does not wait for the images of its workspace")
}

func TestLimitOfWaitingJobs(t *testing.T) {
	repo, _ := setup(t)
	template := saveTemplate(t, repo, "one")
	designA, designB := readyDesign(t, repo, scopeA, "design_a"), readyDesign(t, repo, scopeB, "design_b")
	revision, other := saveRevision(t, repo, template, designA, "a"), saveRevision(t, repo, template, designB, "b")

	require.NoError(t, repo.QueueRenders(t.Context(), revision, renderJobs(revision, "a", 10), 10))
	var exhausted *domain.ExhaustedError
	require.ErrorAs(t, repo.QueueRenders(t.Context(), revision, renderJobs(revision, "b", 11), 10), &exhausted)
	renders, err := repo.RendersOf(t.Context(), []string{revision.ID})
	require.NoError(t, err)
	assert.Len(t, renders[revision.ID], 10, "a refused request leaves nothing behind")
	require.NoError(t, repo.QueueRenders(t.Context(), revision, renderJobs(revision, "c", 10), 10), "a repeat is free")
	require.NoError(t, repo.QueueRenders(t.Context(), other, renderJobs(other, "d", 10), 10))
}

func TestCleanup(t *testing.T) {
	repo, db := setup(t)
	template := saveTemplate(t, repo, "one")
	design := readyDesign(t, repo, scopeA, "design_a")
	abandoned, err := domain.NewDesign("design_abandoned", scopeA, "x", 10)
	require.NoError(t, err)
	abandoned.CreatedAt = time.Now()
	require.NoError(t, repo.CreateDesign(t.Context(), *abandoned))

	var removed []string
	remove := func(_ context.Context, keys []string) error { removed = append(removed, keys...); return nil }
	yesterday, soon := time.Now().Add(-24*time.Hour), time.Now().Add(time.Hour)

	count, err := repo.RemoveUploads(t.Context(), yesterday, remove)
	require.NoError(t, err)
	assert.Zero(t, count)
	_, err = repo.RemoveUploads(t.Context(), soon, func(context.Context, []string) error { return errors.New("away") })
	require.Error(t, err)
	_, err = repo.GetDesign(t.Context(), scopeA, abandoned.ID)
	require.NoError(t, err, "the row stays when its file cannot be deleted")

	count, err = repo.RemoveUploads(t.Context(), soon, remove)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	assert.ElementsMatch(t, []string{design.UploadKey, abandoned.UploadKey}, removed)
	_, err = repo.GetDesign(t.Context(), scopeA, abandoned.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	kept, err := repo.GetDesign(t.Context(), scopeA, design.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.DesignReady, kept.Status)
	count, err = repo.RemoveUploads(t.Context(), soon, remove)
	require.NoError(t, err)
	assert.Zero(t, count)

	approved := saveRevision(t, repo, template, design, "revision_approved")
	draft := saveRevision(t, repo, template, design, "revision_draft")
	shared := renderJobs(approved, "shared", 1)
	require.NoError(t, repo.QueueRenders(t.Context(), approved, shared, 200))
	require.NoError(t, repo.QueueRenders(t.Context(), draft, renderJobs(draft, "draft", 2), 200))
	for range 2 {
		job, err := repo.ClaimJob(t.Context(), lease)
		require.NoError(t, err)
		job.ResultKey = job.NewResultKey()
		require.NoError(t, repo.FinishRender(t.Context(), *job))
	}
	require.ErrorIs(t, repo.KeepRevision(t.Context(), scopeA, approved.ID, 2), domain.ErrNotFound)
	require.NoError(t, repo.KeepRevision(t.Context(), scopeA, approved.ID, 1))
	removed = nil
	count, err = repo.RemoveRenders(t.Context(), soon, remove)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	require.Len(t, removed, 1)
	assert.NotContains(t, removed[0], shared[0].ID)

	renders, err := repo.RendersOf(t.Context(), []string{approved.ID, draft.ID})
	require.NoError(t, err)
	assert.Len(t, renders[approved.ID], 1)
	assert.Len(t, renders[draft.ID], 1)
	var left int
	require.NoError(t, db.Get(&left, `SELECT COUNT(*) FROM render_jobs WHERE kind <> 'check'`))
	assert.Equal(t, 1, left)
}
