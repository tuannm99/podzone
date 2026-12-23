package tenants

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/tenant-manager/provision"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/pkg/testkit"
)

func newRegistry(t *testing.T) (*Registry, func(state string, deleted bool) uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	testkit.EnsurePostgresDB(t, "tenant_registry")
	pool, err := pgxpool.New(ctx, testkit.PostgresDSNWithDB(t, "tenant_registry"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	_, err = pool.Exec(ctx, `
		DROP SCHEMA IF EXISTS tm CASCADE;
		CREATE SCHEMA tm;
		CREATE TABLE tm.tm_tenants (
			id uuid PRIMARY KEY, state text, deleted boolean, created_at timestamptz DEFAULT now())`)
	require.NoError(t, err)
	registry, err := New(pool, "postgres://db/{database}")
	require.NoError(t, err)
	return registry, func(state string, deleted bool) uuid.UUID {
		id := uuid.New()
		_, err := pool.Exec(ctx,
			`INSERT INTO tm.tm_tenants (id, state, deleted) VALUES ($1, $2, $3)`, id, state, deleted)
		require.NoError(t, err)
		return id
	}
}

func TestAnActiveWorkspaceIsServedFromItsOwnDatabase(t *testing.T) {
	registry, add := newRegistry(t)
	id := add("active", false)
	database := provision.DatabaseName(id)
	t.Cleanup(func() { _ = os.Unsetenv(database) })

	got, err := registry.Get(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, tenancy.StatusActive, got.Status)
	require.Equal(t, tenancy.DedicatedDbStrategy(database), got.Strategy)
	require.Equal(t, "postgres://db/"+database, os.Getenv(database))
}

func TestNoOtherWorkspaceIsServed(t *testing.T) {
	registry, add := newRegistry(t)
	for name, id := range map[string]uuid.UUID{
		"unknown":      uuid.New(),
		"deleted":      add("active", true),
		"suspended":    add("suspended", false),
		"provisioning": add("provisioning", false),
		"new state":    add("something else", false),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := registry.Get(context.Background(), id)
			require.NoError(t, err)
			// No routing at all would mean the database of the service.
			require.NotNil(t, got)
			require.NotEqual(t, tenancy.StatusActive, got.Status)
		})
	}
}

func TestListHasTheWorkspacesWithADatabase(t *testing.T) {
	registry, add := newRegistry(t)
	active, suspended := add("active", false), add("suspended", false)
	add("active", true)
	add("provisioning", false)

	list, err := registry.List(context.Background())
	require.NoError(t, err)
	got := map[uuid.UUID]tenancy.TenantStatus{}
	for _, tenant := range list {
		got[tenant.ID] = tenant.Status
	}
	require.Equal(t, map[uuid.UUID]tenancy.TenantStatus{
		active: tenancy.StatusActive, suspended: tenancy.StatusSuspended,
	}, got)
}
