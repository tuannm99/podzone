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
