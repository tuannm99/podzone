// Package orders holds the rules for orders: what an order needs, which partner makes it, and how the
// work of a partner goes on. It knows nothing of storage.
package orders

import (
	"fmt"
	"net/mail"
	"strings"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

const (
	maxOrderLines     = 100
	maxLineQuantity   = 10_000
	maxShortTextChars = 200
	maxRequestIDChars = 100
	// MaxReferenceChars is how long the number of an order in another shop can be.
	MaxReferenceChars = 90
	maxReasonChars    = 2_000
)

// Order is what one buyer ordered. The partners' work on it is in its fulfillments.
type Order struct {
	RequestID       string
	Buyer           Buyer
	Address         Address
	Currency        string
	ShippingCharged money.Money
	Discount        money.Money
	Tax             money.Money
	Lines           []Line
}

// Buyer is who ordered.
type Buyer struct {
	Name  string
	Email string
	Phone string
}

// Address is where an order goes. Country is an ISO 3166-1 alpha-2 code.
type Address struct {
	Line1      string
	Line2      string
	City       string
	Region     string
	PostalCode string
	Country    string
}

// Line is a copy of the ordered variant: later edits of the product do not
// change it.
type Line struct {
	ProductID   string
	VariantID   string
	Quantity    int
	Title       string
	ProductType string
	SKU         string
	Color       string
	Size        string
	UnitPrice   money.Money
	// UnitBaseCost is what the store expects to pay when the partner has no price.
	UnitBaseCost money.Money
	// Discount is this line's share of the discount of the order.
	Discount money.Money
}

// Value is the price of the line before the discount.
func (l Line) Value() money.Money {
	return l.UnitPrice.MulInt(l.Quantity)
}

// Revenue is what the buyer paid for the line.
func (l Line) Revenue() money.Money {
	return l.Value().Sub(l.Discount)
}

// OrderedVariant is one variant and quantity a client asks for.
type OrderedVariant struct {
	VariantID string
	Quantity  int
}

// Request asks for an order.
type Request struct {
	// ID is made by the client. The same id returns the first order.
	ID string
	// Reference is the number of the order in another shop. It may be empty, and nothing checks that it
	// is the only one.
	Reference string
	Buyer     Buyer
	Address   Address
	Lines     []OrderedVariant
	// Amounts are decimal text in the currency of the products; empty means zero.
	ShippingCharged string
	Discount        string
	Tax             string
}

// Normalize trims the request and checks what can be checked without the products.
func (c Request) Normalize() (Request, error) {
	c.ID = strings.TrimSpace(c.ID)
	if c.ID == "" || len(c.ID) > maxRequestIDChars {
		return c, wrong("requestId", "request id is required and takes at most 100 characters")
	}
	c.Reference = strings.TrimSpace(c.Reference)
	if len([]rune(c.Reference)) > MaxReferenceChars {
		return c, wrong("reference", fmt.Sprintf("the reference takes at most %d characters", MaxReferenceChars))
	}
	var err error
	if c.Buyer, c.Address, err = CheckBuyer(c.Buyer, c.Address); err != nil {
		return c, err
	}
	c.Lines, err = CheckLines(c.Lines)
	return c, err
}

// CheckBuyer trims who ordered and where it goes, and checks both.
func CheckBuyer(buyer Buyer, address Address) (Buyer, Address, error) {
	buyer.Name = strings.TrimSpace(buyer.Name)
	buyer.Email = strings.TrimSpace(buyer.Email)
	buyer.Phone = strings.TrimSpace(buyer.Phone)
	address = address.trimmed()
	for _, field := range []struct {
		name, label, value string
		required           bool
	}{
		{"customerName", "buyer name", buyer.Name, true},
		{"email", "email", buyer.Email, false},
		{"phone", "phone", buyer.Phone, false},
		{"addressLine1", "address", address.Line1, true},
		{"addressLine2", "address line 2", address.Line2, false},
		{"city", "city", address.City, true},
		{"region", "state or region", address.Region, false},
		{"postalCode", "postal code", address.PostalCode, false},
	} {
		if field.required && field.value == "" {
			return buyer, address, wrong(field.name, field.label+" is required")
		}
		if len([]rune(field.value)) > maxShortTextChars {
			return buyer, address, wrong(
				field.name,
				fmt.Sprintf("%s takes at most %d characters", field.label, maxShortTextChars),
			)
		}
	}
	if buyer.Email != "" {
		if parsed, err := mail.ParseAddress(buyer.Email); err != nil || parsed.Address != buyer.Email {
			return buyer, address, wrong("email", "email is not valid")
		}
	}
	if !IsCountryCode(address.Country) {
		return buyer, address, wrong("country", "country must be a two-letter code such as US")
	}
	return buyer, address, nil
}

// MayCorrectBuyer refuses a new address when nothing goes there any more.
func MayCorrectBuyer(parts []*Fulfillment) error {
	for _, part := range parts {
		if !part.IsCancelled() && part.ShipmentStatus != ShipmentDelivered {
			return nil
		}
	}
	return refuse("everything was delivered or cancelled already")
}

// Removed stands where something about the buyer was, in fields that may not be empty.
const Removed = "-"

// MayForgetBuyer refuses while somebody may still have to reach the buyer.
func (f *Fulfillment) MayForgetBuyer() error {
	if !f.IsCancelled() && f.ShipmentStatus != ShipmentDelivered {
		return refuse("the order is not delivered or cancelled yet")
	}
	if f.hasOpenIssue() {
		return refuse("the order has an open issue")
	}
	return nil
}

// CheckLines trims the lines and checks what can be checked without the products.
func CheckLines(asked []OrderedVariant) ([]OrderedVariant, error) {
	if len(asked) == 0 {
		return nil, wrong("lines", "an order needs at least one line")
	}
	if len(asked) > maxOrderLines {
		return nil, wrong("lines", fmt.Sprintf("an order takes at most %d lines", maxOrderLines))
	}
	seen := make(map[string]bool, len(asked))
	lines := make([]OrderedVariant, 0, len(asked))
	for index, line := range asked {
		line.VariantID = strings.TrimSpace(line.VariantID)
		field := fmt.Sprintf("lines.%d.", index)
		if line.VariantID == "" {
			return nil, wrong(field+"variantId", "variant is required")
		}
		if seen[line.VariantID] {
			return nil, wrong(field+"variantId", "the same variant is listed twice")
		}
		seen[line.VariantID] = true
		if line.Quantity < 1 || line.Quantity > maxLineQuantity {
			return nil, wrong(
				field+"quantity",
				fmt.Sprintf("quantity must be from 1 to %d", maxLineQuantity),
			)
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// New places a normalized request. lines hold the copied variants; their discounts are filled in here.
func New(request Request, currency string, lines []Line) (*Order, error) {
	order := &Order{
		RequestID: request.ID,
		Buyer:     request.Buyer,
		Address:   request.Address,
		Currency:  currency,
		Lines:     lines,
	}
	var err error
	if order.ShippingCharged, err = amountOrZero("shippingCharged", request.ShippingCharged, currency); err != nil {
		return nil, err
	}
	if order.Discount, err = amountOrZero("discount", request.Discount, currency); err != nil {
		return nil, err
	}
	if order.Tax, err = amountOrZero("tax", request.Tax, currency); err != nil {
		return nil, err
	}
	subtotal := order.Subtotal()
	if result, ok := order.Discount.Compare(subtotal); !ok || result > 0 {
		return nil, wrong("discount", "the discount is larger than the price of the lines")
	}
	divideDiscount(order.Lines, order.Discount, subtotal)
	return order, nil
}

// Subtotal is the price of all lines before the discount.
func (o Order) Subtotal() money.Money {
	sum := money.Zero(o.Currency)
	for _, line := range o.Lines {
		sum = sum.Add(line.Value())
	}
	return sum
}

// Total is what the buyer paid.
func (o Order) Total() money.Money {
	return o.Subtotal().Sub(o.Discount).Add(o.ShippingCharged).Add(o.Tax)
}

// Matches tells whether a repeated request asks for the order that exists.
func (o Order) Matches(request Request) bool {
	if o.Buyer != request.Buyer || o.Address != request.Address || len(o.Lines) != len(request.Lines) {
		return false
	}
	for index, line := range o.Lines {
		if line.VariantID != request.Lines[index].VariantID || line.Quantity != request.Lines[index].Quantity {
			return false
		}
	}
	for _, amount := range []struct {
		raw    string
		stored money.Money
	}{
		{request.ShippingCharged, o.ShippingCharged},
		{request.Discount, o.Discount},
		{request.Tax, o.Tax},
	} {
		if asked, err := amountOrZero("", amount.raw, o.Currency); err != nil || asked != amount.stored {
			return false
		}
	}
	return true
}

// divideDiscount splits the discount by line value. The last line takes the rest
// that rounding leaves.
func divideDiscount(lines []Line, discount money.Money, subtotal money.Money) {
	left := discount
	for index := range lines {
		if index == len(lines)-1 {
			lines[index].Discount = left
			return
		}
		lines[index].Discount = discount.Share(lines[index].Value(), subtotal)
		left = left.Sub(lines[index].Discount)
	}
}

func amountOrZero(field string, raw string, currency string) (money.Money, error) {
	if strings.TrimSpace(raw) == "" {
		return money.Zero(currency), nil
	}
	amount, err := money.ParseAmount(raw, currency)
	if err != nil {
		return money.Money{}, wrong(field, "the amount "+err.Error())
	}
	return amount, nil
}

func (a Address) trimmed() Address {
	return Address{
		Line1:      strings.TrimSpace(a.Line1),
		Line2:      strings.TrimSpace(a.Line2),
		City:       strings.TrimSpace(a.City),
		Region:     strings.TrimSpace(a.Region),
		PostalCode: strings.TrimSpace(a.PostalCode),
		Country:    strings.ToUpper(strings.TrimSpace(a.Country)),
	}
}
