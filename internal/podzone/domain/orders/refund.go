package orders

import (
	"strings"
	"time"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

// What became of the money that goes back to the buyer of an order. It is empty when nothing does.
const (
	RefundOwed = "owed"
	RefundPaid = "paid"
)

// RefundStatuses are these.
var RefundStatuses = []string{RefundOwed, RefundPaid}

// States of a payment to a buyer. One that was taken back does not count: the person had marked the wrong order.
const (
	PaymentPaid      = "paid"
	PaymentTakenBack = "taken_back"
)

// PaymentStates are these.
var PaymentStates = []string{PaymentPaid, PaymentTakenBack}

// Limits of the texts of a payment.
const (
	MaxPaymentReference = 100
	maxTakenBackReason  = 2000
)

// Day is how a day is written.
const Day = time.DateOnly

// RefundOpen is what is still to pay back: refund less what was paid. A refund that nobody counted is none.
func RefundOpen(refund, refunded money.Money) money.Money {
	if !refund.IsKnown() {
		return money.Zero(refund.Currency())
	}
	if !refunded.IsKnown() {
		return refund
	}
	return refund.Sub(refunded)
}

// RefundStatus is the state of an order with these amounts.
func RefundStatus(refund, refunded money.Money) string {
	switch {
	case above0(RefundOpen(refund, refunded)):
		return RefundOwed
	case above0(refund):
		return RefundPaid
	default:
		return ""
	}
}

func above0(m money.Money) bool {
	return m.IsKnown() && !m.IsNegative() && m.Amount() != money.Zero(m.Currency()).Amount()
}

// Payment is money that a person says was paid back.
type Payment struct{ PaidOn, Reference string }

// NewPayment checks what a person says. The day is that of the shop, which can be a day away from UTC on both sides.
func NewPayment(paidOn, reference string, ordered, now time.Time) (Payment, error) {
	day, err := time.Parse(Day, paidOn)
	reference = strings.TrimSpace(reference)
	switch {
	case err != nil:
		return Payment{}, wrong("paidOn", "must be a day such as 2026-12-31")
	case day.After(now.UTC().AddDate(0, 0, 1)):
		return Payment{}, wrong("paidOn", "must not be in the future")
	case paidOn < ordered.UTC().AddDate(0, 0, -1).Format(Day):
		return Payment{}, wrong("paidOn", "must not be before the order")
	case len([]rune(reference)) > MaxPaymentReference:
		return Payment{}, wrong("reference", "must have at most 100 characters")
	}
	return Payment{PaidOn: paidOn, Reference: reference}, nil
}

// WhyTakenBack checks the reason to take a payment back.
func WhyTakenBack(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || len([]rune(reason)) > maxTakenBackReason {
		return "", wrong("reason", "say why, in at most 2,000 characters")
	}
	return reason, nil
}
