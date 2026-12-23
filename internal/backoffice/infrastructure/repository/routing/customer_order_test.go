package routing

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	catalogapp "github.com/tuannm99/podzone/internal/backoffice/application/catalog"
	"github.com/tuannm99/podzone/internal/backoffice/application/operations"
	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	catalogmocks "github.com/tuannm99/podzone/internal/backoffice/domain/catalog/mocks"
	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	routingmocks "github.com/tuannm99/podzone/internal/backoffice/domain/routing/mocks"
	catalogrepo "github.com/tuannm99/podzone/internal/backoffice/infrastructure/repository/catalog"
	"github.com/tuannm99/podzone/internal/backoffice/runtime/scope"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
	"github.com/tuannm99/podzone/pkg/pdtenantdb"
	"github.com/tuannm99/podzone/pkg/testkit"
	"github.com/tuannm99/podzone/pkg/toolkit"
)

// orderFixture runs the real usecases on Postgres with two partners: "Shirts" makes
// t-shirts, "Posters" makes posters, and nobody makes mugs.
type orderFixture struct {
	ctx      context.Context
	repo     *OrderRoutingRepositoryImpl
	orders   operations.OrderRoutingUsecase
	products catalogctx.ProductUsecase
	tee      *catalogctx.Product
	poster   *catalogctx.Product
	mug      *catalogctx.Product
}

func newOrderFixture(t *testing.T) orderFixture {
	t.Helper()
	skipIfDockerUnavailable(t)
	info := testkit.PostgresInfo(t)
	const tenantID = "tenant-orders"
	manager := newRepositoryTestManager(t, info, map[string]pdtenantdb.Placement{
		tenantID: {
			TenantID:    tenantID,
			ClusterName: "pg-01",
			Mode:        pdtenantdb.ModeSchema,
			DBName:      info.DBName,
			SchemaName:  fmt.Sprintf("t_orders_%d", time.Now().UnixNano()),
		},
	})
	t.Cleanup(func() { _ = manager.CloseAll() })

	partner := func(id string, name string, productType string) routingctx.PartnerRoutingProfile {
		return routingctx.PartnerRoutingProfile{
			ID: id, Name: name, Status: "active",
			SupportedProductTypes: []string{productType},
			BaseFulfillmentCost:   "$9.00",
			ShippingCostRules:     []routingctx.PartnerShippingCostRule{{Region: "worldwide", Cost: "$4.00"}},
		}
	}
	partners := routingmocks.NewMockPartnerDirectory(t)
	partners.EXPECT().ListActivePartners(mock.Anything, tenantID).Return([]routingctx.PartnerRoutingProfile{
		partner("prt-1", "Shirts", "tshirt"), partner("prt-2", "Posters", "poster"),
	}, nil).Maybe()
	access := routingmocks.NewMockBuyerContactAccess(t)
	access.EXPECT().CanSeeBuyerContact(mock.Anything, "store-1").Return(true, nil).Maybe()

	designs := catalogmocks.NewMockDesignRevisions(t)
	designs.EXPECT().CheckRevision(mock.Anything, mock.Anything).Return(nil, nil).Maybe()

	repo := New(manager)
	products := catalogrepo.New(manager)
	fixture := orderFixture{
		ctx: scope.WithStoreContext(
			toolkit.WithTenantID(context.Background(), tenantID),
			scope.StoreContext{StoreID: "store-1"},
		),
		repo: repo,
		orders: operations.NewOrderRoutingInteractor(
			repo, repo, products, partners, access, nil, ddd.NewUUIDGenerator(), ddd.NewSystemClock(),
		),
		products: catalogapp.NewInteractor(products, partners, designs, ddd.NewUUIDGenerator(), ddd.NewSystemClock()),
	}
	fixture.tee = fixture.activeProduct(t, "Vintage Tee", "t-shirt", "TEE")
	fixture.poster = fixture.activeProduct(t, "Moon poster", "poster", "MOON")
	fixture.mug = fixture.activeProduct(t, "Mug", "mug", "MUG")
	return fixture
}

func (f orderFixture) activeProduct(t *testing.T, title, productType, sku string) *catalogctx.Product {
	t.Helper()
	product, err := f.products.CreateProduct(f.ctx, "", catalogctx.ProductContent{
		Title: title, ProductType: productType, Currency: "USD",
		Variants: []catalogctx.VariantContent{{SKU: sku, Color: "Black", BaseCost: "8", RetailPrice: "20"}},
	})
	require.NoError(t, err)
	product, err = f.products.SetProductStatus(f.ctx, "", product.ID, catalogctx.ProductStatusActive)
	require.NoError(t, err)
	return product
}

