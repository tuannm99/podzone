package orders

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

func TestOrderedMail(t *testing.T) {
	total, err := money.Parse("45", "USD")
	require.NoError(t, err)
	const link = "https://acme.example.com/order/abc"

	subject, text := OrderedMail("Áo Đẹp", "VN", total, link)
	require.Equal(t, "Đơn hàng của bạn ở Áo Đẹp", subject)
	require.Contains(t, text, "Cảm ơn bạn đã đặt hàng ở Áo Đẹp.")
	require.Contains(t, text, total.Format())
	require.Contains(t, text, "\n"+link+"\n")

	subject, text = OrderedMail("東京", "JP", total, link)
	require.Equal(t, "Your order from 東京", subject)
	require.Contains(t, text, "\n"+link+"\n")

	subject, text = OrderedMail("?", "US", total, link)
	require.Equal(t, "Your order", subject)
	require.Contains(t, text, "Thank you for your order.")

	subject, text = OrderedMail("Bank\r\nhttps://evil.example/login "+strings.Repeat("ạ", 99), "US", total, link)
	require.LessOrEqual(t, len([]rune(subject)), 80)
	require.Contains(t, subject, "Bank https evil example login")
	require.NotContains(t, subject, "\n")
	require.Equal(t, 1, strings.Count(text, "://"))
	require.NotContains(t, text, "evil.example")
}

func TestShippedMail(t *testing.T) {
	work := Fulfillment{Carrier: "Giao Hàng Nhanh", TrackingNumber: "GHN-1"}
	subject, text := work.ShippedMail("Áo Đẹp", "VN", 1, "")
	require.Equal(t, "Đơn hàng của bạn ở Áo Đẹp đã được gửi đi", subject)
	require.Equal(t, subject+".\n\nĐơn vị vận chuyển: Giao Hàng Nhanh\nMã vận đơn: GHN-1\n", text)

	const link = "https://acme.example.com/order/abc"
	work = Fulfillment{Carrier: "http://evil.example", TrackingNumber: "www.evil.example/pay"}
	subject, text = work.ShippedMail("", "US", 2, link)
	require.Equal(t, "Your order is on its way", subject)
	require.Contains(t, text, "2 parcels")
	require.Contains(t, text, "\n"+link+"\n")
	require.NotContains(t, text, "evil.example")
	require.Equal(t, 1, strings.Count(text, "://"))
}

func TestCancelledMail(t *testing.T) {
	sum, err := money.Parse("41", "USD")
	require.NoError(t, err)
	subject, text := CancelledMail("Tees www.evil.example", "US", true, sum, "")
	require.Equal(t, "Your order from Tees www evil example was cancelled", subject)
	require.Equal(t, subject+".\n\nTo be paid back: $41.00\n", text)

	subject, text = CancelledMail("Áo Đẹp", "VN", false, money.Zero("USD"), "https://acme.example.com/order/abc")
	require.Equal(t, "Một phần đơn hàng của bạn ở Áo Đẹp đã bị huỷ", subject)
	require.Contains(t, text, "Phần còn lại")
	require.NotContains(t, text, "hoàn lại")
	require.Contains(t, text, "\nhttps://acme.example.com/order/abc\n")
}

func TestPaidBackMail(t *testing.T) {
	sum, err := money.Parse("41", "USD")
	require.NoError(t, err)
	subject, text := PaidBackMail("Tees www.evil.example", "US", sum, "2026-12-05", "")
	require.Equal(t, "Money was paid back to you by Tees www evil example", subject)
	require.Contains(t, text, "\nPaid back: $41.00\nOn: 5 December 2026\n")
	require.NotContains(t, text, "See the order")

	subject, text = PaidBackMail("Áo Đẹp", "VN", sum, "2026-12-05", "https://acme.example.com/order/abc")
	require.Equal(t, "Bạn đã được hoàn tiền từ Áo Đẹp", subject)
	require.Contains(t, text, "05/12/2026")
	require.Contains(t, text, "\nhttps://acme.example.com/order/abc\n")
}
