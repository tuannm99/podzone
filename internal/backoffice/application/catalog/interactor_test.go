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
	products := NewInteractor(repo, partners, ddd.NewUUIDGenerator(), ddd.NewFixedClock(time.Now()))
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
	updated, err := products.UpdateProduct(ctx, catalogctx.UpdateProductCmd{ID: product.ID, Version: 1, Content: content})
	require.NoError(t, err)
	require.EqualValues(t, 2, updated.Version)

	_, err = products.UpdateProduct(ctx, catalogctx.UpdateProductCmd{ID: product.ID, Version: 7, Content: content})
	require.ErrorIs(t, err, catalogctx.ErrProductStale)
}
