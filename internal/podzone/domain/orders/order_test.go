package orders

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

func validRequest() Request {
	return Request{
		ID:      "req-1",
		Buyer:   Buyer{Name: "Alex"},
		Address: Address{Line1: "1 Main St", City: "Austin", Country: " us "},
		Lines:   []OrderedVariant{{VariantID: "v1", Quantity: 1}},
	}
}

func TestNormalizeChecksFields(t *testing.T) {
	t.Parallel()

	request, err := validRequest().Normalize()
	require.NoError(t, err)
	require.Equal(t, "US", request.Address.Country)

	for field, change := range map[string]func(*Request){
		"requestId":         func(c *Request) { c.ID = " " },
		"customerName":      func(c *Request) { c.Buyer.Name = "" },
		"email":             func(c *Request) { c.Buyer.Email = "Alex <alex@example.com>" },
		"addressLine1":      func(c *Request) { c.Address.Line1 = "" },
		"city":              func(c *Request) { c.Address.City = "" },
		"country":           func(c *Request) { c.Address.Country = "UK" },
		"lines":             func(c *Request) { c.Lines = nil },
		"lines.0.quantity":  func(c *Request) { c.Lines[0].Quantity = 0 },
		"lines.0.variantId": func(c *Request) { c.Lines[0].VariantID = "" },
		"lines.1.variantId": func(c *Request) { c.Lines = append(c.Lines, c.Lines[0]) },
	} {
		request := validRequest()
		change(&request)
		_, err := request.Normalize()
		var fieldErr *InvalidError
		require.ErrorAs(t, err, &fieldErr, field)
		require.Equal(t, field, fieldErr.Field)
	}
}

func TestIsCountryCode(t *testing.T) {
	t.Parallel()

	for _, code := range []string{"AD", "ZW", "GB", "VN"} {
		require.True(t, IsCountryCode(code), code)
	}
	for _, code := range []string{"", "U", "us", "UK", "XX", "D ", " A", "USA"} {
		require.False(t, IsCountryCode(code), code)
	}
}

func TestDiscountIsDividedByLineValue(t *testing.T) {
	t.Parallel()

	line := func(price string, quantity int) Line {
		amount, err := money.ParseAmount(price, "USD")
		require.NoError(t, err)
		return Line{UnitPrice: amount, Quantity: quantity}
	}
	request := validRequest()
	request.Discount = "10"
	order, err := New(request, "USD", []Line{line("10", 1), line("5", 2), line("10", 1)})
	require.NoError(t, err)
	require.Equal(t, "$3.33", order.Lines[0].Discount.Format())
	require.Equal(t, "$3.33", order.Lines[1].Discount.Format())
	require.Equal(t, "$3.34", order.Lines[2].Discount.Format(), "the last line takes the rest")
	require.Equal(t, "$20.00", order.Total().Format())

	request.Discount = "10.01"
	_, err = New(request, "USD", []Line{line("10", 1)})
	require.ErrorAs(t, err, new(*InvalidError))

	// Free lines divide a zero discount.
	request.Discount = ""
	_, err = New(request, "USD", []Line{line("0", 1), line("0", 1)})
	require.NoError(t, err)
}

func TestARepeatedRequestMatchesTheOrder(t *testing.T) {
	t.Parallel()

	request := validRequest()
	request.ShippingCharged = "5"
	request, err := request.Normalize()
	require.NoError(t, err)
	order, err := New(request, "USD", []Line{{VariantID: "v1", Quantity: 1, UnitPrice: usd("20")}})
	require.NoError(t, err)

	request.ShippingCharged = " 5.00"
	require.True(t, order.Matches(request))
	for name, change := range map[string]func(*Request){
		"buyer":    func(r *Request) { r.Buyer.Phone = "555" },
		"address":  func(r *Request) { r.Address.City = "Dallas" },
		"quantity": func(r *Request) { r.Lines = []OrderedVariant{{VariantID: "v1", Quantity: 2}} },
		"variant":  func(r *Request) { r.Lines = []OrderedVariant{{VariantID: "v2", Quantity: 1}} },
		"amount":   func(r *Request) { r.Tax = "1" },
	} {
		other := request
		change(&other)
		require.False(t, order.Matches(other), name)
	}
}
