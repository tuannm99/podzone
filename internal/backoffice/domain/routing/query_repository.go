package routing

import (
	"context"

	"github.com/tuannm99/podzone/pkg/collection"
)

type RoutedOrderReadModelRepository interface {
	ListPageByStore(
		ctx context.Context,
		storeID string,
		query collection.Query,
	) (collection.Page[RoutedOrder], error)
	ListActivityFeed(
		ctx context.Context,
		query RoutedOrderActivityFeedQuery,
	) (*RoutedOrderActivityFeedPage, error)
	// GetByID returns ErrRoutedOrderNotFound for an order of another store too.
	GetByID(ctx context.Context, storeID string, id string) (*RoutedOrder, error)
}
