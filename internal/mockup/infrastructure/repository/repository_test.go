package repository_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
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
	_, err = db.Exec(`TRUNCATE mockup_templates, design_revisions, render_jobs, render_turns CASCADE`)
	require.NoError(t, err)
	return repository.New(repository.Params{DB: db}), db
}

var art = domain.Art{
	Name: "Sun", Key: "k", PreviewKey: "p", SHA256: "sha", Width: 100, Height: 50, PreviewWidth: 10, PreviewHeight: 5,
}

func exec(t *testing.T, db *sqlx.DB, query string, args ...any) {
	t.Helper()
	_, err := db.Exec(query, args...)
	require.NoError(t, err)
}

func testView(name string, kind string, sides ...string) domain.TemplateView {
	view := domain.TemplateView{
		Name: name, Kind: kind, ImageWidth: 100, ImageHeight: 100, Bases: map[string]string{"Black": name + "-dark"},
		Layers: domain.Layers{Base: name + "-base", Mask: name + "-mask", Shading: name + "-shading"},
	}
	for _, side := range sides {
		view.Surfaces = append(view.Surfaces, domain.Surface{
			Side: side, Mask: name + "-" + side, Displacement: name + "-" + side + "-map", DisplacementPx: 3,
			PrintCorners: [4]domain.Point{{X: 1, Y: 2}, {X: 3, Y: 4}, {X: 5, Y: 6}, {X: -7, Y: 8.5}},
		})
	}
	return view
}

func saveTemplate(t *testing.T, repo *repository.Repository, hash string) *domain.Template {
	t.Helper()
	template, _, err := repo.SaveTemplate(t.Context(), domain.Template{
		ID: "template_" + hash, Key: "shirt", ContentHash: hash, Name: "Shirt", ProductType: "T-Shirt",
		Source: "us", License: "ours",
		Sides: []domain.TemplateSide{{
			Name: "front", PrintWidthMM: 300, PrintHeightMM: 400, View: "front", Overlaps: []string{"around"},
		}, {
			Name: "around", PrintWidthMM: 900, PrintHeightMM: 400, View: "front", Overlaps: []string{},
		}},
		Views: []domain.TemplateView{
			testView("front", domain.ViewAngle, "front", "around"), testView("front-worn", domain.ViewScene, "front"),
		},
		Colors: []domain.TemplateColor{{Name: "White", Hex: "#ffffff"}, {Name: "Black", Hex: "#000000"}},
	})
	require.NoError(t, err)
	return template
}

func saveRevision(
	t *testing.T,
	repo *repository.Repository,
	template *domain.Template,
	scope domain.Scope,
	id string,
) domain.Revision {
	t.Helper()
	revision, err := domain.NewRevision(id, scope, "product", *template, []domain.Placement{{
		Side: "front", DesignID: "design", CenterXMM: 100, CenterYMM: 100, WidthMM: 50, RotationDegrees: 5, Art: art,
	}})
	require.NoError(t, err)
	revision.CreatedAt = time.Now()
	require.NoError(t, repo.CreateRevision(t.Context(), *revision))
	return *revision
}

func renderJobs(revision domain.Revision, prefix string, count int) []domain.Job {
	jobs := make([]domain.Job, 0, count)
	for index := range count {
		jobs = append(jobs, domain.NewMockupJob(
			fmt.Sprintf("job_%s_%d", prefix, index), revision, testView("front", domain.ViewAngle, "front"),
			fmt.Sprintf("Color %d", index),
		))
	}
	return jobs
}

