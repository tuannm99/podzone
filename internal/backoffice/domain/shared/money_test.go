package shared

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func usd(t *testing.T, raw string) Money {
	t.Helper()
	money, err := ParseMoney(raw, CurrencyUSD)
	require.NoError(t, err)
	return money
}

func TestParseAmount(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		raw, currency, amount string
	}{
		{"12.5", "USD", "12.50"},
		{" 0.07 ", "USD", "0.07"},
		{"1.10", "EUR", "1.10"},
		{"0", "USD", "0.00"},
		{"120000", "VND", "120000"},
		{"5.00", "JPY", "5"},
		// 1.15 * 100 is 114.99… in floating point.
		{"1.15", "USD", "1.15"},
	} {
		money, err := ParseAmount(tt.raw, tt.currency)
		require.NoError(t, err, tt.raw)
		require.Equal(t, tt.amount, money.Amount())
		require.Equal(t, tt.currency, money.Currency())
	}

	for _, tt := range []struct{ raw, currency string }{
		{"", "USD"},
		{"-1", "USD"},
		{"$1", "USD"},
		{"1,000", "USD"},
		{"1.005", "USD"},
		{"1.5", "VND"},
		{"1e3", "USD"},
		{"1", "XXX"},
		{"99999999999999999999", "USD"},
		{"10000000001", "USD"},
	} {
		_, err := ParseAmount(tt.raw, tt.currency)
		require.Error(t, err, tt.raw)
	}
}

func TestParseMoneyReadsWrittenAmounts(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]string{
		"$12.50":    "$12.50",
		"$-1.00":    "$-1.00",
		"-$1.00":    "$-1.00",
		"12.5 usd":  "$12.50",
		"USD 7":     "$7.00",
		"$1,200.00": "$1200.00",
	} {
		money, err := ParseMoney(raw, CurrencyUSD)
		require.NoError(t, err, raw)
		require.Equal(t, want, money.Format())
	}
	for _, raw := range []string{"", "TBD", "12,50", "12.50 EUR", "about 5", "--1", "1.2.3"} {
		_, err := ParseMoney(raw, CurrencyUSD)
		require.Error(t, err, raw)
	}

	dong, err := ParseMoney("120000 VND", "VND")
	require.NoError(t, err)
	require.Equal(t, "120000 VND", dong.Format())
}

func TestMoneyIsUnknownWithUnknownOrOtherCurrency(t *testing.T) {
	t.Parallel()

	ten := usd(t, "10")
	require.Equal(t, "$7.50", ten.Sub(usd(t, "2.50")).Format())
	require.False(t, ten.Add(Money{}).IsKnown())
	require.False(t, Money{}.Add(ten).IsKnown())
	require.False(t, ten.Sub(ZeroMoney("EUR")).IsKnown())
	require.Equal(t, "TBD", Money{}.MulInt(3).Format())
	require.Nil(t, Money{}.MinorUnits())
	_, ok := ten.Compare(Money{})
	require.False(t, ok)
}

func TestShareRoundsDown(t *testing.T) {
	t.Parallel()

	require.Equal(t, "$3.33", usd(t, "10").Share(usd(t, "1"), usd(t, "3")).Format())
	require.Equal(t, "$0.00", usd(t, "0").Share(usd(t, "0"), usd(t, "0")).Format())
	// The product of these two does not fit in an int64.
	big := usd(t, "9000000000")
	require.Equal(t, big, big.Share(big, big))
}
