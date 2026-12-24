package guard_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/limits"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

func TestAWorkspaceHasSoManyStores(t *testing.T) {
	s := shoptest.New(t, "store_limit")
	s.Limits = map[string]int64{limits.Stores: 4}
	add := func(name string) error {
		_, err := s.Records.Create(t.Context(), entities.Stores, shoptest.Data(shoptest.Object{"name": name}), s.Admin, nil)
		return err
	}
	// The workspace has one. Ten more at once must not all see that there is room.
	var group sync.WaitGroup
	refused := make([]error, 10)
	for i := range refused {
		group.Go(func() { refused[i] = add(fmt.Sprint("Shop ", i)) })
	}
	group.Wait()
	made := 0
	for _, err := range refused {
		if err == nil {
			made++
			continue
		}
		shoptest.RequireError(t, err, 409, "")
		require.ErrorContains(t, err, "at most 4 stores")
	}
	require.Equal(t, 3, made)

	s.Limits[limits.Stores] = 5
	require.NoError(t, add("One more"))
	require.Error(t, add("Too many"))
	s.Limits[limits.Stores] = 0
	require.NoError(t, add("No limit"))
}

func TestAStoreHasSoManyProducts(t *testing.T) {
	s := shoptest.New(t, "product_limit")
	s.Limits = map[string]int64{limits.ProductsPerStore: 3}
	other := s.Add(entities.Stores, shoptest.Object{"name": "Other"})
	designer := s.As(roles.Designer)
	add := func(store any, title string) error {
		_, err := s.Records.Create(t.Context(), entities.Products, shoptest.Data(shoptest.Object{
			"storeId": store, "title": title, "productType": "mug", "currency": "USD",
		}), designer, nil)
		return err
	}
	var group sync.WaitGroup
	refused := make([]error, 8)
	for i := range refused {
		group.Go(func() { refused[i] = add(s.Store, fmt.Sprint("Mug ", i)) })
	}
	group.Wait()
	made := 0
	for _, err := range refused {
		if err == nil {
			made++
			continue
		}
		shoptest.RequireError(t, err, 409, "")
		require.ErrorContains(t, err, "at most 3 products")
	}
	require.Equal(t, 3, made)

	// Another store has its own room, and nobody finds out how full a store is that they cannot see.
	s.Add(entities.Products, shoptest.Object{
		"storeId": other, "title": "Mug", "productType": "mug", "currency": "USD",
	})
	s.Limits[limits.ProductsPerStore] = 1
	err := add(other, "Not mine")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "at most")

	s.Limits[limits.ProductsPerStore] = 0
	require.NoError(t, add(s.Store, "No limit"))
}
