package repository_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/design/domain"
	"github.com/tuannm99/podzone/internal/design/infrastructure/repository"
	"github.com/tuannm99/podzone/internal/design/migrations"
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
	testkit.EnsurePostgresDB(t, "design_repository_test")
	db, err := sqlx.Connect("postgres", testkit.PostgresDSNWithDB(t, "design_repository_test"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, migrations.Apply(t.Context(), db.DB, "postgres"))
	exec(t, db, `TRUNCATE designs, design_drafts, design_versions`)
	return repository.New(repository.Params{DB: db}), db
}

func exec(t *testing.T, db *sqlx.DB, query string) {
	t.Helper()
	_, err := db.Exec(query)
	require.NoError(t, err)
}

func newDesign(t *testing.T, repo *repository.Repository, scope domain.Scope, id string) domain.Design {
	t.Helper()
	design, err := domain.NewDesign(id, scope, "Design "+id, 10, false)
	require.NoError(t, err)
	design.CreatedAt = time.Now()
	require.NoError(t, repo.CreateDesign(t.Context(), *design))
	return *design
}

func waitingDesign(t *testing.T, repo *repository.Repository, scope domain.Scope, id string) {
	t.Helper()
	newDesign(t, repo, scope, id)
	require.NoError(t, repo.StartCheck(t.Context(), scope, id, 200))
}

func claim(t *testing.T, repo *repository.Repository) *domain.Design {
	t.Helper()
	design, err := repo.ClaimCheck(t.Context(), lease)
	require.NoError(t, err)
	return design
}

func finish(t *testing.T, repo *repository.Repository, design domain.Design) {
	t.Helper()
	design.Status = domain.DesignReady
	design.Image = domain.DesignImage{
		Key: "k", PreviewKey: "p", SHA256: "sha", Width: 100, Height: 50, PreviewWidth: 10, PreviewHeight: 5,
	}
	require.NoError(t, repo.FinishCheck(t.Context(), design))
}

func TestOtherWorkspacesAndStoresSeeNothing(t *testing.T) {
	repo, _ := setup(t)
	waitingDesign(t, repo, scopeA, "design_a")
	finish(t, repo, *claim(t, repo))
	newDesign(t, repo, scopeA, "not_ready")

	for _, scope := range []domain.Scope{scopeB, {TenantID: scopeA.TenantID, StoreID: "other"}} {
		_, err := repo.GetDesign(t.Context(), scope, "design_a")
		require.ErrorIs(t, err, domain.ErrNotFound)
		designs, err := repo.ListReadyDesigns(t.Context(), scope, collection.Query{})
		require.NoError(t, err)
		assert.Empty(t, designs.Items)
		require.NoError(t, repo.StartCheck(t.Context(), scope, "not_ready", 200))
	}
	assert.Nil(t, claim(t, repo), "another store cannot start a check")
	found, err := repo.ListReadyDesigns(t.Context(), scopeA, collection.Query{Search: "DESIGN"})
	require.NoError(t, err)
	require.Len(t, found.Items, 1)
	assert.Equal(t, 100, found.Items[0].Image.Width)
}

func TestTwoWorkersNeverShareACheck(t *testing.T) {
	repo, _ := setup(t)
	const designs = 20
	for index := range designs {
		waitingDesign(t, repo, scopeA, string(rune('a'+index)))
	}
	var (
		group   sync.WaitGroup
		mutex   sync.Mutex
		claimed = map[string]int{}
	)
	for range 6 {
		group.Go(func() {
			for {
				design, err := repo.ClaimCheck(context.Background(), lease)
				if err != nil {
					t.Error(err)
				}
				if design == nil {
					return
				}
				mutex.Lock()
				claimed[design.ID]++
				mutex.Unlock()
			}
		})
	}
	group.Wait()
	// Another worker may take the row between the search and the lock, which ends a loop early.
	for design := claim(t, repo); design != nil; design = claim(t, repo) {
		claimed[design.ID]++
	}
	assert.Len(t, claimed, designs)
	for id, times := range claimed {
		assert.Equal(t, 1, times, id)
	}
}

