package operations

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
)

// PlacementInteractor creates customer orders, splits them between partners, and
// reads them back.
type PlacementInteractor struct {
	orders        routingctx.CustomerOrderRepository
	products      catalogctx.ProductRepository
	partners      routingctx.PartnerDirectory
	contactAccess routingctx.BuyerContactAccess
	events        ddd.EventDispatcher
	ids           ddd.IDGenerator
	clock         ddd.Clock
}

func NewPlacementInteractor(
	orders routingctx.CustomerOrderRepository,
	products catalogctx.ProductRepository,
	partners routingctx.PartnerDirectory,
	contactAccess routingctx.BuyerContactAccess,
	dispatcher ddd.EventDispatcher,
	ids ddd.IDGenerator,
	clock ddd.Clock,
) *PlacementInteractor {
	return &PlacementInteractor{
		orders:        orders,
		products:      products,
		partners:      partners,
		contactAccess: contactAccess,
		events:        dispatcher,
		ids:           ids,
		clock:         clock,
	}
}

func (i *PlacementInteractor) CreateOrder(
	ctx context.Context,
	cmd orderctx.CreateOrderCmd,
) (*routingctx.Order, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, cmd.StoreID)
	if err != nil {
		return nil, err
	}
	cmd.StoreID = storeID
	if cmd, err = cmd.Normalize(); err != nil {
		return nil, err
	}
	if existing, err := i.orderOfRequest(ctx, cmd); existing != nil || err != nil {
		return existing, err
	}

	lines, versions, err := orderableLines(ctx, i.products, storeID, cmd.Lines)
	if err != nil {
		return nil, err
	}
	partners, err := activePartners(ctx, i.partners)
	if err != nil {
		return nil, err
	}
	order, domainEvents, err := i.place(cmd, lines, partners, routingctx.ActivityActorFromContext(ctx))
	if err != nil {
		return nil, err
	}

	err = i.orders.CreateOrder(ctx, *order, versions)
	if errors.Is(err, routingctx.ErrRequestIDUsed) {
		// The same request ran at the same time and was first.
		return i.orderOfRequest(ctx, cmd)
	}
	if err != nil {
		return nil, err
	}
	if err := dispatchDomainEvents(ctx, i.events, domainEvents); err != nil {
		return nil, err
	}
	return order, nil
}

func (i *PlacementInteractor) GetOrder(
	ctx context.Context,
	storeID string,
	orderID string,
) (*routingctx.Order, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, storeID)
	if err != nil {
		return nil, err
	}
	order, err := i.orders.GetOrder(ctx, storeID, strings.TrimSpace(orderID))
	if err != nil {
		return nil, err
	}
	visible, err := i.contactAccess.CanSeeBuyerContact(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if !visible {
		hidden := order.WithoutContact()
		return &hidden, nil
	}
	return order, nil
}

func (i *PlacementInteractor) ListOrderPage(
	ctx context.Context,
	query orderctx.ListOrderPageQuery,
) (collection.Page[routingctx.Order], error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, query.StoreID)
	if err != nil {
		return collection.Page[routingctx.Order]{}, err
	}
	page, err := i.orders.ListOrderPage(ctx, storeID, query.Collection.Normalize())
	if err != nil {
		return page, err
	}
	visible, err := i.contactAccess.CanSeeBuyerContact(ctx, storeID)
	if err != nil {
		return collection.Page[routingctx.Order]{}, err
	}
	if !visible {
		for index := range page.Items {
			page.Items[index] = page.Items[index].WithoutContact()
		}
	}
	return page, nil
}

func (i *PlacementInteractor) orderOfRequest(
	ctx context.Context,
	cmd orderctx.CreateOrderCmd,
) (*routingctx.Order, error) {
	existing, err := i.orders.FindOrderByRequestID(ctx, cmd.StoreID, cmd.RequestID)
	if err != nil || existing == nil {
		return nil, err
	}
	if !existing.Matches(cmd) {
		return nil, routingctx.ErrRequestIDReused
	}
	return existing, nil
}

func (i *PlacementInteractor) place(
	cmd orderctx.CreateOrderCmd,
	routingLines []routingctx.RoutingLine,
	partners []routingctx.PartnerRoutingProfile,
	actor string,
) (*routingctx.Order, []ddd.DomainEvent, error) {
	now := i.clock.Now()
	orderID, err := i.ids.NewID("order")
	if err != nil {
		return nil, nil, err
	}
	lines := make([]orderctx.Line, 0, len(routingLines))
	for _, line := range routingLines {
		id, err := i.ids.NewID("line")
		if err != nil {
			return nil, nil, err
		}
		line.ID = id.String()
		lines = append(lines, line.Line)
	}
	currency := lines[0].UnitPrice.Currency()
	customerOrder, err := orderctx.NewCustomerOrder(orderID.String(), cmd, currency, lines, now)
	if err != nil {
		return nil, nil, err
	}
	// Routing compares what the buyer pays, so it needs the discounts.
	for index := range routingLines {
		routingLines[index].Line = customerOrder.Lines[index]
	}

	order := &routingctx.Order{CustomerOrder: *customerOrder}
	var domainEvents []ddd.DomainEvent
	destination := routingctx.DestinationForCountry(cmd.Address.Country)
	for _, part := range routingctx.PlanRouting(routingLines, destination, partners) {
		id, err := i.ids.NewID("fulfillment")
		if err != nil {
			return nil, nil, err
		}
		for _, index := range part.Lines {
			order.Lines[index].RoutedOrderID = id.String()
		}
		routedOrder, events, err := newRoutedOrder(id.String(), order.CustomerOrder, part, actor, now)
		if err != nil {
			return nil, nil, err
		}
		order.FulfillmentOrders = append(order.FulfillmentOrders, *routedOrder)
		domainEvents = append(domainEvents, events...)
	}
	return order, domainEvents, nil
}

