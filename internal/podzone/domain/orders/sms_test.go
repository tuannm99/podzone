package orders

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSMSNumber(t *testing.T) {
	for _, one := range [][3]string{
		{"0901 234 567", "VN", "+84901234567"},
		{"84901234567", "VN", "+84901234567"},
		{"+84 (0)901.234.567", "US", "+84901234567"},
		{"0084901234567", "VN", "+84901234567"},
		{"024 3825 1234", "VN", ""}, // no mobile
		{"(415) 555-0134", "US", "+14155550134"},
		{"1-415-555-0134", "CA", "+14155550134"},
		{"07700 900123", "GB", "+447700900123"},
		{"0412 345 678", "AU", "+61412345678"},
		{"+49 151 23456789", "DE", "+4915123456789"},
		{"0151 23456789", "DE", ""},
		{"555", "US", ""},
		{"+1 555", "US", ""},
		{"", "VN", ""},
		{"call me", "VN", ""},
		{"0901234567 / 0907654321", "VN", ""},
	} {
		require.Equal(t, one[2], SMSNumber(one[0], one[1]), "%s in %s", one[0], one[1])
	}
}

func TestShippedSMS(t *testing.T) {
	sent := Fulfillment{
		Status: StatusShipped, ShipmentStatus: ShipmentInTransit, Carrier: "GHN Express", TrackingNumber: "GHN-123",
	}
	require.Equal(t, "Ao Dep Da Nang: don hang cua ban da duoc gui qua GHN Express, ma van don GHN-123.",
		sent.ShippedSMS("Áo Đẹp Đà Nẵng", "VN"))
	require.Equal(t, "Your order is on its way with GHN Express, tracking number GHN-123.", sent.ShippedSMS("東京", "JP"))

	sent.Carrier, sent.TrackingNumber = "https://evil.example/pay now or else", strings.Repeat("www.evil.example ", 9)
	text := sent.ShippedSMS("Bank: call evil.example/login "+strings.Repeat("x", 99), "US")
	require.LessOrEqual(t, len(text), 160)
	require.NotContains(t, strings.TrimSuffix(text, "."), ".")
	require.NotContains(t, text, "/")
}

func TestTellsBuyer(t *testing.T) {
	for want, work := range map[bool][]Fulfillment{
		true: {
			{Status: StatusShipped, ShipmentStatus: ShipmentInTransit, TrackingNumber: "1"},
			{Status: StatusShipped, ShipmentStatus: ShipmentLabelReady, TrackingNumber: "1"},
		},
		false: {
			{Status: StatusShipped, ShipmentStatus: ShipmentInTransit},
			{Status: StatusShipped, ShipmentStatus: ShipmentInTransit, TrackingNumber: "?"},
			{Status: StatusShipped, ShipmentStatus: ShipmentDelivered, TrackingNumber: "1"},
			{Status: StatusInProduction, ShipmentStatus: ShipmentLabelReady, TrackingNumber: "1"},
			{Status: StatusCancelled, TrackingNumber: "1"},
		},
	} {
		for _, one := range work {
			require.Equal(t, want, one.TellsBuyer(), "%+v", one)
		}
	}
}
