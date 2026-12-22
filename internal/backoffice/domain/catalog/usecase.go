package catalog

import (
	"context"

	"github.com/tuannm99/podzone/pkg/collection"
)

type UpdateProductCmd struct {
	StoreID string
	ID      string
	// Version is the one the user was looking at.
	Version int64
	Content ProductContent
}

type ProductUsecase interface {
	ListProducts(ctx context.Context, storeID string, query collection.Query) (collection.Page[Product], error)
	GetProduct(ctx context.Context, storeID string, id string) (*Product, error)
	CreateProduct(ctx context.Context, storeID string, content ProductContent) (*Product, error)
	UpdateProduct(ctx context.Context, cmd UpdateProductCmd) (*Product, error)
	SetProductStatus(ctx context.Context, storeID string, id string, status string) (*Product, error)
	// ApproveDesign makes new orders print the revision.
	ApproveDesign(ctx context.Context, storeID string, id string, revisionID string) (*Product, error)
}
