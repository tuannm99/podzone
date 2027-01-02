package ordering

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
)

// The records as they are stored. See package entities.

// optional is a text that is stored as null when it is empty.
type optional string

func (o optional) MarshalJSON() ([]byte, error) {
	if o == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(o))
}

// amount is the decimal text of money, empty when it is unknown. It is stored as a number, and a client
// may send a number or a text.
type amount string

func (a amount) MarshalJSON() ([]byte, error) {
	if a == "" {
		return []byte("null"), nil
	}
	return []byte(a), nil
}

func (a *amount) UnmarshalJSON(raw []byte) error {
	if bytes.Equal(raw, []byte("null")) {
		*a = ""
		return nil
	}
	if len(raw) > 0 && raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		*a = amount(strings.TrimSpace(text))
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(raw, &number); err != nil {
		return err
	}
	*a = amount(number)
	return nil
}

func amountOf(m money.Money) amount {
	if !m.IsKnown() {
		return ""
	}
	return amount(m.Amount())
}

// in reads a stored amount. One that does not fit the currency is unknown.
func (a amount) in(currency string) money.Money {
	m, _ := money.Parse(string(a), currency)
	return m
}

type orderData struct {
	StoreID         uuid.UUID `json:"storeId"`
	Title           string    `json:"title"`
	CustomerName    string    `json:"customerName"`
	Country         string    `json:"country"`
	Status          string    `json:"status"`
	Pieces          int       `json:"pieces"`
	Currency        string    `json:"currency"`
	Subtotal        amount    `json:"subtotal"`
	Discount        amount    `json:"discount"`
	ShippingCharged amount    `json:"shippingCharged"`
	Tax             amount    `json:"tax"`
	Total           amount    `json:"total"`
	Margin          amount    `json:"margin"`
	Refund          amount    `json:"refund"`
	Refunded        amount    `json:"refunded"`
	RefundStatus    optional  `json:"refundStatus"`
	RequestID       string    `json:"requestId"`
	Reference       optional  `json:"reference"`
	CancelMail      optional  `json:"cancelMail"`
}

