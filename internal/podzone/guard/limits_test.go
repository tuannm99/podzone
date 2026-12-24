package guard_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/limits"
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
