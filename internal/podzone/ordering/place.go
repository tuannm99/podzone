package ordering

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/tenancy"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

type lineInput struct {
	VariantID string `json:"variantId"`
	Quantity  int    `json:"quantity"`
}

type placeInput struct {
	StoreID   uuid.UUID `json:"storeId"`
	RequestID string    `json:"requestId"`
	Reference string    `json:"reference"`

	CustomerName string `json:"customerName"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	AddressLine1 string `json:"addressLine1"`
	AddressLine2 string `json:"addressLine2"`
	City         string `json:"city"`
	Region       string `json:"region"`
	PostalCode   string `json:"postalCode"`
	Country      string `json:"country"`

	Lines []lineInput `json:"lines"`

	ShippingCharged amount `json:"shippingCharged"`
	Discount        amount `json:"discount"`
	Tax             amount `json:"tax"`
}

func (in placeInput) request() orders.Request {
	return orders.Request{
		ID:        in.RequestID,
		Reference: in.Reference,
		Buyer:     orders.Buyer{Name: in.CustomerName, Email: in.Email, Phone: in.Phone},
		Address: orders.Address{
			Line1: in.AddressLine1, Line2: in.AddressLine2, City: in.City, Region: in.Region,
			PostalCode: in.PostalCode, Country: in.Country,
		},
		Lines:           ordered(in.Lines),
		ShippingCharged: string(in.ShippingCharged),
		Discount:        string(in.Discount),
		Tax:             string(in.Tax),
	}
}

func ordered(lines []lineInput) []orders.OrderedVariant {
	out := make([]orders.OrderedVariant, 0, len(lines))
	for _, line := range lines {
		out = append(out, Ordered(line.VariantID, line.Quantity))
	}
	return out
}

// Ordered has one form of the id, so the same variant twice is seen.
func Ordered(variant string, quantity int) orders.OrderedVariant {
	variant = strings.TrimSpace(variant)
	if parsed, err := uuid.Parse(variant); err == nil {
		variant = parsed.String()
	}
	return orders.OrderedVariant{VariantID: variant, Quantity: quantity}
}

type placed struct {
	ID     uuid.UUID `json:"id"`
	Status string    `json:"status"`
	// Created is false when the request had made the order before.
	Created bool `json:"created"`
}

// place makes an order. The same request id returns the first order, so a client can repeat a request
// that got no answer.
func (s service) place(ctx context.Context, a *action.Ctx, in placeInput) (placed, error) {
	request, err := in.request().Normalize()
	if err != nil {
		return placed{}, asError(err)
	}
	out, err := create(ctx, a, in.StoreID, request)
	refused, ok := action.AsError(asError(err))
	if !ok {
		return out, asError(err)
	}
	// It may be refused because the first order is there, or because something changed since then.
	found, err := repeated(ctx, a, in.StoreID, request)
	if err != nil {
		return placed{}, err
	}
	if found != nil {
		return *found, nil
	}
	return placed{}, refused
}

// repeated finds the order that the request made before.
func repeated(ctx context.Context, a *action.Ctx, store uuid.UUID, request orders.Request) (*placed, error) {
	found, err := records.All[orderData](ctx, a.Records, a.RC, entities.Orders, "",
		[2]string{entities.StoreField, store.String()}, [2]string{"requestId", request.ID})
	if err != nil || len(found) == 0 {
		return nil, err
	}
	first := found[0]
	contacts, err := records.All[contactData](ctx, a.Records, a.RC, entities.OrderContacts, "",
		[2]string{entities.OrderField, first.ID.String()})
	if err != nil {
		return nil, err
	}
	lines, err := linesOf(ctx, a, entities.OrderField, first.ID, first.Data.Currency)
	if err != nil {
		return nil, err
	}
	order := orders.Order{
		Buyer:           orders.Buyer{Name: first.Data.CustomerName},
		Address:         orders.Address{Country: first.Data.Country},
		Currency:        first.Data.Currency,
		ShippingCharged: first.Data.ShippingCharged.in(first.Data.Currency),
		Discount:        first.Data.Discount.in(first.Data.Currency),
		Tax:             first.Data.Tax.in(first.Data.Currency),
		Lines:           lines,
	}
	for _, contact := range contacts {
		order.Buyer.Email, order.Buyer.Phone = contact.Data.Email, contact.Data.Phone
		order.Address = orders.Address{
			Line1: contact.Data.AddressLine1, Line2: contact.Data.AddressLine2, City: contact.Data.City,
			Region: contact.Data.Region, PostalCode: contact.Data.PostalCode, Country: first.Data.Country,
		}
	}
	if !order.Matches(request) {
		return nil, action.Conflict("request_id_reused", "The request id was used for a different order.")
	}
	return &placed{ID: first.ID, Status: first.Data.Status}, nil
}

func create(ctx context.Context, a *action.Ctx, store uuid.UUID, request orders.Request) (placed, error) {
	currency, routed, productOf, err := variantLines(ctx, a, store, request.Lines)
	if err != nil {
		return placed{}, err
	}
	with, err := makersOf(ctx, a, productOf)
	if err != nil {
		return placed{}, err
	}
	order, err := planFrom(action.NewID(), store, request, basket{currency, routed, productOf}, with, nil)
	if err != nil {
		return placed{}, err
	}
	// Nothing here goes on after a write that was refused, so it needs no savepoint.
	err = a.Step(tenancy.WithoutSavepoints(ctx), "place the order", func(ctx context.Context) error {
		return records.CreateAll(ctx, a.Records, a.RC, order.records)
	})
	if err != nil {
		return placed{}, err
	}
	return order.placed, nil
}

// basket is what variantLines copies of the ordered variants.
type basket struct {
	currency  string
	routed    []orders.RoutingLine
	productOf map[string]uuid.UUID
}

// planned is an order with all that belongs to it, before it is written.
type planned struct {
	placed
	records []action.New
}

// makers are who can make an order, and what they print.
type makers struct {
	partners []orders.Partner
	// designs are the revisions to print, by variant.
	designs map[string]uuid.UUID
}

func makersOf(ctx context.Context, a *action.Ctx, productOf map[string]uuid.UUID) (makers, error) {
	designs, err := approvedDesigns(ctx, a, productOf)
	if err != nil {
		return makers{}, err
	}
	partners, err := partners(ctx, a)
	return makers{partners, designs}, err
}

// planFrom plans the order of a basket, whose variants may have changed since. id becomes that of the order, and
// more goes into it too.
func planFrom(
	id, store uuid.UUID, request orders.Request, from basket, with makers, more action.Object,
) (planned, error) {
	currency, routed := from.currency, from.routed
	order, err := orders.New(request, currency, plain(routed))
	if err != nil {
		return planned{}, err
	}
	for i := range routed {
		routed[i].Line = order.Lines[i]
	}
	parts := orders.PlanRouting(routed, orders.DestinationForCountry(order.Address.Country), with.partners)
	work := make([]*orders.Fulfillment, 0, len(parts))
	for _, part := range parts {
		work = append(work, orders.NewFulfillment(order, part))
	}

	data := orderData{
		StoreID:         store,
		Title:           orders.SummarizeTitle(order.Lines),
		CustomerName:    order.Buyer.Name,
		Country:         order.Address.Country,
		Status:          orders.OrderStatus(work),
		Pieces:          pieces(order.Lines),
		Currency:        currency,
		Subtotal:        amountOf(order.Subtotal()),
		Discount:        amountOf(order.Discount),
		ShippingCharged: amountOf(order.ShippingCharged),
		Tax:             amountOf(order.Tax),
		Total:           amountOf(order.Total()),
		Margin:          amountOf(orders.OrderMargin(order.ShippingCharged, work)),
		Refund:          amountOf(orders.OrderRefund(order.ShippingCharged, order.Tax, work)),
		RequestID:       order.RequestID,
		Reference:       optional(request.Reference),
	}
	fields := records.Object(data)
	maps.Copy(fields, more)
	made := []action.New{
		{Entity: entities.Orders, ID: id, Data: fields},
		{Entity: entities.OrderContacts, ID: action.NewID(), Data: records.Object(contactData{
			StoreID: store, OrderID: id, Email: order.Buyer.Email, Phone: order.Buyer.Phone,
			AddressLine1: order.Address.Line1, AddressLine2: order.Address.Line2, City: order.Address.City,
			Region: order.Address.Region, PostalCode: order.Address.PostalCode,
		})},
	}
	for i, part := range parts {
		more, err := newPart(id, data, order, part, work[i], with.designs)
		if err != nil {
			return planned{}, err
		}
		made = append(made, more...)
	}
	return planned{placed{ID: id, Status: data.Status, Created: true}, made}, nil
}

// newPart is a fulfillment with its lines.
func newPart(
	orderID uuid.UUID,
	order orderData,
	placed *orders.Order,
	part orders.RoutingPart,
	work *orders.Fulfillment,
	designs map[string]uuid.UUID,
) ([]action.New, error) {
	lines := make([]orders.Line, 0, len(part.Lines))
	for _, index := range part.Lines {
		lines = append(lines, placed.Lines[index])
	}
	var due *time.Time
	if part.Partner != nil {
		due = orders.DueBy(now(), part.Partner.SLADays)
	}
	id := action.NewID()
	made := []action.New{{Entity: entities.Fulfillments, ID: id, Data: records.Object(fulfillmentData{
		StoreID: order.StoreID, OrderID: orderID, Title: orders.SummarizeTitle(lines),
		CustomerName: order.CustomerName, Country: order.Country, Pieces: pieces(lines), Currency: order.Currency,
		ShipBy: due,
	}.with(work))}}
	for i, line := range lines {
		variantID, err := uuid.Parse(line.VariantID)
		if err != nil {
			return nil, err
		}
		var design *uuid.UUID
		if id, approved := designs[line.VariantID]; approved {
			design = &id
		}
		made = append(made, action.New{Entity: entities.OrderLines, ID: action.NewID(), Data: records.Object(lineData{
			StoreID: order.StoreID, OrderID: orderID, FulfillmentID: id, Position: part.Lines[i],
			VariantID: variantID, Title: line.Title, ProductType: line.ProductType, SKU: line.SKU,
			Color: line.Color, Size: line.Size, Quantity: line.Quantity, UnitPrice: amountOf(line.UnitPrice),
			UnitBaseCost: amountOf(line.UnitBaseCost), Discount: amountOf(line.Discount),
			RevisionID: design,
		})})
	}
	return made, nil
}

// variantLines copies the ordered variants. It refuses what cannot be ordered now. The map has the
// product of each variant.
func variantLines(
	ctx context.Context, a *action.Ctx, store uuid.UUID, asked []orders.OrderedVariant,
) (string, []orders.RoutingLine, map[string]uuid.UUID, error) {
	variantIDs := make([]uuid.UUID, 0, len(asked))
	for i, line := range asked {
		id, err := uuid.Parse(line.VariantID)
		if err != nil {
			return "", nil, nil, unknownVariant(i)
		}
		variantIDs = append(variantIDs, id)
	}
	variants, err := records.ByID[variantData](ctx, a.Records, a.RC, entities.Variants, variantIDs)
	if err != nil {
		return "", nil, nil, err
	}
	productIDs := make([]uuid.UUID, 0, len(variants))
	for _, variant := range variants {
		productIDs = append(productIDs, variant.ProductID)
	}
	products, err := records.ByID[productData](ctx, a.Records, a.RC, entities.Products, productIDs)
	if err != nil {
		return "", nil, nil, err
	}

	currency, productOf := "", map[string]uuid.UUID{}
	lines := make([]orders.RoutingLine, 0, len(asked))
	for i, id := range variantIDs {
		variant, known := variants[id]
		product, sold := products[variant.ProductID]
		field := fmt.Sprintf("lines.%d.variantId", i)
		switch {
		case !known || !sold || variant.StoreID != store:
			return "", nil, nil, unknownVariant(i)
		case product.Status != entities.Active:
			return "", nil, nil, action.Invalid(field, fmt.Sprintf("the product %q is not active", product.Title))
		case variant.Status != entities.Active || variant.RetailPrice == "":
			return "", nil, nil, action.Invalid(field, "the variant "+variant.SKU+" is not for sale")
		case currency != "" && product.Currency != currency:
			return "", nil, nil, action.Invalid("lines", "all products of an order must have the same currency")
		}
		currency, productOf[id.String()] = product.Currency, variant.ProductID
		lines = append(lines, routingLine(id, variant, product, asked[i].Quantity))
	}
	return currency, lines, productOf, nil
}

func routingLine(id uuid.UUID, variant variantData, product productData, quantity int) orders.RoutingLine {
	return orders.RoutingLine{
		PreferredPartnerID: product.PreferredPartnerID,
		Line: orders.Line{
			VariantID: id.String(), Title: product.Title, ProductType: product.ProductType,
			SKU: variant.SKU, Color: variant.Color, Size: variant.Size, Quantity: quantity,
			UnitPrice:    variant.RetailPrice.in(product.Currency),
			UnitBaseCost: variant.BaseCost.in(product.Currency),
		},
	}
}

// approvedDesigns are the revisions to print, by variant. An order keeps them when another one is approved
// later. A product without one can be ordered: not everything is printed by us.
func approvedDesigns(
	ctx context.Context, a *action.Ctx, productOf map[string]uuid.UUID,
) (map[string]uuid.UUID, error) {
	products := slices.SortedFunc(maps.Values(productOf), func(x, y uuid.UUID) int { return bytes.Compare(x[:], y[:]) })
	if len(products) == 0 {
		return nil, nil
	}
	approved, err := records.Where[struct {
		ProductID uuid.UUID `json:"productId"`
	}](ctx, a.Records, a.RC, entities.Revisions, fmt.Sprintf("%s AND %s = %q",
		records.OneOf(entities.ProductField, slices.Compact(products)), entities.Status, entities.RevisionApproved))
	if err != nil {
		return nil, err
	}
	byProduct := make(map[uuid.UUID]uuid.UUID, len(approved))
	for _, revision := range approved {
		if _, known := byProduct[revision.Data.ProductID]; !known {
			byProduct[revision.Data.ProductID] = revision.ID
		}
	}
	out := make(map[string]uuid.UUID, len(productOf))
	for variant, product := range productOf {
		if revision, known := byProduct[product]; known {
			out[variant] = revision
		}
	}
	return out, nil
}

func unknownVariant(line int) error {
	return action.Invalid(fmt.Sprintf("lines.%d.variantId", line), "is not a variant of this store")
}

func partners(ctx context.Context, a *action.Ctx) ([]orders.Partner, error) {
	found, err := records.All[partnerData](ctx, a.Records, a.RC, entities.Partners, entities.PartnerName,
		[2]string{entities.Status, entities.Active})
	if err != nil {
		return nil, err
	}
	out := make([]orders.Partner, 0, len(found))
	for _, partner := range found {
		out = append(out, partner.Data.partner(partner.ID))
	}
	return out, nil
}

// linesOf reads the lines of an order or a fulfillment.
func linesOf(
	ctx context.Context, a *action.Ctx, field string, id uuid.UUID, currency string,
) ([]orders.Line, error) {
	found, err := records.All[lineData](
		ctx,
		a.Records,
		a.RC,
		entities.OrderLines,
		"position",
		[2]string{field, id.String()},
	)
	if err != nil {
		return nil, err
	}
	out := make([]orders.Line, 0, len(found))
	for _, line := range found {
		out = append(out, line.Data.line(currency))
	}
	return out, nil
}

func plain(lines []orders.RoutingLine) []orders.Line {
	out := make([]orders.Line, 0, len(lines))
	for _, line := range lines {
		out = append(out, line.Line)
	}
	return out
}

func pieces(lines []orders.Line) int {
	sum := 0
	for _, line := range lines {
		sum += line.Quantity
	}
	return sum
}
