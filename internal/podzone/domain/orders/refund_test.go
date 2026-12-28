package orders

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

func TestRefundStatus(t *testing.T) {
	usd := func(raw string) money.Money {
		m, err := money.Parse(raw, money.USD)
		if raw != "" {
			require.NoError(t, err)
		}
		return m
	}
	for _, one := range []struct{ refund, refunded, status, open string }{
		{"0", "", "", "0"},
		{"0", "0", "", "0"},
		{"20", "", RefundOwed, "20"},
		{"20", "0", RefundOwed, "20"},
		{"20", "5.5", RefundOwed, "14.5"},
		{"20", "20", RefundPaid, "0"},
	} {
		require.Equal(t, one.status, RefundStatus(usd(one.refund), usd(one.refunded)), one)
		require.Equal(t, usd(one.open).Amount(), RefundOpen(usd(one.refund), usd(one.refunded)).Amount(), one)
	}
}

func TestTheDayOfAPayment(t *testing.T) {
	ordered := time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC)
	now := time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)
	for day, fits := range map[string]bool{
		"2026-12-28": true, "2026-12-29": true, "2026-12-30": false,
		"2026-12-09": true, "2026-12-08": false, "28.12.2026": false, "": false,
	} {
		_, err := NewPayment(day, "", ordered, now)
		require.Equal(t, fits, err == nil, day)
	}
}

// Two parcels for 20 and 10, 6 for the shipping and 2 for the tax.
func TestIssuesGiveBackNoMoreThanWasPaid(t *testing.T) {
	usd := func(raw string) money.Money {
		m, err := money.ParseAmount(raw, money.USD)
		require.NoError(t, err)
		return m
	}
	shipping, tax := usd("6"), usd("2")
	for _, one := range []struct {
		first, second             string
		cancelSecond, cancelFirst bool
		refund, margin            string
		fits                      bool
	}{
		{"0", "0", false, false, "$0.00", "$36.00", true},
		{"5", "0", false, false, "$5.00", "$31.00", true},
		{"20", "10", false, false, "$30.00", "$6.00", true},
		{"26", "0", false, false, "$26.00", "$10.00", true},
		{"28", "0", false, false, "$28.00", "$10.00", true}, // The tax was no income.
		{"28", "0", true, false, "$38.00", "$0.00", true},
		{"24", "14", false, false, "$38.00", "$0.00", true},
		{"24", "14", true, false, "$38.00", "$0.00", true},
		{"5", "4", true, false, "$15.00", "$21.00", true},
		{"5", "4", true, true, "$38.00", "$0.00", true},
		{"29", "0", false, false, "", "", false},
		{"24", "15", false, false, "", "", false},
	} {
		parts := []*Fulfillment{
			{Total: usd("20"), IssueRefund: usd(one.first)}, {Total: usd("10"), IssueRefund: usd(one.second)},
		}
		for i, cancelled := range []bool{one.cancelFirst, one.cancelSecond} {
			parts[i].Status = StatusShipped
			if cancelled {
				parts[i].Status = StatusCancelled
			}
			parts[i].FulfillmentCost, parts[i].ShippingCost, parts[i].IssueCost = usd("0"), usd("0"), usd("0")
			parts[i].countMargin()
		}
		err := MayRefund(shipping, tax, parts)
		require.Equal(t, one.fits, err == nil, one)
		if one.fits {
			require.Equal(t, one.refund, OrderRefund(shipping, tax, parts).Format(), one)
			require.Equal(t, one.margin, OrderMargin(shipping, parts).Format(), one)
		}
	}
}
