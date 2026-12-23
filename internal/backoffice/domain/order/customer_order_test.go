package order

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
)

func validCmd() CreateOrderCmd {
	return CreateOrderCmd{
		StoreID:   "store-1",
		RequestID: "req-1",
		Buyer:     Buyer{Name: "Alex"},
		Address:   Address{Line1: "1 Main St", City: "Austin", Country: " us "},
		Lines:     []OrderedVariant{{VariantID: "v1", Quantity: 1}},
	}
}

func TestNormalizeChecksFields(t *testing.T) {
	t.Parallel()

	cmd, err := validCmd().Normalize()
	require.NoError(t, err)
	require.Equal(t, "US", cmd.Address.Country)

	for field, change := range map[string]func(*CreateOrderCmd){
		"requestId":               func(c *CreateOrderCmd) { c.RequestID = " " },
		"customerName":            func(c *CreateOrderCmd) { c.Buyer.Name = "" },
		"email":                   func(c *CreateOrderCmd) { c.Buyer.Email = "Alex <alex@example.com>" },
		"shippingAddress.line1":   func(c *CreateOrderCmd) { c.Address.Line1 = "" },
		"shippingAddress.city":    func(c *CreateOrderCmd) { c.Address.City = "" },
		"shippingAddress.country": func(c *CreateOrderCmd) { c.Address.Country = "UK" },
		"lines":                   func(c *CreateOrderCmd) { c.Lines = nil },
		"lines.0.quantity":        func(c *CreateOrderCmd) { c.Lines[0].Quantity = 0 },
		"lines.0.variantId":       func(c *CreateOrderCmd) { c.Lines[0].VariantID = "" },
		"lines.1.variantId":       func(c *CreateOrderCmd) { c.Lines = append(c.Lines, c.Lines[0]) },
	} {
		cmd := validCmd()
		change(&cmd)
		_, err := cmd.Normalize()
		var fieldErr *shared.FieldError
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
		amount, err := shared.ParseAmount(price, "USD")
		require.NoError(t, err)
		return Line{UnitPrice: amount, Quantity: quantity}
	}
	cmd := validCmd()
	cmd.Discount = "10"
	order, err := NewCustomerOrder("o1", cmd, "USD", []Line{line("10", 1), line("5", 2), line("10", 1)}, time.Now())
	require.NoError(t, err)
	require.Equal(t, "$3.33", order.Lines[0].Discount.Format())
	require.Equal(t, "$3.33", order.Lines[1].Discount.Format())
	require.Equal(t, "$3.34", order.Lines[2].Discount.Format(), "the last line takes the rest")
	require.Equal(t, "$20.00", order.Total().Format())

	cmd.Discount = "10.01"
	_, err = NewCustomerOrder("o1", cmd, "USD", []Line{line("10", 1)}, time.Now())
	require.ErrorAs(t, err, new(*shared.FieldError))

	// Free lines divide a zero discount.
	cmd.Discount = ""
	_, err = NewCustomerOrder("o1", cmd, "USD", []Line{line("0", 1), line("0", 1)}, time.Now())
	require.NoError(t, err)
}