func newRoutedOrder(
	id string,
	order orderctx.CustomerOrder,
	part routingctx.RoutingPart,
	actor string,
	now time.Time,
) (*routingctx.RoutedOrder, []ddd.DomainEvent, error) {
	zero := shared.ZeroMoney(order.Currency)
	routedOrder := &routingctx.RoutedOrder{
		ID:               id,
		StoreID:          order.StoreID,
		CustomerOrderID:  order.ID,
		Currency:         order.Currency,
		Country:          order.Address.Country,
		Total:            zero,
		BaseCostSnapshot: zero,
		FulfillmentCost:  part.FulfillmentCost.In(order.Currency),
		ShippingCost:     part.ShippingCost.In(order.Currency),
		IssueCost:        zero,
		ShipmentStatus:   routingctx.RoutedOrderShipmentStatusAwaitingLabel,
		IssueResolution:  routingctx.RoutedOrderIssueResolutionMonitor,
		CreatedAt:        now,
	}
	for _, index := range part.Lines {
		line := order.Lines[index]
		routedOrder.Lines = append(routedOrder.Lines, line)
		routedOrder.Quantity += line.Quantity
		routedOrder.Total = routedOrder.Total.Add(line.Revenue())
		routedOrder.BaseCostSnapshot = routedOrder.BaseCostSnapshot.Add(line.UnitBaseCost.MulInt(line.Quantity))
	}
	routedOrder.ProductTitle = routingctx.SummarizeTitle(routedOrder.Lines)
	routedOrder.RealizedMargin = routedOrder.Total.
		Sub(routedOrder.FulfillmentCost).
		Sub(routedOrder.ShippingCost)

	partnerName := ""
	if part.Partner != nil {
		partnerName = part.Partner.Name
		routedOrder.PartnerID = part.Partner.ID
	}
	aggregate, changes, err := orderctx.ReceiveFulfillmentOrder(orderctx.ReceiveFulfillmentOrderInput{
		ID:                 id,
		StoreID:            order.StoreID,
		ProductTitle:       routedOrder.ProductTitle,
		Quantity:           routedOrder.Quantity,
		CustomerName:       order.Buyer.Name,
		Partner:            partnerName,
		RoutingBlockCode:   part.BlockCode,
		RoutingBlockReason: part.BlockReason,
		Now:                now,
	})
	if err != nil {
		return nil, nil, err
	}
	routedOrder.CustomerName = order.Buyer.Name
	applyOrderSnapshot(routedOrder, aggregate.Snapshot())

	changes[0].Details = append(
		changes[0].Details,
		orderctx.ActivityDetail{Key: "lines", Value: fmt.Sprintf("%d", len(routedOrder.Lines))},
		orderctx.ActivityDetail{Key: "ship_country", Value: order.Address.Country},
	)
	changes[1].Details = append(
		changes[1].Details,
		orderctx.ActivityDetail{Key: "routing_summary", Value: part.Summary},
		orderctx.ActivityDetail{Key: "expected_margin", Value: routedOrder.RealizedMargin.Format()},
	)
	for _, change := range changes {
		recordOrderChange(routedOrder, actor, change, now)
	}
	return routedOrder, collectDomainEvents(aggregate.PullEvents()), nil
}

// orderableLines copies the variants of the store that can be ordered now, and
// returns the versions of their products.
func orderableLines(
	ctx context.Context,
	products catalogctx.ProductRepository,
	storeID string,
	ordered []orderctx.OrderedVariant,
) ([]routingctx.RoutingLine, map[string]int64, error) {
	variantIDs := make([]string, 0, len(ordered))
	for _, line := range ordered {
		variantIDs = append(variantIDs, line.VariantID)
	}
	found, err := products.ListByVariantIDs(ctx, storeID, variantIDs)
	if err != nil {
		return nil, nil, err
	}
	productByVariant := make(map[string]*catalogctx.Product, len(ordered))
	for index := range found {
		for _, variant := range found[index].Variants {
			productByVariant[variant.ID] = &found[index]
		}
	}

	versions := make(map[string]int64, len(found))
	lines := make([]routingctx.RoutingLine, 0, len(ordered))
	for _, line := range ordered {
		product := productByVariant[line.VariantID]
		if product == nil {
			return nil, nil, &shared.NotFoundError{Message: "variant not found"}
		}
		variant, err := product.OrderableVariant(line.VariantID)
		if err != nil {
			return nil, nil, err
		}
		if len(lines) > 0 && lines[0].UnitPrice.Currency() != product.Currency {
			return nil, nil, routingctx.ErrMixedCurrencies
		}
		versions[product.ID] = product.Version
		lines = append(lines, routingctx.RoutingLine{
			Line: orderctx.Line{
				ProductID:    product.ID,
				VariantID:    variant.ID,
				Quantity:     line.Quantity,
				Title:        product.Title,
				ProductType:  product.ProductType,
				SKU:          variant.SKU,
				Color:        variant.Color,
				Size:         variant.Size,
				UnitPrice:    variant.RetailPrice,
				UnitBaseCost: variant.BaseCost,

				DesignRevisionID: product.ApprovedDesignRevisionID,
			},
			PreferredPartnerID: product.PreferredPartnerID,
		})
	}
	return lines, versions, nil
}