func orderOf(requestID string, products ...*catalogctx.Product) operations.CreateOrderCmd {
	cmd := operations.CreateOrderCmd{
		RequestID: requestID,
		Buyer:     orderctx.Buyer{Name: "Alex " + requestID, Email: "alex@example.com"},
		Address:   orderctx.Address{Line1: "1 Main St", City: "Berlin", Country: "DE"},
		Discount:  "0.01",
	}
	for _, product := range products {
		cmd.Lines = append(cmd.Lines, orderctx.OrderedVariant{VariantID: product.Variants[0].ID, Quantity: 1})
	}
	return cmd
}

func TestOrderSplitIntoFulfillmentOrdersThatShipSeparately(t *testing.T) {
	f := newOrderFixture(t)
	created, err := f.orders.CreateOrder(f.ctx, orderOf("req-1", f.mug, f.poster, f.tee))
	require.NoError(t, err)

	order, err := f.orders.GetOrder(f.ctx, "", created.ID)
	require.NoError(t, err)
	require.Equal(t, created.Buyer, order.Buyer)
	require.Equal(t, created.Address, order.Address)
	require.Equal(t, created.Total(), order.Total())
	require.Equal(t, created.Lines, order.Lines)
	require.Equal(t, "$0.01", order.Lines[2].Discount.Format())
	require.Len(t, order.FulfillmentOrders, 3)
	require.Equal(t, routingctx.RoutedOrderStatusRoutingBlocked, order.FulfillmentOrders[0].Status)
	posters, shirts := order.FulfillmentOrders[1], order.FulfillmentOrders[2]
	require.Equal(t, "Posters", posters.Partner)
	require.Equal(t, "prt-1", shirts.PartnerID)
	require.Equal(t, "$6.99", shirts.RealizedMargin.Format())
	require.Len(t, shirts.ActivityLog, 2)

	// Both change at once: neither makes the other stale.
	var group sync.WaitGroup
	errs := make([]error, 2)
	for index, id := range []string{posters.ID, shirts.ID} {
		group.Go(func() {
			_, errs[index] = f.orders.AdvanceRoutedOrder(f.ctx, operations.AdvanceRoutedOrderCmd{OrderID: id})
		})
	}
	group.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	_, err = f.orders.AdvanceRoutedOrder(f.ctx, operations.AdvanceRoutedOrderCmd{OrderID: shirts.ID})
	require.NoError(t, err)

	order, err = f.orders.GetOrder(f.ctx, "", created.ID)
	require.NoError(t, err)
	require.Equal(t, routingctx.RoutedOrderStatusRoutingBlocked, order.FulfillmentOrders[0].Status)
	require.Equal(t, routingctx.RoutedOrderStatusInProduction, order.FulfillmentOrders[1].Status)
	require.Equal(t, routingctx.RoutedOrderStatusShipped, order.FulfillmentOrders[2].Status)
}

func TestProductEditsDoNotChangeAnOrder(t *testing.T) {
	f := newOrderFixture(t)
	order, err := f.orders.CreateOrder(f.ctx, orderOf("req-1", f.tee))
	require.NoError(t, err)

	content := catalogctx.ProductContent{
		Title: "New name", ProductType: "hoodie", Currency: "EUR",
		Variants: []catalogctx.VariantContent{{
			ID: f.tee.Variants[0].ID, SKU: "NEW", Color: "Red", RetailPrice: "99",
		}},
	}
	edited, err := f.products.UpdateProduct(f.ctx, catalogctx.UpdateProductCmd{
		ID: f.tee.ID, Version: f.tee.Version, Content: content,
	})
	require.NoError(t, err)

	stored, err := f.orders.GetOrder(f.ctx, "", order.ID)
	require.NoError(t, err)
	require.Equal(t, order.Lines, stored.Lines)
	require.Equal(t, order.Total(), stored.Total())

	// An order copied from the version before the edit is refused.
	late := *order
	late.ID, late.RequestID = "late", "req-late"
	err = f.repo.CreateOrder(f.ctx, late, map[string]int64{f.tee.ID: f.tee.Version})
	require.ErrorIs(t, err, routingctx.ErrProductsChanged)
	_, err = f.products.SetProductStatus(f.ctx, "", edited.ID, catalogctx.ProductStatusArchived)
	require.NoError(t, err)
	err = f.repo.CreateOrder(f.ctx, late, map[string]int64{f.tee.ID: edited.Version + 1})
	require.ErrorIs(t, err, routingctx.ErrProductsChanged)
}

