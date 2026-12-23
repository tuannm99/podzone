package routing

import (
	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
)

const (
	OrderStatusNeedsAttention   = "needs_attention"
	OrderStatusShipped          = "shipped"
	OrderStatusPartiallyShipped = "partially_shipped"
	OrderStatusInProduction     = "in_production"
	OrderStatusQueued           = "queued"
)

// Order is a customer order with the fulfillment orders it was split into.
type Order struct {
	orderctx.CustomerOrder
	FulfillmentOrders []RoutedOrder
	// ContactHidden is set when the buyer's email, phone and address were left out
	// for this reader.
	ContactHidden bool
}

// Status is computed from the fulfillment orders and never stored. The order list
// filters by the same rules in SQL.
func (o Order) Status() string {
	shipped, inProduction := 0, 0
	for _, part := range o.FulfillmentOrders {
		if part.Status == RoutedOrderStatusRoutingBlocked ||
			part.ExceptionStatus == RoutedOrderExceptionStatusOpen ||
			part.ExceptionStatus == RoutedOrderExceptionStatusEscalated {
			return OrderStatusNeedsAttention
		}
		switch part.Status {
		case RoutedOrderStatusShipped:
			shipped++
		case RoutedOrderStatusInProduction:
			inProduction++
		}
	}
	switch {
	case shipped > 0 && shipped == len(o.FulfillmentOrders):
		return OrderStatusShipped
	case shipped > 0:
		return OrderStatusPartiallyShipped
	case inProduction > 0:
		return OrderStatusInProduction
	default:
		return OrderStatusQueued
	}
}

// Margin adds the shipping the buyer paid to the margins of the fulfillment
// orders. Tax is not revenue. One unknown margin makes it unknown.
func (o Order) Margin() shared.Money {
	margin := o.ShippingCharged
	for _, part := range o.FulfillmentOrders {
		margin = margin.Add(part.RealizedMargin)
	}
	return margin
}

// WithoutContact returns the order as a reader who may not see the buyer's email,
// phone and address gets it. Name and country stay.
func (o Order) WithoutContact() Order {
	o.Buyer = orderctx.Buyer{Name: o.Buyer.Name}
	o.Address = orderctx.Address{Country: o.Address.Country}
	o.ContactHidden = true
	return o
}
