package catalog

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	"github.com/tuannm99/podzone/internal/backoffice/migrations"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/pdtenantdb"
	pdtenantdbmocks "github.com/tuannm99/podzone/pkg/pdtenantdb/mocks"
	"github.com/tuannm99/podzone/pkg/testkit"
	"github.com/tuannm99/podzone/pkg/toolkit"
)

func newTestRepository(t *testing.T) (*Repository, context.Context) {
	t.Helper()
	if _, ok := os.LookupEnv("XDG_RUNTIME_DIR"); !ok {
		t.Skip("docker-backed integration test requires XDG_RUNTIME_DIR")
	}
	info := testkit.PostgresInfo(t)
	const tenantID = "tenant-catalog"
	resolver := pdtenantdbmocks.NewMockPlacementResolver(t)
	resolver.EXPECT().Resolve(mock.Anything, tenantID).Return(pdtenantdb.Placement{
		TenantID:    tenantID,
		ClusterName: "pg-01",
		Mode:        pdtenantdb.ModeSchema,
		DBName:      info.DBName,
		SchemaName:  fmt.Sprintf("t_catalog_%d", time.Now().UnixNano()),
	}, nil).Maybe()
	registry := pdtenantdbmocks.NewMockClusterRegistry(t)
	registry.EXPECT().GetCluster(mock.Anything, "pg-01").Return(pdtenantdb.ClusterConfig{
		Host: info.Host, Port: info.Port, User: info.User, Password: info.Password, SSLMode: "disable",
	}, nil).Maybe()
	manager := pdtenantdb.NewManager(
		&pdtenantdb.Config{SharedDB: info.DBName, OnSchemaBootstrap: migrations.ApplyToSchema},
		resolver,
		registry,
	)
	t.Cleanup(func() { _ = manager.CloseAll() })
	return New(manager), toolkit.WithTenantID(context.Background(), tenantID)
}

func newTee(t *testing.T, id string, storeID string, skuPrefix string) *catalogctx.Product {
	t.Helper()
	next := 0
	product, err := catalogctx.NewProduct(id, storeID, catalogctx.ProductContent{
		Title:       "Vintage Tee " + id,
		ProductType: "t-shirt",
		Currency:    "USD",
		Variants: []catalogctx.VariantContent{
			{SKU: skuPrefix + "-B", Color: "Black", Size: "M", BaseCost: "8", RetailPrice: "20"},
			{SKU: skuPrefix + "-W", Color: "White", Size: "M", RetailPrice: "21"},
		},
	}, func() (string, error) {
		next++
		return fmt.Sprintf("%s-v%d", id, next), nil
	}, time.Date(2026, 5, 1, 0, 0, next, 0, time.UTC))
	require.NoError(t, err)
	return product
}

func TestRepositoryStoresProducts(t *testing.T) {
	repo, ctx := newTestRepository(t)

	require.NoError(t, repo.Create(ctx, *newTee(t, "p1", "store-1", "TEE")))
	require.NoError(t, repo.Create(ctx, *newTee(t, "p2", "store-2", "TEE")), "a SKU is unique in one store")
	require.ErrorIs(t, repo.Create(ctx, *newTee(t, "p3", "store-1", "tee")), catalogctx.ErrSKUUsed)

	got, err := repo.Get(ctx, "store-1", "p1")
	require.NoError(t, err)
	require.Equal(t, "$8.00", got.Variants[0].BaseCost.Format())
	require.False(t, got.Variants[1].BaseCost.IsKnown())
	require.Equal(t, "TEE-W", got.Variants[1].SKU)

	_, err = repo.Get(ctx, "store-2", "p1")
	require.ErrorIs(t, err, catalogctx.ErrProductNotFound)
	found, err := repo.ListByVariantIDs(ctx, "store-1", []string{"p1-v2", "p2-v1"})
	require.NoError(t, err)
	require.Len(t, found, 1)
	require.Len(t, found[0].Variants, 2)

	for search, want := range map[string]int{"vintage": 1, "tee-w": 1, "nothing": 0, "p2": 0} {
		page, err := repo.ListPage(ctx, "store-1", collection.Query{Search: search})
		require.NoError(t, err)
		require.EqualValues(t, want, page.Total, search)
	}
	_, err = repo.ListPage(ctx, "store-1", collection.Query{SortBy: "secret"})
	require.ErrorIs(t, err, collection.ErrInvalidQuery)
}

func TestRepositoryUpdatesVariants(t *testing.T) {
	repo, ctx := newTestRepository(t)
	product := newTee(t, "p1", "store-1", "TEE")
	require.NoError(t, repo.Create(ctx, *product))
	require.NoError(t, repo.Create(ctx, *newTee(t, "p2", "store-1", "OTHER")))

	// The two variants swap SKU and color.
	first, second := &product.Variants[0], &product.Variants[1]
	first.SKU, second.SKU = second.SKU, first.SKU
	first.Color, second.Color = second.Color, first.Color
	require.NoError(t, repo.Update(ctx, *product))
	got, err := repo.Get(ctx, "store-1", "p1")
	require.NoError(t, err)
	require.EqualValues(t, 2, got.Version)
	require.Equal(t, "TEE-W", got.Variants[0].SKU)
	require.Equal(t, "Black", got.Variants[1].Color)

	stolen := *got
	stolen.Variants = append([]catalogctx.Variant(nil), got.Variants...)
	stolen.Variants[0].SKU = "other-b"
	require.ErrorIs(t, repo.Update(ctx, stolen), catalogctx.ErrSKUUsed)

	require.NoError(t, repo.withTenantTx(ctx, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO customer_orders (id, store_id, customer_name, created_at, updated_at)
				VALUES ('o1', 'store-1', 'Alex', now(), now());
			INSERT INTO routed_orders (id, store_id, product_title, partner, quantity, customer_name, status,
					timeline_json, created_at, updated_at)
				VALUES ('r1', 'store-1', 'Tee', '', 1, 'Alex', 'queued', '[]', now(), now());
			INSERT INTO customer_order_lines
					(id, store_id, order_id, routed_order_id, position, product_id, variant_id, quantity, title)
				VALUES ('l1', 'store-1', 'o1', 'r1', 0, 'p1', 'p1-v1', 1, 'Tee')`)
		return err
	}))
	withoutOrdered := *got
	withoutOrdered.Variants = got.Variants[1:]
	require.ErrorIs(t, repo.Update(ctx, withoutOrdered), catalogctx.ErrVariantOrdered)
	withoutOther := *got
	withoutOther.Variants = got.Variants[:1]
	require.NoError(t, repo.Update(ctx, withoutOther))
	got, err = repo.Get(ctx, "store-1", "p1")
	require.NoError(t, err)
	require.Len(t, got.Variants, 1)
}

func TestRepositoryTwoUpdatesAtOnce(t *testing.T) {
	repo, ctx := newTestRepository(t)
	product := newTee(t, "p1", "store-1", "TEE")
	require.NoError(t, repo.Create(ctx, *product))

	errs := make([]error, 4)
	var group sync.WaitGroup
	for index := range errs {
		group.Go(func() { errs[index] = repo.Update(ctx, *product) })
	}
	group.Wait()
	saved := 0
	for _, err := range errs {
		if err == nil {
			saved++
			continue
		}
		require.ErrorIs(t, err, catalogctx.ErrProductStale)
	}
	require.Equal(t, 1, saved)
}
