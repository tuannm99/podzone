package resolver

import (
	"github.com/tuannm99/podzone/internal/backoffice/controller/graphql/generated/model"
	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
)

func toOrderedVariants(inputs []*model.OrderLineInput) []orderctx.OrderedVariant {
	lines := make([]orderctx.OrderedVariant, 0, len(inputs))
	for _, input := range inputs {
		lines = append(lines, orderctx.OrderedVariant{VariantID: input.VariantID, Quantity: input.Quantity})
	}
	return lines
}

func toGraphQLOrder(order routingctx.Order) *model.Order {
	parts := make([]*model.RoutedOrder, 0, len(order.FulfillmentOrders))
	for _, part := range order.FulfillmentOrders {
		parts = append(parts, toGraphQLRoutedOrder(part))
	}
	return &model.Order{
		ID:                order.ID,
		Status:            model.OrderStatus(order.Status()),
		CustomerName:      order.Buyer.Name,
		Country:           order.Address.Country,
		ContactVisible:    !order.ContactHidden,
		Email:             nilIfEmpty(order.Buyer.Email),
		Phone:             nilIfEmpty(order.Buyer.Phone),
		ShippingAddress:   toGraphQLAddress(order.Address),
		Currency:          order.Currency,
		Subtotal:          toGraphQLMoney(order.Subtotal()),
		ShippingCharged:   toGraphQLMoney(order.ShippingCharged),
		Discount:          toGraphQLMoney(order.Discount),
		Tax:               toGraphQLMoney(order.Tax),
		Total:             toGraphQLMoney(order.Total()),
		Margin:            toGraphQLMoney(order.Margin()),
		Lines:             toGraphQLOrderLines(order.Lines),
		FulfillmentOrders: parts,
		CreatedAt:         order.CreatedAt,
	}
}

// toGraphQLAddress returns nil for a hidden address and for an order without one.
func toGraphQLAddress(address orderctx.Address) *model.ShippingAddress {
	if address.Line1 == "" {
		return nil
	}
	return &model.ShippingAddress{
		Line1:      address.Line1,
		Line2:      address.Line2,
		City:       address.City,
		Region:     address.Region,
		PostalCode: address.PostalCode,
		Country:    address.Country,
	}
}

func toGraphQLOrderLines(lines []orderctx.Line) []*model.OrderLine {
	out := make([]*model.OrderLine, 0, len(lines))
	for _, line := range lines {
		out = append(out, &model.OrderLine{
			ID:                 line.ID,
			ProductID:          line.ProductID,
			VariantID:          line.VariantID,
			FulfillmentOrderID: line.RoutedOrderID,
			Quantity:           line.Quantity,
			Title:              line.Title,
			ProductType:        line.ProductType,
			Sku:                line.SKU,
			Color:              line.Color,
			Size:               line.Size,
			UnitPrice:          toGraphQLMoney(line.UnitPrice),
			UnitBaseCost:       toGraphQLMoney(line.UnitBaseCost),
			Discount:           toGraphQLMoney(line.Discount),
			Total:              toGraphQLMoney(line.Revenue()),
			DesignRevisionID:   nilIfEmpty(line.DesignRevisionID),
		})
	}
	return out
}
