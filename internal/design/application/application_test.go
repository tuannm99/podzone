package application_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"maps"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/design/application"
	"github.com/tuannm99/podzone/internal/design/config"
	"github.com/tuannm99/podzone/internal/design/domain"
	"github.com/tuannm99/podzone/internal/design/infrastructure/repository"
	"github.com/tuannm99/podzone/internal/design/migrations"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/testkit"
)

var scope = domain.Scope{TenantID: "tenant_a", StoreID: "store_a"}

// memoryStore is a storage in memory. away stands for its next failure.
type memoryStore struct {
	objects map[string][]byte
	away    error
}

func (s *memoryStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	if s.away != nil {
		return nil, s.away
	}
	data, ok := s.objects[key]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *memoryStore) Size(_ context.Context, key string) (int64, error) {
	data, ok := s.objects[key]
	if !ok {
		return 0, fs.ErrNotExist
	}
	return int64(len(data)), nil
}

func (s *memoryStore) Put(_ context.Context, key string, _ string, data []byte) error {
	s.objects[key] = bytes.Clone(data)
	return nil
}

func (s *memoryStore) Delete(_ context.Context, key string) error {
	delete(s.objects, key)
	return nil
}

func (s *memoryStore) UploadURL(_ context.Context, key string, _ int64) (string, error) {
	return "put:" + key, nil
}

func (s *memoryStore) DownloadURL(_ context.Context, key string, _ string) (string, error) {
	return "get:" + key, nil
}

type mockups struct{ got []domain.NewRevision }

func (m *mockups) CreateRevision(_ context.Context, revision domain.NewRevision) (string, error) {
	m.got = append(m.got, revision)
	return "revision", nil
}

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

type fixture struct {
	*application.Interactor
	t       *testing.T
	worker  *application.Worker
	store   *memoryStore
	mockups *mockups
	clock   *clock
	db      *sqlx.DB
}