type contactData struct {
	StoreID      uuid.UUID `json:"storeId"`
	OrderID      uuid.UUID `json:"orderId"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	AddressLine1 string    `json:"addressLine1"`
	AddressLine2 string    `json:"addressLine2"`
	City         string    `json:"city"`
	Region       string    `json:"region"`
	PostalCode   string    `json:"postalCode"`
}

type lineData struct {
	StoreID       uuid.UUID `json:"storeId"`
	OrderID       uuid.UUID `json:"orderId"`
	FulfillmentID uuid.UUID `json:"fulfillmentId"`
	Position      int       `json:"position"`
	VariantID     uuid.UUID `json:"variantId"`
	Title         string    `json:"title"`
	ProductType   string    `json:"productType"`
	SKU           string    `json:"sku"`
	Color         string    `json:"color"`
	Size          string    `json:"size"`
	Quantity      int       `json:"quantity"`
	UnitPrice     amount    `json:"unitPrice"`
	UnitBaseCost  amount    `json:"unitBaseCost"`
	Discount      amount    `json:"discount"`
	// RevisionID is the design to print, nil when the product had none.
	RevisionID *uuid.UUID `json:"revisionId"`
	// Again is true for a line that is printed once more.
	Again bool `json:"again"`
}

func (d lineData) line(currency string) orders.Line {
	return orders.Line{
		VariantID:    d.VariantID.String(),
		Title:        d.Title,
		ProductType:  d.ProductType,
		SKU:          d.SKU,
		Color:        d.Color,
		Size:         d.Size,
		Quantity:     d.Quantity,
		UnitPrice:    d.UnitPrice.in(currency),
		UnitBaseCost: d.UnitBaseCost.in(currency),
		Discount:     d.Discount.in(currency),
	}
}

type fulfillmentData struct {
	StoreID      uuid.UUID `json:"storeId"`
	OrderID      uuid.UUID `json:"orderId"`
	PartnerID    optional  `json:"partnerId"`
	Title        string    `json:"title"`
	CustomerName string    `json:"customerName"`
	Country      string    `json:"country"`
	Pieces       int       `json:"pieces"`
	Status       string    `json:"status"`
	Summary      string    `json:"summary"`
	BlockCode    optional  `json:"blockCode"`
	BlockReason  optional  `json:"blockReason"`

	CancelReason optional   `json:"cancelReason"`
	CancelledAt  *time.Time `json:"cancelledAt"`

	Assignee       optional   `json:"assignee"`
	ShipBy         *time.Time `json:"shipBy"`
	ResolveIssueBy *time.Time `json:"resolveIssueBy"`
	DaysToShip     *float64   `json:"daysToShip"`
	DaysLate       *float64   `json:"daysLate"`

	Currency        string `json:"currency"`
	Total           amount `json:"total"`
	FulfillmentCost amount `json:"fulfillmentCost"`
	ShippingCost    amount `json:"shippingCost"`
	IssueCost       amount `json:"issueCost"`
	IssueRefund     amount `json:"issueRefund"`
	Margin          amount `json:"margin"`

	IssueType       optional `json:"issueType"`
	IssueStatus     optional `json:"issueStatus"`
	IssueResolution optional `json:"issueResolution"`
	IssueNotes      optional `json:"issueNotes"`

	ShipmentStatus string     `json:"shipmentStatus"`
	Carrier        optional   `json:"carrier"`
	TrackingNumber optional   `json:"trackingNumber"`
	TrackingURL    optional   `json:"trackingUrl"`
	ShipmentNotes  optional   `json:"shipmentNotes"`
	ShippedAt      *time.Time `json:"shippedAt"`
	DeliveredAt    *time.Time `json:"deliveredAt"`

	SettlementStatus string   `json:"settlementStatus"`
	SettlementNotes  optional `json:"settlementNotes"`

	BuyerSMS  optional `json:"buyerSms"`
	BuyerMail optional `json:"buyerMail"`

	// Replaces is the fulfillment that this one follows, and ReplaceReason says why.
	Replaces      *uuid.UUID `json:"replaces"`
	ReplaceReason optional   `json:"replaceReason"`
}

func (d fulfillmentData) fulfillment() *orders.Fulfillment {
	return &orders.Fulfillment{
		PartnerID:        string(d.PartnerID),
		Status:           d.Status,
		Summary:          d.Summary,
		BlockCode:        string(d.BlockCode),
		BlockReason:      string(d.BlockReason),
		CancelReason:     string(d.CancelReason),
		CancelledAt:      d.CancelledAt,
		Total:            d.Total.in(d.Currency),
		FulfillmentCost:  d.FulfillmentCost.in(d.Currency),
		ShippingCost:     d.ShippingCost.in(d.Currency),
		IssueCost:        d.IssueCost.in(d.Currency),
		IssueRefund:      d.IssueRefund.in(d.Currency),
		Margin:           d.Margin.in(d.Currency),
		IssueType:        string(d.IssueType),
		IssueStatus:      string(d.IssueStatus),
		IssueResolution:  string(d.IssueResolution),
		IssueNotes:       string(d.IssueNotes),
		ShipmentStatus:   d.ShipmentStatus,
		Carrier:          string(d.Carrier),
		TrackingNumber:   string(d.TrackingNumber),
		TrackingURL:      string(d.TrackingURL),
		ShipmentNotes:    string(d.ShipmentNotes),
		ShippedAt:        d.ShippedAt,
		DeliveredAt:      d.DeliveredAt,
		SettlementStatus: d.SettlementStatus,
		SettlementNotes:  string(d.SettlementNotes),
	}
}

// with returns the record after its rules changed f. The parts that no rule touches stay.
func (d fulfillmentData) with(f *orders.Fulfillment) fulfillmentData {
	d.PartnerID = optional(f.PartnerID)
	d.Status = f.Status
	d.Summary = f.Summary
	d.BlockCode = optional(f.BlockCode)
	d.BlockReason = optional(f.BlockReason)
	d.CancelReason = optional(f.CancelReason)
	d.CancelledAt = f.CancelledAt
	d.Total = amountOf(f.Total)
	d.FulfillmentCost = amountOf(f.FulfillmentCost)
	d.ShippingCost = amountOf(f.ShippingCost)
	d.IssueCost = amountOf(f.IssueCost)
	d.IssueRefund = amountOf(f.IssueRefund)
	d.Margin = amountOf(f.Margin)
	d.IssueType = optional(f.IssueType)
	d.IssueStatus = optional(f.IssueStatus)
	d.IssueResolution = optional(f.IssueResolution)
	d.IssueNotes = optional(f.IssueNotes)
	d.ShipmentStatus = f.ShipmentStatus
	d.Carrier = optional(f.Carrier)
	d.TrackingNumber = optional(f.TrackingNumber)
	d.TrackingURL = optional(f.TrackingURL)
	d.ShipmentNotes = optional(f.ShipmentNotes)
	d.ShippedAt = f.ShippedAt
	d.DeliveredAt = f.DeliveredAt
	d.SettlementStatus = f.SettlementStatus
	d.SettlementNotes = optional(f.SettlementNotes)
	return d
}

type variantData struct {
	StoreID     uuid.UUID `json:"storeId"`
	ProductID   uuid.UUID `json:"productId"`
	SKU         string    `json:"sku"`
	Color       string    `json:"color"`
	Size        string    `json:"size"`
	BaseCost    amount    `json:"baseCost"`
	RetailPrice amount    `json:"retailPrice"`
	Status      string    `json:"status"`
}

type productData struct {
	Title              string `json:"title"`
	ProductType        string `json:"productType"`
	Currency           string `json:"currency"`
	PreferredPartnerID string `json:"preferredPartnerId"`
	Status             string `json:"status"`
}

type partnerData struct {
	Name                  string   `json:"name"`
	Status                string   `json:"status"`
	SupportedProductTypes []string `json:"supportedProductTypes"`
	SupportedRegions      []string `json:"supportedRegions"`
	SLADays               float64  `json:"slaDays"`
	RoutingPriority       float64  `json:"routingPriority"`
	BaseFulfillmentCost   amount   `json:"baseFulfillmentCost"`
	ShippingCostRules     []struct {
		Region string `json:"region"`
		Cost   amount `json:"cost"`
	} `json:"shippingCostRules"`
}

func (d partnerData) partner(id uuid.UUID) orders.Partner {
	out := orders.Partner{
		ID:                    id.String(),
		Name:                  d.Name,
		Status:                d.Status,
		SupportedProductTypes: d.SupportedProductTypes,
		SupportedRegions:      d.SupportedRegions,
		SLADays:               int32(d.SLADays),
		RoutingPriority:       int32(d.RoutingPriority),
		BaseFulfillmentCost:   d.BaseFulfillmentCost.in(money.USD),
	}
	for _, rule := range d.ShippingCostRules {
		out.ShippingCosts = append(out.ShippingCosts, orders.ShippingCost{
			Region: rule.Region, Cost: rule.Cost.in(money.USD),
		})
	}
	return out
}