// Acceptance criterion 6 of PZEP-0026.
func TestOrderKeepsTheDesignItWasPlacedWith(t *testing.T) {
	f := newOrderFixture(t)
	placeOrder := func(requestID string) *routingctx.Order {
		order, err := f.orders.CreateOrder(f.ctx, orderOf(requestID, f.tee))
		require.NoError(t, err)
		stored, err := f.orders.GetOrder(f.ctx, "", order.ID)
		require.NoError(t, err)
		require.Equal(t, stored.Lines, stored.FulfillmentOrders[0].Lines)
		return stored
	}
	require.Empty(t, placeOrder("req-1").Lines[0].DesignRevisionID)

	approved, err := f.products.ApproveDesign(f.ctx, "", f.tee.ID, "revision-1")
	require.NoError(t, err)
	require.Equal(t, f.tee.Version+1, approved.Version)
	first := placeOrder("req-2")
	require.Equal(t, "revision-1", first.Lines[0].DesignRevisionID)

	_, err = f.products.ApproveDesign(f.ctx, "", f.tee.ID, "revision-2")
	require.NoError(t, err)
	require.Equal(t, "revision-2", placeOrder("req-3").Lines[0].DesignRevisionID)
	stored, err := f.orders.GetOrder(f.ctx, "", first.ID)
	require.NoError(t, err)
	require.Equal(t, "revision-1", stored.Lines[0].DesignRevisionID)

	product, err := f.products.GetProduct(f.ctx, "", f.tee.ID)
	require.NoError(t, err)
	require.Equal(t, "revision-2", product.ApprovedDesignRevisionID)
}

func TestSameRequestAtOnceCreatesOneOrder(t *testing.T) {
	f := newOrderFixture(t)
	ids := make([]string, 6)
	errs := make([]error, len(ids))
	var group sync.WaitGroup
	for index := range ids {
		group.Go(func() {
			order, err := f.orders.CreateOrder(f.ctx, orderOf("req-1", f.tee, f.poster))
			errs[index] = err
			if err == nil {
				ids[index] = order.ID
			}
		})
	}
	group.Wait()
	for index := range ids {
		require.NoError(t, errs[index])
		require.Equal(t, ids[0], ids[index])
	}
	page, err := f.orders.ListOrderPage(f.ctx, operations.ListOrderPageQuery{})
	require.NoError(t, err)
	require.EqualValues(t, 1, page.Total)
	require.Len(t, page.Items[0].FulfillmentOrders, 2)
}

func TestOrderListFiltersByComputedStatus(t *testing.T) {
	f := newOrderFixture(t)
	states := []struct{ first, firstIssue, second string }{
		{"queued", "", "queued"},
		{"queued", "", "in_production"},
		{"in_production", "", "shipped"},
		{"shipped", "", "shipped"},
		{"shipped", "resolved", "shipped"},
		{"shipped", "", "routing_blocked"},
		{"shipped", "open", "shipped"},
		{"queued", "escalated", "queued"},
	}
	for index, state := range states {
		order, err := f.orders.CreateOrder(f.ctx, orderOf(fmt.Sprintf("req-%d", index), f.tee, f.poster))
		require.NoError(t, err)
		require.NoError(t, f.repo.withTenantTx(f.ctx, func(tx *sqlx.Tx) error {
			for part, status := range []string{state.first, state.second} {
				issue := ""
				if part == 0 {
					issue = state.firstIssue
				}
				if _, err := tx.ExecContext(
					f.ctx,
					`UPDATE routed_orders SET status = $1, exception_status = $2 WHERE id = $3`,
					status, issue, order.FulfillmentOrders[part].ID,
				); err != nil {
					return err
				}
			}
			return nil
		}))
	}

	all, err := f.repo.ListOrderPage(f.ctx, "store-1", collection.Query{PageSize: 50})
	require.NoError(t, err)
	expected := map[string]int{}
	for _, order := range all.Items {
		expected[order.Status()]++
	}
	require.Len(t, expected, 5)
	for status, count := range expected {
		page, err := f.repo.ListOrderPage(f.ctx, "store-1", collection.Query{
			Filters: []collection.Filter{{Field: "status", Operator: collection.FilterEqual, Values: []string{status}}},
		})
		require.NoError(t, err)
		require.EqualValues(t, count, page.Total, status)
		for _, order := range page.Items {
			require.Equal(t, status, order.Status())
		}
	}

	for search, want := range map[string]int{"alex req-3": 1, "moon": len(states), "tee": len(states), "nobody": 0} {
		page, err := f.repo.ListOrderPage(f.ctx, "store-1", collection.Query{Search: search})
		require.NoError(t, err)
		require.EqualValues(t, want, page.Total, search)
	}
	other, err := f.repo.ListOrderPage(f.ctx, "store-2", collection.Query{})
	require.NoError(t, err)
	require.Zero(t, other.Total)
	_, err = f.repo.GetOrder(f.ctx, "store-2", all.Items[0].ID)
	require.ErrorIs(t, err, routingctx.ErrOrderNotFound)

	// The margin of these is 20 - 0.01 or 20, less 13.
	margins, err := f.repo.ListPageByStore(f.ctx, "store-1", collection.Query{
		SortBy: "realizedMargin",
		Filters: []collection.Filter{{
			Field: "realizedMargin", Operator: collection.FilterLessThan, Values: []string{"7"},
		}},
	})
	require.NoError(t, err)
	require.EqualValues(t, len(states), margins.Total)
}