func setup(t *testing.T) *fixture {
	t.Helper()
	testkit.EnsurePostgresDB(t, "design_application_test")
	db, err := sqlx.Connect("postgres", testkit.PostgresDSNWithDB(t, "design_application_test"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, migrations.Apply(t.Context(), db.DB, "postgres"))
	_, err = db.Exec(`TRUNCATE designs`)
	require.NoError(t, err)

	repo := repository.New(repository.Params{DB: db})
	f := &fixture{
		t: t, store: &memoryStore{objects: map[string][]byte{}}, mockups: &mockups{},
		clock: &clock{now: time.Now()}, db: db,
	}
	f.Interactor = application.NewInteractor(
		repo, f.store, f.mockups, ddd.NewUUIDGenerator(), f.clock, config.Config{MaxWaitingChecks: 200},
	)
	f.worker = application.NewWorker(repo, f.store, f.clock, pdlog.NopLogger{})
	return f
}

func (f *fixture) work() {
	f.t.Helper()
	for worked := true; worked; {
		var err error
		worked, err = f.worker.RunOne(f.t.Context())
		require.NoError(f.t, err)
	}
}

func (f *fixture) upload(data []byte) *domain.Design {
	f.t.Helper()
	design, url, err := f.CreateUpload(f.t.Context(), scope, "Sun", int64(max(len(data), 1)))
	require.NoError(f.t, err)
	require.Equal(f.t, "put:"+design.UploadKey, url)
	require.NoError(f.t, f.store.Put(f.t.Context(), design.UploadKey, "", data))
	checking, err := f.CompleteUpload(f.t.Context(), scope, design.ID)
	require.NoError(f.t, err)
	require.Equal(f.t, domain.DesignChecking, checking.Status)
	f.work()
	return f.get(design.ID)
}

func (f *fixture) get(id string) *domain.Design {
	f.t.Helper()
	design, err := f.GetDesign(f.t.Context(), scope, id)
	require.NoError(f.t, err)
	return design
}

func squarePNG(t *testing.T, size int) []byte {
	t.Helper()
	design := image.NewNRGBA(image.Rect(0, 0, size, size))
	design.Set(size/2, size/2, color.Black)
	var out bytes.Buffer
	require.NoError(t, png.Encode(&out, design))
	return out.Bytes()
}

func TestUpload(t *testing.T) {
	f := setup(t)
	file := squarePNG(t, 3000)
	design := f.upload(file)
	require.Equal(t, domain.DesignReady, design.Status, design.Error)
	assert.Equal(t, 3000, design.Image.Width)
	assert.Equal(t, 2000, design.Image.PreviewWidth)
	assert.Len(t, design.Image.SHA256, 64)
	assert.Equal(t, file, f.store.objects[design.Image.Key])

	// A second file at the old URL changes nothing.
	require.NoError(t, f.store.Put(t.Context(), design.UploadKey, "", squarePNG(t, 10)))
	again, err := f.CompleteUpload(t.Context(), scope, design.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.DesignReady, again.Status)
	f.work()
	assert.Equal(t, file, f.store.objects[design.Image.Key])

	f.clock.now = f.clock.now.Add(25 * time.Hour)
	require.NoError(t, f.worker.CleanUp(t.Context()))
	keys := []string{design.Image.Key, design.Image.PreviewKey}
	for key := range maps.Keys(f.store.objects) {
		assert.Contains(t, keys, key)
	}
	assert.Len(t, f.store.objects, 2)
}

// Acceptance criterion 4 of PZEP-0026.
func TestUnsuitableFilesAreRefusedAndTheWorkerGoesOn(t *testing.T) {
	f := setup(t)
	good := squarePNG(t, 50)
	for name, test := range map[string]struct {
		data   []byte
		reason string
	}{
		"not a PNG": {[]byte("<svg onload=alert(1)>"), "not a PNG"},
		"cut off":   {good[:len(good)-30], "damaged"},
		"huge size in a small file": {
			append(bytes.Clone(good[:16]), append([]byte{0, 0, 0xff, 0xff, 0, 0, 0xff, 0xff}, good[24:]...)...),
			"million pixels",
		},
	} {
		design := f.upload(test.data)
		assert.Equal(t, domain.DesignRejected, design.Status, name)
		assert.Contains(t, design.Error, test.reason, name)
		assert.Empty(t, design.Image.Key, name)
	}
	assert.Equal(t, domain.DesignReady, f.upload(good).Status)
	page, err := f.ListDesigns(t.Context(), scope, collection.Query{})
	require.NoError(t, err)
	assert.Len(t, page.Items, 1)

	missing, _, err := f.CreateUpload(t.Context(), scope, "Sun", 10)
	require.NoError(t, err)
	var precondition *domain.PreconditionError
	_, err = f.CompleteUpload(t.Context(), scope, missing.ID)
	require.ErrorAs(t, err, &precondition)
	_, err = f.CompleteUpload(t.Context(), domain.Scope{TenantID: "other", StoreID: "store_a"}, missing.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestACheckIsTriedAgainWhenTheStorageIsAway(t *testing.T) {
	f := setup(t)
	f.store.away = errors.New("storage is away")
	design := f.upload(squarePNG(t, 50))
	assert.Equal(t, domain.DesignChecking, design.Status)
	f.store.away = nil
	_, err := f.db.Exec(`UPDATE designs SET check_at = NOW()`)
	require.NoError(t, err)
	f.work()
	assert.Equal(t, domain.DesignReady, f.get(design.ID).Status)
}

func TestCreateRevision(t *testing.T) {
	f := setup(t)
	design := f.upload(squarePNG(t, 50))
	create := func(scope domain.Scope, ids ...string) error {
		cmd := application.CreateRevisionCmd{Scope: scope, ProductID: "p", TemplateID: "t"}
		for _, id := range ids {
			cmd.Placements = append(cmd.Placements, domain.Placement{Side: "front", DesignID: id, WidthMM: 5})
		}
		_, err := f.CreateRevision(t.Context(), cmd)
		return err
	}
	require.NoError(t, create(scope, design.ID))
	require.Len(t, f.mockups.got, 1)
	placed := f.mockups.got[0].Placed[0]
	assert.Equal(t, design.Image, placed.Design.Image)
	assert.InDelta(t, 5, placed.WidthMM, 0)

	uploading, _, err := f.CreateUpload(t.Context(), scope, "Moon", 10)
	require.NoError(t, err)
	var (
		invalid      *domain.InvalidError
		precondition *domain.PreconditionError
	)
	require.ErrorAs(t, create(scope), &invalid)
	require.ErrorAs(t, create(scope, make([]string, 21)...), &invalid)
	require.ErrorAs(t, create(scope, design.ID, uploading.ID), &precondition)
	for _, other := range []domain.Scope{
		{TenantID: "other", StoreID: "store_a"}, {TenantID: "tenant_a", StoreID: "other"},
	} {
		require.ErrorIs(t, create(other, design.ID), domain.ErrNotFound)
	}
	assert.Len(t, f.mockups.got, 1)
}
