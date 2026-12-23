package store

import (
	"context"

	"github.com/tuannm99/podzone/pkg/collection"
)

// StoreAccess decides which stores the current user may see.
type StoreAccess interface {
	ReadableStoreIDs(ctx context.Context, storeIDs []string) ([]string, error)
}

type StoreRepository interface {
	ListIDs(ctx context.Context) ([]string, error)
	// FindPage returns only stores in storeIDs.
	FindPage(ctx context.Context, storeIDs []string, query collection.Query) (collection.Page[Store], error)
	FindByID(ctx context.Context, id string) (*Store, error)
	Create(ctx context.Context, store Store) error
	Bootstrap(ctx context.Context, store Store) error
	UpdateStatus(ctx context.Context, id string, status string) error
}
