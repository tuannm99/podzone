package routing

import (
	"context"

	"github.com/tuannm99/podzone/pkg/collection"
)

type OrderRoutingRepository interface {
	RoutedOrderReadModelRepository

	// Update saves one fulfillment order if the stored version is still
	// order.AggregateVersion. Its lines and customer order do not change.
	Update(ctx context.Context, order RoutedOrder) (*RoutedOrder, error)
}

type CustomerOrderRepository interface {
	// CreateOrder saves the order with its lines and fulfillment orders in one
	// transaction. productVersions are the versions the lines were copied from; if
	// one changed since, it returns ErrProductsChanged. It returns ErrRequestIDUsed
	// if the store already has an order with the request id.
	CreateOrder(ctx context.Context, order Order, productVersions map[string]int64) error
	// GetOrder returns ErrOrderNotFound for an order of another store too.
	GetOrder(ctx context.Context, storeID string, id string) (*Order, error)
	// FindOrderByRequestID returns nil if there is none.
	FindOrderByRequestID(ctx context.Context, storeID string, requestID string) (*Order, error)
	// ListOrderPage leaves out the activity logs.
	ListOrderPage(ctx context.Context, storeID string, query collection.Query) (collection.Page[Order], error)
}

type PartnerDirectory interface {
	ListActivePartners(ctx context.Context, tenantID string) ([]PartnerRoutingProfile, error)
}

// BuyerContactAccess tells whether the current user may see the email, phone and
// address of buyers.
type BuyerContactAccess interface {
	CanSeeBuyerContact(ctx context.Context, storeID string) (bool, error)
}
