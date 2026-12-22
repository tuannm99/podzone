package order

import (
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
)

const (
	maxOrderLines     = 100
	maxLineQuantity   = 10_000
	maxShortTextChars = 200
	maxRequestIDChars = 100
)

// CustomerOrder is what one buyer ordered. The partners' work on it is in its
// fulfillment orders, and so is its status.
type CustomerOrder struct {
	ID              string
	StoreID         string
	RequestID       string
	Buyer           Buyer
	Address         Address
	Currency        string
	ShippingCharged shared.Money
	Discount        shared.Money
	Tax             shared.Money
	Lines           []Line
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type Buyer struct {
	Name  string
	Email string
	Phone string
}

type Address struct {
	Line1      string
	Line2      string
	City       string
	Region     string
	PostalCode string
	// Country is an ISO 3166-1 alpha-2 code. It is empty on orders made before
	// orders had an address.
	Country string
}

// Line is a copy of the ordered variant: later edits of the product do not
// change it.
type Line struct {
	ID            string
	RoutedOrderID string
	ProductID     string
	VariantID     string
	Quantity      int
	Title         string
	ProductType   string
	SKU           string
	Color         string
	Size          string
	UnitPrice     shared.Money
	// UnitBaseCost is what the store expects to pay when the partner has no price.
	UnitBaseCost shared.Money
	// DesignRevisionID is the design that was approved when the order was placed. It is
	// empty for a product without one.
	DesignRevisionID string
	// Discount is this line's share of the discount of the order.
	Discount shared.Money
}

// Value is the price of the line before the discount.
func (l Line) Value() shared.Money {
	return l.UnitPrice.MulInt(l.Quantity)
}

// Revenue is what the buyer paid for the line.
func (l Line) Revenue() shared.Money {
	return l.Value().Sub(l.Discount)
}

// OrderedVariant is one variant and quantity a client asks for.
type OrderedVariant struct {
	VariantID string
	Quantity  int
}

type CreateOrderCmd struct {
	StoreID string
	// RequestID is made by the client. The same id returns the first order.
	RequestID string
	Buyer     Buyer
	Address   Address
	Lines     []OrderedVariant
	// Amounts are decimal text in the currency of the products; empty means zero.
	ShippingCharged string
	Discount        string
	Tax             string
}

// Normalize trims the command and checks what can be checked without the products.
func (c CreateOrderCmd) Normalize() (CreateOrderCmd, error) {
	c.RequestID = strings.TrimSpace(c.RequestID)
	c.Buyer.Name = strings.TrimSpace(c.Buyer.Name)
	c.Buyer.Email = strings.TrimSpace(c.Buyer.Email)
	c.Buyer.Phone = strings.TrimSpace(c.Buyer.Phone)
	c.Address = c.Address.trimmed()

	if c.RequestID == "" || len(c.RequestID) > maxRequestIDChars {
		return c, shared.NewFieldError("requestId", "request id is required and takes at most 100 characters")
	}
	for _, field := range []struct {
		name, label, value string
		required           bool
	}{
		{"customerName", "buyer name", c.Buyer.Name, true},
		{"email", "email", c.Buyer.Email, false},
		{"phone", "phone", c.Buyer.Phone, false},
		{"shippingAddress.line1", "address", c.Address.Line1, true},
		{"shippingAddress.line2", "address line 2", c.Address.Line2, false},
		{"shippingAddress.city", "city", c.Address.City, true},
		{"shippingAddress.region", "state or region", c.Address.Region, false},
		{"shippingAddress.postalCode", "postal code", c.Address.PostalCode, false},
	} {
		if field.required && field.value == "" {
			return c, shared.NewFieldError(field.name, field.label+" is required")
		}
		if len([]rune(field.value)) > maxShortTextChars {
			return c, shared.NewFieldError(
				field.name,
				fmt.Sprintf("%s takes at most %d characters", field.label, maxShortTextChars),
			)
		}
	}
	if c.Buyer.Email != "" {
		if parsed, err := mail.ParseAddress(c.Buyer.Email); err != nil || parsed.Address != c.Buyer.Email {
			return c, shared.NewFieldError("email", "email is not valid")
		}
	}
	if !IsCountryCode(c.Address.Country) {
		return c, shared.NewFieldError("shippingAddress.country", "country must be a two-letter code such as US")
	}

	if len(c.Lines) == 0 {
		return c, shared.NewFieldError("lines", "an order needs at least one line")
	}
	if len(c.Lines) > maxOrderLines {
		return c, shared.NewFieldError("lines", fmt.Sprintf("an order takes at most %d lines", maxOrderLines))
	}
	seen := make(map[string]bool, len(c.Lines))
	lines := make([]OrderedVariant, 0, len(c.Lines))
	for index, line := range c.Lines {
		line.VariantID = strings.TrimSpace(line.VariantID)
		field := fmt.Sprintf("lines.%d.", index)
		if line.VariantID == "" {
			return c, shared.NewFieldError(field+"variantId", "variant is required")
		}
		if seen[line.VariantID] {
			return c, shared.NewFieldError(field+"variantId", "the same variant is listed twice")
		}
		seen[line.VariantID] = true
		if line.Quantity < 1 || line.Quantity > maxLineQuantity {
			return c, shared.NewFieldError(
				field+"quantity",
				fmt.Sprintf("quantity must be from 1 to %d", maxLineQuantity),
			)
		}
		lines = append(lines, line)
	}
	c.Lines = lines
	return c, nil
}

// NewCustomerOrder places a normalized command. lines hold the copied variants;
// their discounts are filled in here.
func NewCustomerOrder(
	id string,
	cmd CreateOrderCmd,
	currency string,
	lines []Line,
	now time.Time,
) (*CustomerOrder, error) {
	order := &CustomerOrder{
		ID:        id,
		StoreID:   cmd.StoreID,
		RequestID: cmd.RequestID,
		Buyer:     cmd.Buyer,
		Address:   cmd.Address,
		Currency:  currency,
		Lines:     lines,
		CreatedAt: now,
		UpdatedAt: now,
	}
	var err error
	if order.ShippingCharged, err = amountOrZero("shippingCharged", cmd.ShippingCharged, currency); err != nil {
		return nil, err
	}
	if order.Discount, err = amountOrZero("discount", cmd.Discount, currency); err != nil {
		return nil, err
	}
	if order.Tax, err = amountOrZero("tax", cmd.Tax, currency); err != nil {
		return nil, err
	}
	subtotal := order.Subtotal()
	if result, ok := order.Discount.Compare(subtotal); !ok || result > 0 {
		return nil, shared.NewFieldError("discount", "the discount is larger than the price of the lines")
	}
	divideDiscount(order.Lines, order.Discount, subtotal)
	return order, nil
}

// Subtotal is the price of all lines before the discount.
func (o CustomerOrder) Subtotal() shared.Money {
	sum := shared.ZeroMoney(o.Currency)
	for _, line := range o.Lines {
		sum = sum.Add(line.Value())
	}
	return sum
}

// Total is what the buyer paid.
func (o CustomerOrder) Total() shared.Money {
	return o.Subtotal().Sub(o.Discount).Add(o.ShippingCharged).Add(o.Tax)
}

// Matches tells whether a repeated command asks for the order that exists.
func (o CustomerOrder) Matches(cmd CreateOrderCmd) bool {
	if o.Buyer != cmd.Buyer || o.Address != cmd.Address || len(o.Lines) != len(cmd.Lines) {
		return false
	}
	for index, line := range o.Lines {
		if line.VariantID != cmd.Lines[index].VariantID || line.Quantity != cmd.Lines[index].Quantity {
			return false
		}
	}
	for _, amount := range []struct {
		raw    string
		stored shared.Money
	}{
		{cmd.ShippingCharged, o.ShippingCharged},
		{cmd.Discount, o.Discount},
		{cmd.Tax, o.Tax},
	} {
		if asked, err := amountOrZero("", amount.raw, o.Currency); err != nil || asked != amount.stored {
			return false
		}
	}
	return true
}

// divideDiscount splits the discount by line value. The last line takes the rest
// that rounding leaves.
func divideDiscount(lines []Line, discount shared.Money, subtotal shared.Money) {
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

func amountOrZero(field string, raw string, currency string) (shared.Money, error) {
	if strings.TrimSpace(raw) == "" {
		return shared.ZeroMoney(currency), nil
	}
	amount, err := shared.ParseAmount(raw, currency)
	if err != nil {
		return shared.Money{}, shared.NewFieldError(field, "the amount "+err.Error())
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