func TestTemplateVersions(t *testing.T) {
	repo, _ := setup(t)
	first := saveTemplate(t, repo, "one")
	assert.Equal(t, 1, first.Version)
	assert.Equal(t, []domain.TemplateView{
		testView("front", domain.ViewAngle, "front", "around"), testView("front-worn", domain.ViewScene, "front"),
	}, first.Views)
	assert.Equal(t, []string{"around"}, first.Sides[0].Overlaps)
	assert.Equal(t, "front", first.Sides[1].View)
	assert.Equal(t, "Black", first.Colors[1].Name)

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
	revision := saveRevision(t, repo, saveTemplate(t, repo, "one"), scopeA, "revision_a")

	for _, scope := range []domain.Scope{scopeB, {TenantID: scopeA.TenantID, StoreID: "other"}} {
		_, err := repo.GetRevision(t.Context(), scope, revision.ID)
		require.ErrorIs(t, err, domain.ErrNotFound)
		revisions, err := repo.ListRevisions(t.Context(), scope, revision.ProductID, collection.Query{})
		require.NoError(t, err)
		assert.Empty(t, revisions.Items)
	}

	revisions, err := repo.ListRevisions(t.Context(), scopeA, revision.ProductID, collection.Query{})
	require.NoError(t, err)
	require.Len(t, revisions.Items, 1)
	assert.Equal(t, revision.Placements, revisions.Items[0].Placements)
}

func TestSameImageIsMadeOnce(t *testing.T) {
	repo, _ := setup(t)
	template := saveTemplate(t, repo, "one")
	first := saveRevision(t, repo, template, scopeA, "revision_1")
	second := saveRevision(t, repo, template, scopeA, "revision_2")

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
	revision := saveRevision(t, repo, saveTemplate(t, repo, "one"), scopeA, "revision_a")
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
	revision := saveRevision(t, repo, saveTemplate(t, repo, "one"), scopeA, "revision_a")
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
	revision := saveRevision(t, repo, saveTemplate(t, repo, "one"), scopeA, "revision_a")
	require.NoError(t, repo.QueueRenders(t.Context(), revision, renderJobs(revision, "a", 1), 200))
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
	renders, err := repo.RendersOf(t.Context(), []string{revision.ID})
	require.NoError(t, err)
	assert.Equal(t, domain.JobFailed, renders[revision.ID][0].Status)
	assert.Equal(t, "storage is away", renders[revision.ID][0].Error)
}

// Acceptance criterion 5.
func TestWorkspacesTakeTurns(t *testing.T) {
	repo, _ := setup(t)
	template := saveTemplate(t, repo, "one")
	big := saveRevision(t, repo, template, scopeA, "revision_a")
	small := saveRevision(t, repo, template, scopeB, "revision_b")
	require.NoError(t, repo.QueueRenders(t.Context(), big, renderJobs(big, "a", 150), 200))
	require.NoError(t, repo.QueueRenders(t.Context(), small, renderJobs(small, "b", 2), 200))

	var turns []string
	for range 5 {
		job, err := repo.ClaimJob(t.Context(), lease)
		require.NoError(t, err)
		turns = append(turns, job.Scope.TenantID)
	}
	assert.Equal(t, []string{"tenant_a", "tenant_b", "tenant_a", "tenant_b", "tenant_a"}, turns)
}

func TestLimitOfWaitingJobs(t *testing.T) {
	repo, _ := setup(t)
	template := saveTemplate(t, repo, "one")
	revision, other := saveRevision(t, repo, template, scopeA, "a"), saveRevision(t, repo, template, scopeB, "b")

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
	var removed []string
	remove := func(_ context.Context, keys []string) error { removed = append(removed, keys...); return nil }
	soon := time.Now().Add(time.Hour)
	approved := saveRevision(t, repo, template, scopeA, "revision_approved")
	draft := saveRevision(t, repo, template, scopeA, "revision_draft")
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
	_, err := repo.RemoveRenders(t.Context(), soon, func(context.Context, []string) error { return errors.New("away") })
	require.Error(t, err)
	count, err := repo.RemoveRenders(t.Context(), soon, remove)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	require.Len(t, removed, 1)
	assert.NotContains(t, removed[0], shared[0].ID)

	renders, err := repo.RendersOf(t.Context(), []string{approved.ID, draft.ID})
	require.NoError(t, err)
	assert.Len(t, renders[approved.ID], 1)
	assert.Len(t, renders[draft.ID], 1)
	var left int
	require.NoError(t, db.Get(&left, `SELECT COUNT(*) FROM render_jobs`))
	assert.Equal(t, 1, left)
}