func TestCheckOfADeadWorkerIsTakenOver(t *testing.T) {
	repo, db := setup(t)
	waitingDesign(t, repo, scopeA, "design_a")
	endLease := func() { exec(t, db, `UPDATE designs SET check_at = NOW() - INTERVAL '1 second'`) }

	first := claim(t, repo)
	assert.Nil(t, claim(t, repo))
	require.NoError(t, repo.RenewLease(t.Context(), *first, lease))
	endLease()
	second := claim(t, repo)
	assert.Equal(t, 2, second.Attempts)
	// The first worker comes back and must not touch the design.
	require.ErrorIs(t, repo.RenewLease(t.Context(), *first, lease), domain.ErrLeaseLost)
	require.ErrorIs(t, repo.FinishCheck(t.Context(), *first), domain.ErrLeaseLost)
	require.ErrorIs(t, repo.RetryCheck(t.Context(), *first), domain.ErrLeaseLost)

	endLease()
	require.NotNil(t, claim(t, repo))
	endLease()
	assert.Nil(t, claim(t, repo), "a file that stops its workers is given up")
	design, err := repo.GetDesign(t.Context(), scopeA, "design_a")
	require.NoError(t, err)
	assert.Equal(t, domain.DesignRejected, design.Status)
	assert.NotEmpty(t, design.Error)
}

func TestFailedChecksWaitAndEnd(t *testing.T) {
	repo, db := setup(t)
	waitingDesign(t, repo, scopeA, "design_a")
	for attempt := 1; attempt <= domain.MaxCheckAttempts; attempt++ {
		design := claim(t, repo)
		require.Equal(t, attempt, design.Attempts)
		require.NoError(t, repo.RetryCheck(t.Context(), *design))
		assert.Nil(t, claim(t, repo), "there is a pause")
		exec(t, db, `UPDATE designs SET check_at = NOW()`)
	}
	design, err := repo.GetDesign(t.Context(), scopeA, "design_a")
	require.NoError(t, err)
	assert.Equal(t, domain.DesignRejected, design.Status)
	assert.NotEmpty(t, design.Error)
}

func TestWorkspacesTakeTurns(t *testing.T) {
	repo, _ := setup(t)
	for _, id := range []string{"a1", "a2", "a3", "a4"} {
		waitingDesign(t, repo, scopeA, id)
	}
	waitingDesign(t, repo, scopeB, "b1")
	waitingDesign(t, repo, scopeB, "b2")
	var turns []string
	for range 5 {
		turns = append(turns, claim(t, repo).ID)
	}
	assert.Equal(t, []string{"a1", "b1", "a2", "b2", "a3"}, turns)
}

func TestLimitOfWaitingChecks(t *testing.T) {
	repo, _ := setup(t)
	for _, id := range []string{"a1", "a2", "a3"} {
		newDesign(t, repo, scopeA, id)
	}
	newDesign(t, repo, scopeB, "b1")
	require.NoError(t, repo.StartCheck(t.Context(), scopeA, "a1", 2))
	require.NoError(t, repo.StartCheck(t.Context(), scopeA, "a2", 2))
	var exhausted *domain.ExhaustedError
	require.ErrorAs(t, repo.StartCheck(t.Context(), scopeA, "a3", 2), &exhausted)
	refused, err := repo.GetDesign(t.Context(), scopeA, "a3")
	require.NoError(t, err)
	assert.Equal(t, domain.DesignUploading, refused.Status)
	require.NoError(t, repo.StartCheck(t.Context(), scopeA, "a1", 2), "a repeat is free")
	require.NoError(t, repo.StartCheck(t.Context(), scopeB, "b1", 2))
}

func TestCleanup(t *testing.T) {
	repo, _ := setup(t)
	waitingDesign(t, repo, scopeA, "ready")
	design := *claim(t, repo)
	finish(t, repo, design)
	abandoned := newDesign(t, repo, scopeA, "abandoned")
	waitingDesign(t, repo, scopeA, "waiting")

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
}

