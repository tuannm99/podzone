package store

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	storectx "github.com/tuannm99/podzone/internal/backoffice/domain/store"
	storemocks "github.com/tuannm99/podzone/internal/backoffice/domain/store/mocks"
	"github.com/tuannm99/podzone/pkg/collection"
)

func TestListStores_AsksForTheReadableOnes(t *testing.T) {
	repo := storemocks.NewMockStoreRepository(t)
	access := storemocks.NewMockStoreAccess(t)
	stores := NewInteractor(repo, access, nil, nil)
	repo.EXPECT().ListIDs(mock.Anything).Return([]string{"a", "b"}, nil)

	access.EXPECT().ReadableStoreIDs(mock.Anything, []string{"a", "b"}).Return([]string{"b"}, nil).Once()
	repo.EXPECT().FindPage(mock.Anything, []string{"b"}, mock.Anything).
		Return(collection.Page[storectx.Store]{Total: 1}, nil).Once()
	page, err := stores.ListStores(context.Background(), storectx.ListStoresQuery{})
	require.NoError(t, err)
	require.Equal(t, int64(1), page.Total)

	// No answer from IAM must not show an unfiltered or an empty list.
	access.EXPECT().ReadableStoreIDs(mock.Anything, mock.Anything).Return(nil, errors.New("down")).Once()
	_, err = stores.ListStores(context.Background(), storectx.ListStoresQuery{})
	require.Error(t, err)
}
