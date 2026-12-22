package catalog

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	catalogmocks "github.com/tuannm99/podzone/internal/backoffice/domain/catalog/mocks"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	routingmocks "github.com/tuannm99/podzone/internal/backoffice/domain/routing/mocks"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/internal/backoffice/runtime/scope"
	"github.com/tuannm99/podzone/pkg/ddd"
	"github.com/tuannm99/podzone/pkg/toolkit"
)

func TestPreferredPartnerIsCheckedWhenItChanges(t *testing.T) {
	ctx := scope.WithStoreContext(
		toolkit.WithTenantID(context.Background(), "tenant-1"),
		scope.StoreContext{StoreID: "store-1"},
	)
	repo := catalogmocks.NewMockProductRepository(t)
	partners := routingmocks.NewMockPartnerDirectory(t)
	products := NewInteractor(repo, partners, nil, ddd.NewUUIDGenerator(), ddd.NewFixedClock(time.Now()))
	content := catalogctx.ProductContent{Title: "Mug", ProductType: "mug", Currency: "USD", PreferredPartnerID: "prt-1"}

	partners.EXPECT().ListActivePartners(mock.Anything, "tenant-1").Return(nil, nil).Once()
	_, err := products.CreateProduct(ctx, "", content)
	require.ErrorIs(t, err, catalogctx.ErrPartnerNotFound)

	partners.EXPECT().ListActivePartners(mock.Anything, "tenant-1").Return(nil, errors.New("partner down")).Once()
	_, err = products.CreateProduct(ctx, "", content)
	require.EqualError(t, err, "partner down")

	partners.EXPECT().ListActivePartners(mock.Anything, "tenant-1").
		Return([]routingctx.PartnerRoutingProfile{{ID: "prt-1"}}, nil).Once()
	repo.EXPECT().Create(mock.Anything, mock.Anything).Return(nil).Once()
	product, err := products.CreateProduct(ctx, "", content)
	require.NoError(t, err)

	// The partner is not asked again for an edit that keeps it.
	repo.EXPECT().Get(mock.Anything, "store-1", product.ID).
		RunAndReturn(func(context.Context, string, string) (*catalogctx.Product, error) {
			stored := *product
			return &stored, nil
		})
	repo.EXPECT().Update(mock.Anything, mock.Anything).Return(nil).Once()
	content.Title = "Big mug"
	updated, err := products.UpdateProduct(
		ctx,
		catalogctx.UpdateProductCmd{ID: product.ID, Version: 1, Content: content},
	)
	require.NoError(t, err)
	require.EqualValues(t, 2, updated.Version)

	_, err = products.UpdateProduct(ctx, catalogctx.UpdateProductCmd{ID: product.ID, Version: 7, Content: content})
	require.ErrorIs(t, err, catalogctx.ErrProductStale)
}

func TestApproveDesignChecksTheActiveColors(t *testing.T) {
	ctx := scope.WithStoreContext(
		toolkit.WithTenantID(context.Background(), "tenant-1"),
		scope.StoreContext{StoreID: "store-1"},
	)
	variant := func(sku, color, status string) catalogctx.Variant {
		return catalogctx.Variant{ID: sku, SKU: sku, Color: color, Status: status}
	}
	var stored catalogctx.Product
	repo := catalogmocks.NewMockProductRepository(t)
	repo.EXPECT().Get(mock.Anything, "store-1", "product-1").
		RunAndReturn(func(context.Context, string, string) (*catalogctx.Product, error) {
			found := stored
			return &found, nil
		})
	designs := catalogmocks.NewMockDesignRevisions(t)
	products := NewInteractor(repo, nil, designs, ddd.NewUUIDGenerator(), ddd.NewFixedClock(time.Now()))
	approve := func(variants ...catalogctx.Variant) (*catalogctx.Product, error) {
		stored = catalogctx.Product{ID: "product-1", StoreID: "store-1", Version: 4, Variants: variants}
		return products.ApproveDesign(ctx, "", "product-1", "revision-1")
	}
	var precondition *shared.PreconditionError

	_, err := approve(variant("a", "White", catalogctx.VariantStatusArchived))
	require.ErrorAs(t, err, &precondition)
	_, err = approve(variant("a", "", catalogctx.VariantStatusActive))
	require.ErrorAs(t, err, &precondition)
	require.Contains(t, err.Error(), "variant a needs a color")

	check := catalogctx.DesignRevisionCheck{
		TenantID: "tenant-1", StoreID: "store-1", ProductID: "product-1", RevisionID: "revision-1",
		Colors: []string{"White", "Black"},
	}
	variants := []catalogctx.Variant{
		variant("a", "White", catalogctx.VariantStatusActive),
		variant("b", "White", catalogctx.VariantStatusActive),
		variant("c", "Pink", catalogctx.VariantStatusArchived),
		variant("d", "Black", catalogctx.VariantStatusActive),
	}
	designs.EXPECT().CheckRevision(mock.Anything, check).Return([]string{"no mockup", "low resolution"}, nil).Once()
	_, err = approve(variants...)
	require.ErrorAs(t, err, &precondition)
	require.EqualError(t, err, "no mockup; low resolution")

	designs.EXPECT().CheckRevision(mock.Anything, check).Return(nil, catalogctx.ErrDesignRevisionNotFound).Once()
	_, err = approve(variants...)
	require.ErrorIs(t, err, catalogctx.ErrDesignRevisionNotFound)

	designs.EXPECT().CheckRevision(mock.Anything, check).Return(nil, nil).Once()
	repo.EXPECT().Update(mock.Anything, mock.MatchedBy(func(product catalogctx.Product) bool {
		return product.ApprovedDesignRevisionID == "revision-1" && product.Version == 4
	})).Return(nil).Once()
	product, err := approve(variants...)
	require.NoError(t, err)
	require.EqualValues(t, 5, product.Version)
}