// Old products must keep their images when designs leave this database (ADR-0010), and when
// photos get tables of their own (PZEP-0028).
func TestOldRevisionsKeepTheirImages(t *testing.T) {
	name := "mockup_migration_test"
	testkit.EnsurePostgresDB(t, name)
	db, err := sqlx.Connect("postgres", testkit.PostgresDSNWithDB(t, name))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	exec(t, db, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`)
	require.NoError(t, migrations.Apply(t.Context(), db.DB, "postgres"))
	repo := repository.New(repository.Params{DB: db})

	// The way down is tested with a template that the new tables made.
	newer := saveTemplate(t, repo, "newer")
	revision := saveRevision(t, repo, newer, scopeA, "newer")
	worn := domain.NewMockupJob("worn", revision, newer.Views[1], "Black")
	other := domain.NewMockupJob("other", revision, testView("above", domain.ViewAngle, "front"), "Black")
	require.NoError(t, repo.QueueRenders(t.Context(), revision, []domain.Job{worn, other}, 200))
	require.NoError(t, goose.DownToContext(t.Context(), db.DB, "sql", 3))
	var scenes []string
	require.NoError(t, db.Select(&scenes, `SELECT side || ' ' || scene FROM render_jobs`))
	assert.Equal(t, []string{"front worn"}, scenes)
	require.NoError(t, migrations.Apply(t.Context(), db.DB, "postgres"))
	again, err := repo.GetTemplate(t.Context(), newer.ID)
	require.NoError(t, err)
	kept := newer.Views[1]
	kept.Surfaces[0].Mask = kept.Layers.Mask // version 3 has one mask for a photo
	assert.Equal(t, kept, again.Views[len(again.Views)-1])
	renders, err := repo.RendersOf(t.Context(), []string{"newer"})
	require.NoError(t, err)
	require.Len(t, renders["newer"], 1)
	assert.Equal(t, "front-worn", renders["newer"][0].View)
	exec(t, db, `TRUNCATE mockup_templates, design_revisions, render_jobs, render_turns CASCADE`)

	require.NoError(t, goose.DownToContext(t.Context(), db.DB, "sql", 2))
	exec(t, db, `INSERT INTO mockup_templates (id, key, version, content_hash, name, product_type, source, license)
		VALUES ('template', 'shirt', 1, 'hash', 'Shirt', 'T-Shirt', 'us', 'ours')`)
	const corners = `[{"x":1,"y":2},{"x":3,"y":4},{"x":5,"y":6},{"x":-7,"y":8.5}]`
	exec(t, db, `INSERT INTO mockup_template_sides (template_id, name, position, image_width, image_height,
			print_corners, print_width_mm, print_height_mm, layers, displacement_px, scenes)
		VALUES ('template', 'front', 0, 100, 100, $1, 300, 400,
				'{"base":"front-base","mask":"front-mask","shading":"front-shading","displacement":"front-map"}', 3, $2),
			('template', 'back', 1, 100, 100, $1, 300, 400,
				'{"base":"back-base","mask":"back-mask","shading":"back-shading","displacement":"back-map"}', 3, '[]')`,
		corners, `[{"name":"worn","printCorners":`+corners+`,"displacementPx":3,"bases":{"Black":"worn-dark"},"layers":
			{"base":"worn-base","mask":"worn-mask","shading":"worn-shading","displacement":"worn-map"}}]`)
	exec(t, db, `INSERT INTO mockup_template_colors VALUES
		('template', 'White', 0, '#ffffff', '{}'), ('template', 'Black', 1, '#000000', '{"front":"front-dark"}')`)
	exec(t, db, `
		INSERT INTO designs (id, tenant_id, store_id, name, status, upload_key, upload_bytes, image_key,
			preview_key, sha256, width, height, preview_width, preview_height)
		VALUES ('design', 'tenant_a', 'store_a', 'Sun', 'ready', '', 1, 'k', 'p', 'sha', 100, 50, 10, 5),
			('new', 'tenant_a', 'store_a', 'Moon', 'checking', 'u', 1, '', '', '', 0, 0, 0, 0)`)
	exec(t, db, `INSERT INTO design_revisions (id, tenant_id, store_id, product_id, template_id)
		VALUES ('old', 'tenant_a', 'store_a', 'product', 'template')`)
	exec(t, db, `INSERT INTO design_placements VALUES
		('old', 'tenant_a', 'store_a', 'front', 0, 'design', 100, 100, 50, 5, 50.8)`)
	exec(t, db, `ALTER TABLE design_placements ADD CONSTRAINT design_placements_design_id_fkey
		FOREIGN KEY (design_id) REFERENCES designs (id)`)
	exec(t, db, `INSERT INTO render_jobs (id, tenant_id, store_id, kind, input_hash, design_id, revision_id, side,
			color, scene, status, result_key)
		VALUES ('job', 'tenant_a', 'store_a', 'mockup', 'hash', 'design', 'old', 'front', 'Red', '', 'done', 'image'),
			('worn', 'tenant_a', 'store_a', 'mockup', 'worn', 'design', 'old', 'front', 'Red', 'worn', 'done', 'i2'),
			('print', 'tenant_a', 'store_a', 'print', 'print', 'design', 'old', 'front', '', '', 'done', 'file'),
			('check', 'tenant_a', 'store_a', 'check', 'other', 'new', NULL, '', '', '', 'queued', '')`)
	exec(t, db, `INSERT INTO revision_renders SELECT 'old', id, tenant_id, store_id FROM render_jobs
		WHERE kind <> 'check'`)

	require.NoError(t, migrations.Apply(t.Context(), db.DB, "postgres"))
	migrated, err := repo.GetRevision(t.Context(), scopeA, "old")
	require.NoError(t, err)
	require.Len(t, migrated.Placements, 1)
	assert.Equal(t, art, migrated.Placements[0].Art)
	assert.Equal(t, "design", migrated.Placements[0].DesignID)
	renders, err = repo.RendersOf(t.Context(), []string{"old"})
	require.NoError(t, err)
	var images []string
	for _, job := range renders["old"] {
		images = append(images, strings.Join([]string{job.Kind, job.Side, job.View, job.ResultKey}, "|"))
	}
	assert.Equal(t, []string{"mockup||front|image", "mockup||front-worn|i2", "print|front||file"}, images)
	job, err := repo.ClaimJob(t.Context(), lease)
	require.NoError(t, err)
	assert.Nil(t, job, "nothing is made again, and checks are gone")

	template, err := repo.GetTemplate(t.Context(), "template")
	require.NoError(t, err)
	assert.Equal(t, []domain.TemplateSide{
		{Name: "front", PrintWidthMM: 300, PrintHeightMM: 400, View: "front", Overlaps: []string{}},
		{Name: "back", PrintWidthMM: 300, PrintHeightMM: 400, View: "back", Overlaps: []string{}},
	}, template.Sides)
	view := func(name, kind, files, side string, bases map[string]string) domain.TemplateView {
		return domain.TemplateView{
			Name: name, Kind: kind, ImageWidth: 100, ImageHeight: 100, Bases: bases,
			Layers: domain.Layers{Base: files + "-base", Mask: files + "-mask", Shading: files + "-shading"},
			Surfaces: []domain.Surface{{
				Side: side, Mask: files + "-mask", Displacement: files + "-map", DisplacementPx: 3,
				PrintCorners: newer.Views[0].Surfaces[0].PrintCorners,
			}},
		}
	}
	assert.Equal(t, []domain.TemplateView{
		view("front", domain.ViewAngle, "front", "front", map[string]string{"Black": "front-dark"}),
		view("back", domain.ViewAngle, "back", "back", map[string]string{}),
		view("front-worn", domain.ViewScene, "worn", "front", map[string]string{"Black": "worn-dark"}),
	}, template.Views)
}
