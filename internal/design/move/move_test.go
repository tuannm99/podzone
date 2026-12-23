package move_test

import (
	"io"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/design/config"
	"github.com/tuannm99/podzone/internal/design/domain"
	"github.com/tuannm99/podzone/internal/design/infrastructure/repository"
	"github.com/tuannm99/podzone/internal/design/migrations"
	"github.com/tuannm99/podzone/internal/design/move"
	"github.com/tuannm99/podzone/pkg/pds3"
	"github.com/tuannm99/podzone/pkg/testkit"
)

func emptyDB(t *testing.T, name string) *sqlx.DB {
	t.Helper()
	testkit.EnsurePostgresDB(t, name)
	db, err := sqlx.Connect("postgres", testkit.PostgresDSNWithDB(t, name))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public`)
	require.NoError(t, err)
	return db
}

func TestMoveDesigns(t *testing.T) {
	from, to := emptyDB(t, "design_move_from"), emptyDB(t, "design_move_to")
	require.NoError(t, migrations.Apply(t.Context(), to.DB, "postgres"))
	store := pds3.New(pds3.Config{
		Endpoint: testkit.ObjectStorageURL(t), PublicEndpoint: testkit.ObjectStorageURL(t),
		Region: "us-east-1", Bucket: "design-" + uuid.NewString(),
		AccessKey: testkit.ObjectStorageAccessKey, SecretKey: testkit.ObjectStorageSecretKey,
	})
	oldBucket := "mockup-" + uuid.NewString()
	old := store.In(oldBucket)
	require.NoError(t, store.EnsureBucket(t.Context()))
	require.NoError(t, old.EnsureBucket(t.Context()))
	mover, err := move.New(move.Params{
		From: from, To: to, Store: store, Config: config.Config{MockupBucket: oldBucket},
	})
	require.NoError(t, err)

	moved, err := mover.Run(t.Context())
	require.NoError(t, err)
	assert.Zero(t, moved, "a new environment has nothing to move")

	// The table as the Mockup service made it.
	_, err = from.Exec(`
		CREATE TABLE designs (
			id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, store_id TEXT NOT NULL, name TEXT NOT NULL,
			status TEXT NOT NULL, error TEXT NOT NULL DEFAULT '', upload_key TEXT NOT NULL,
			upload_bytes BIGINT NOT NULL, image_key TEXT NOT NULL DEFAULT '', preview_key TEXT NOT NULL DEFAULT '',
			sha256 TEXT NOT NULL DEFAULT '', width INTEGER NOT NULL DEFAULT 0, height INTEGER NOT NULL DEFAULT 0,
			preview_width INTEGER NOT NULL DEFAULT 0, preview_height INTEGER NOT NULL DEFAULT 0,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
		INSERT INTO designs (id, tenant_id, store_id, name, status, upload_key, upload_bytes, image_key,
			preview_key, sha256, width, height, preview_width, preview_height)
		VALUES ('sun', 't', 's', 'Sun', 'ready', 'up/sun', 5, 'a/sun.png', 'a/sun-small.png', 'sha', 30, 20, 3, 2);
		INSERT INTO designs (id, tenant_id, store_id, name, status, upload_key, upload_bytes)
		VALUES ('moon', 't', 's', 'Moon', 'uploading', 'up/moon', 5)`)
	require.NoError(t, err)
	for _, key := range []string{"up/sun", "up/moon", "a/sun.png", "a/sun-small.png"} {
		require.NoError(t, old.Put(t.Context(), key, "image/png", []byte(key)))
	}

	for run, want := range []int{1, 0} {
		moved, err = mover.Run(t.Context())
		require.NoError(t, err)
		assert.Equal(t, want, moved, "run %d", run)
	}
	repo := repository.New(repository.Params{DB: to})
	sun, err := repo.GetDesign(t.Context(), domain.Scope{TenantID: "t", StoreID: "s"}, "sun")
	require.NoError(t, err)
	assert.Equal(t, domain.DesignReady, sun.Status)
	assert.Equal(t, domain.DesignImage{
		Key: "a/sun.png", PreviewKey: "a/sun-small.png", SHA256: "sha", Width: 30, Height: 20,
		PreviewWidth: 3, PreviewHeight: 2,
	}, sun.Image)
	_, err = repo.GetDesign(t.Context(), domain.Scope{TenantID: "t", StoreID: "s"}, "moon")
	require.ErrorIs(t, err, domain.ErrNotFound)

	for _, bucket := range []*pds3.Store{store, old} {
		body, err := bucket.Get(t.Context(), "a/sun.png")
		require.NoError(t, err, "saved products still use the original")
		data, err := io.ReadAll(body)
		require.NoError(t, err)
		require.NoError(t, body.Close())
		assert.Equal(t, "a/sun.png", string(data))
	}
	for _, key := range []string{"up/sun", "up/moon"} {
		_, err := old.Size(t.Context(), key)
		require.Error(t, err)
	}
}
