package catalog

import (
	"context"

	"github.com/tuannm99/podzone/pkg/collection"
)

type ProductRepository interface {
	ListPage(ctx context.Context, storeID string, query collection.Query) (collection.Page[Product], error)
	// Get returns ErrProductNotFound for a product of another store too.
	Get(ctx context.Context, storeID string, id string) (*Product, error)
	// ListByVariantIDs returns each product that has one of the variants, with all
	// of its variants.
	ListByVariantIDs(ctx context.Context, storeID string, variantIDs []string) ([]Product, error)
	Create(ctx context.Context, product Product) error
	// Update replaces the product if the stored version is still product.Version, and
	// raises the version by one. It returns ErrProductStale otherwise.
	Update(ctx context.Context, product Product) error
}

// DesignRevisions is the Mockup service.
type DesignRevisions interface {
	// CheckRevision returns why the revision cannot be approved, or nothing. It returns
	// ErrDesignRevisionNotFound for a revision of another product or store too.
	CheckRevision(ctx context.Context, check DesignRevisionCheck) (problems []string, err error)
}

type DesignRevisionCheck struct {
	TenantID   string
	StoreID    string
	ProductID  string
	RevisionID string
	Colors     []string
}
