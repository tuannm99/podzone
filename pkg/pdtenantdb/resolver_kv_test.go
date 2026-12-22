package pdtenantdb_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tuannm99/podzone/pkg/pdtenantdb"
	"github.com/tuannm99/podzone/pkg/toolkit/kvstores"
	kvsmocks "github.com/tuannm99/podzone/pkg/toolkit/kvstores/mocks"
)

func TestKVPlacementResolver_CacheHit(t *testing.T) {
	kv := kvsmocks.NewMockKVStore(t)
	r := pdtenantdb.NewKVPlacementResolver(kv)

	key := "podzone/tenants/tenant-abc/placement"
	val := []byte(`{"cluster_name":"pg-01","mode":"schema","db_name":"backoffice","schema_name":"t_tenant_abc"}`)

	kv.EXPECT().Get(mock.Anything, key).Return(val, nil).Once()

	ctx := context.Background()

	pl1, err := r.Resolve(ctx, "tenant-abc")
	require.NoError(t, err)
	require.Equal(t, "pg-01", pl1.ClusterName)
	require.Equal(t, pdtenantdb.ModeSchema, pl1.Mode)
	require.Equal(t, "backoffice", pl1.DBName)
	require.Equal(t, "t_tenant_abc", pl1.SchemaName)

	// Second call must be served from cache — no additional KV.Get.
	pl2, err := r.Resolve(ctx, "tenant-abc")
	require.NoError(t, err)
	require.Equal(t, pl1, pl2)
}

func TestKVPlacementResolver_DatabaseMode(t *testing.T) {
	kv := kvsmocks.NewMockKVStore(t)
	r := pdtenantdb.NewKVPlacementResolver(kv)

	key := "podzone/tenants/big-tenant/placement"
	val := []byte(`{"cluster_name":"pg-02","mode":"database","db_name":"bo_big_tenant"}`)

	kv.EXPECT().Get(mock.Anything, key).Return(val, nil).Once()

	pl, err := r.Resolve(context.Background(), "big-tenant")
	require.NoError(t, err)
	require.Equal(t, pdtenantdb.ModeDatabase, pl.Mode)
	require.Equal(t, "bo_big_tenant", pl.DBName)
	require.Empty(t, pl.SchemaName)
}

func TestKVPlacementResolver_NotFound(t *testing.T) {
	kv := kvsmocks.NewMockKVStore(t)
	r := pdtenantdb.NewKVPlacementResolver(kv)

	key := "podzone/tenants/unknown/placement"
	kv.EXPECT().Get(mock.Anything, key).Return(nil, kvstores.ErrKeyNotFound).Once()

	_, err := r.Resolve(context.Background(), "unknown")
	require.Error(t, err)
	require.ErrorIs(t, err, pdtenantdb.ErrPlacementNotFound)
}

// PZEP-0017 / MT9: a tenant with no placement yet must not hit the KV store
// on every request - the negative result is cached too.
func TestKVPlacementResolver_NotFoundIsNegativelyCached(t *testing.T) {
	kv := kvsmocks.NewMockKVStore(t)
	r := pdtenantdb.NewKVPlacementResolver(kv)

	key := "podzone/tenants/unknown/placement"
	kv.EXPECT().Get(mock.Anything, key).Return(nil, kvstores.ErrKeyNotFound).Once()

	ctx := context.Background()

	_, err := r.Resolve(ctx, "unknown")
	require.ErrorIs(t, err, pdtenantdb.ErrPlacementNotFound)

	// Second call within the negative-cache window must not call kv.Get
	// again - the mock's .Once() above would fail the test if it did.
	_, err = r.Resolve(ctx, "unknown")
	require.ErrorIs(t, err, pdtenantdb.ErrPlacementNotFound)
}

func TestKVPlacementResolver_BackendError(t *testing.T) {
	kv := kvsmocks.NewMockKVStore(t)
	r := pdtenantdb.NewKVPlacementResolver(kv)

	key := "podzone/tenants/down/placement"
	kv.EXPECT().Get(mock.Anything, key).Return(nil, context.DeadlineExceeded).Once()

	_, err := r.Resolve(context.Background(), "down")
	require.Error(t, err)
	require.ErrorIs(t, err, pdtenantdb.ErrPlacementBackend)
}

func TestKVPlacementResolver_InvalidJSON(t *testing.T) {
	kv := kvsmocks.NewMockKVStore(t)
	r := pdtenantdb.NewKVPlacementResolver(kv)

	key := "podzone/tenants/bad/placement"
	kv.EXPECT().Get(mock.Anything, key).Return([]byte(`{invalid`), nil).Once()

	_, err := r.Resolve(context.Background(), "bad")
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid placement json")
}

func TestKVPlacementResolver_MissingFields(t *testing.T) {
	kv := kvsmocks.NewMockKVStore(t)
	r := pdtenantdb.NewKVPlacementResolver(kv)

	key := "podzone/tenants/partial/placement"
	kv.EXPECT().Get(mock.Anything, key).Return([]byte(`{"mode":"schema"}`), nil).Once()

	_, err := r.Resolve(context.Background(), "partial")
	require.Error(t, err)
	require.Contains(t, err.Error(), "incomplete placement")
}

func TestKVPlacementResolver_SchemaModeMissingSchemaName(t *testing.T) {
	kv := kvsmocks.NewMockKVStore(t)
	r := pdtenantdb.NewKVPlacementResolver(kv)

	key := "podzone/tenants/no-schema/placement"
	kv.EXPECT().
		Get(mock.Anything, key).
		Return([]byte(`{"cluster_name":"pg-01","mode":"schema","db_name":"backoffice"}`), nil).
		Once()

	_, err := r.Resolve(context.Background(), "no-schema")
	require.Error(t, err)
	require.Contains(t, err.Error(), "missing schema_name")
}

func TestKVPlacementResolver_SingleflightConcurrent(t *testing.T) {
	kv := kvsmocks.NewMockKVStore(t)
	r := pdtenantdb.NewKVPlacementResolver(kv)

	key := "podzone/tenants/concurrent/placement"
	val := []byte(`{"cluster_name":"pg-01","mode":"schema","db_name":"backoffice","schema_name":"t_concurrent"}`)

	// Must be called only once despite concurrent resolves.
	kv.EXPECT().Get(mock.Anything, key).Return(val, nil).Once()

	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan error, 20)

	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := r.Resolve(ctx, "concurrent")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
}

func TestKVPlacementResolver_TTLExpiry(t *testing.T) {
	kv := kvsmocks.NewMockKVStore(t)

	// Use a very short TTL so we can test expiry without sleeping long.
	r := pdtenantdb.NewKVPlacementResolverWithTTL(kv, "podzone/tenants", 50*time.Millisecond)

	key := "podzone/tenants/ttl-tenant/placement"
	val := []byte(`{"cluster_name":"pg-01","mode":"schema","db_name":"backoffice","schema_name":"t_ttl"}`)

	// Called twice: once on first resolve, once after TTL expires.
	kv.EXPECT().Get(mock.Anything, key).Return(val, nil).Twice()

	ctx := context.Background()

	_, err := r.Resolve(ctx, "ttl-tenant")
	require.NoError(t, err)

	time.Sleep(60 * time.Millisecond)

	_, err = r.Resolve(ctx, "ttl-tenant")
	require.NoError(t, err)
}