func document(designID string) domain.Document {
	return domain.Document{Version: 1, Places: map[string]domain.Place{"front": {
		Guides: []domain.Guide{{Axis: "x", At: 5}},
		Layers: []domain.Layer{
			{ID: "g", Type: "group", Opacity: 1, Blend: "normal", Layers: []domain.Layer{}},
			{
				ID: "l", Type: "image", Opacity: 0.5, Blend: "multiply",
				ImageLayer: &domain.ImageLayer{DesignID: designID, X: 1.25, Width: 2, Height: 3},
			},
		},
	}}}
}

func TestDrafts(t *testing.T) {
	repo, db := setup(t)
	draft := domain.Draft{Scope: scopeA, ProductID: "p", TemplateID: "shirt", Document: document("d")}
	_, err := repo.GetDraft(t.Context(), scopeA, "p")
	require.ErrorIs(t, err, domain.ErrNotFound)

	number, err := repo.SaveDraft(t.Context(), draft)
	require.NoError(t, err)
	assert.EqualValues(t, 1, number)
	// Another window made the first draft too, or still has an old one.
	_, err = repo.SaveDraft(t.Context(), draft)
	require.ErrorIs(t, err, domain.ErrDraftChanged)

	draft.Number = 1
	require.NoError(t, repo.SaveVersion(t.Context(), draft, "revision_1"))
	got, err := repo.GetDraft(t.Context(), scopeA, "p")
	require.NoError(t, err)
	assert.Equal(t, draft.Document, got.Document)
	assert.Equal(t, "revision_1", got.RevisionID)

	draft.TemplateID, draft.Document = "mug", document("other")
	number, err = repo.SaveDraft(t.Context(), draft)
	require.NoError(t, err)
	assert.EqualValues(t, 2, number)
	_, err = repo.SaveDraft(t.Context(), draft)
	require.ErrorIs(t, err, domain.ErrDraftChanged)

	// The draft was changed while its revision was made.
	require.NoError(t, repo.SaveVersion(t.Context(), draft, "revision_2"))
	got, err = repo.GetDraft(t.Context(), scopeA, "p")
	require.NoError(t, err)
	assert.Empty(t, got.RevisionID)
	assert.Equal(t, "mug", got.TemplateID)
	var versions int
	require.NoError(t, db.Get(&versions, `SELECT COUNT(*) FROM design_versions`))
	assert.Equal(t, 2, versions)

	// Acceptance criterion 8 of PZEP-0028.
	for _, scope := range []domain.Scope{scopeB, {TenantID: scopeA.TenantID, StoreID: "other"}} {
		_, err = repo.GetDraft(t.Context(), scope, "p")
		require.ErrorIs(t, err, domain.ErrNotFound)
		other := draft
		other.Scope, other.Number = scope, 2
		_, err = repo.SaveDraft(t.Context(), other)
		require.ErrorIs(t, err, domain.ErrDraftChanged)
	}
}

func TestDrawnFilesAreNotListedAndNotKept(t *testing.T) {
	repo, _ := setup(t)
	design, err := domain.NewDesign("drawn", scopeA, "front", 10, true)
	require.NoError(t, err)
	design.CreatedAt = time.Now()
	require.NoError(t, repo.CreateDesign(t.Context(), *design))
	require.NoError(t, repo.StartCheck(t.Context(), scopeA, "drawn", 200))
	finish(t, repo, *claim(t, repo))

	ready, err := repo.GetReadyDesigns(t.Context(), scopeA, []string{"drawn", "unknown"})
	require.NoError(t, err)
	assert.Len(t, ready, 1)
	assert.True(t, ready["drawn"].Drawn)
	ready, err = repo.GetReadyDesigns(t.Context(), scopeB, []string{"drawn"})
	require.NoError(t, err)
	assert.Empty(t, ready)
	page, err := repo.ListReadyDesigns(t.Context(), scopeA, collection.Query{})
	require.NoError(t, err)
	assert.Empty(t, page.Items)

	var removed []string
	_, err = repo.RemoveUploads(t.Context(), time.Now().Add(time.Hour), func(_ context.Context, keys []string) error {
		removed = append(removed, keys...)
		return nil
	})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{design.UploadKey, "k", "p"}, removed)
	_, err = repo.GetDesign(t.Context(), scopeA, "drawn")
	require.ErrorIs(t, err, domain.ErrNotFound)
}
