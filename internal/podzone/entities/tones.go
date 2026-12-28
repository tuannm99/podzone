package entities

import (
	"github.com/metap-org/metap/pkg/metadata"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
)

// Colors of a badge in the web app.
const (
	good    = "success"
	caution = "warning"
	bad     = "destructive"
	quiet   = "outline"
	doing   = "info"
)

// tones says which values a list should make easy to see. Any other value has a neutral color.
var tones = map[string]map[string]map[string]string{
	Stores:    {Status: {Active: good, Draft: quiet}},
	Partners:  {Status: {Active: good}},
	Products:  {Status: {Active: good, Draft: quiet}},
	Variants:  {Status: {Active: good}},
	Pictures:  {Status: {PictureReady: good, PictureRejected: bad}},
	Revisions: {Status: {RevisionApproved: good, RevisionReplaced: quiet}},
	Images:    {Status: {"done": good, "failed": bad, "queued": quiet}},
	Checkouts: {
		Status: {
			CheckoutPaid: caution, CheckoutPlaced: good, CheckoutStuck: bad, CheckoutEnded: quiet,
		},
	},
	Orders: {
		Status: {
			"needs_attention":   bad,
			"queued":            quiet,
			"in_production":     doing,
			"partially_shipped": caution,
			"shipped":           good,
			"cancelled":         quiet,
		},
		RefundStatus: {orders.RefundOwed: caution, orders.RefundPaid: good},
	},
	Refunds: {Status: {orders.PaymentPaid: good, orders.PaymentTakenBack: quiet}},
	Fulfillments: {
		Status: {
			"routing_blocked": bad, "queued": quiet, "in_production": doing, "shipped": good, "cancelled": quiet,
		},
		"issueStatus":      {"open": caution, "escalated": bad, "resolved": good},
		"shipmentStatus":   {"awaiting_label": quiet, "delivered": good, "delivery_issue": bad},
		"settlementStatus": {"pending": quiet, "paid": good, "disputed": bad},
	},
}

func init() {
	for entity, fields := range tones {
		metadata.SubmitFieldDisplayHints(entity, func() []metadata.FieldDisplayHint {
			hints := make([]metadata.FieldDisplayHint, 0, len(fields))
			for field, byValue := range fields {
				hints = append(hints, metadata.FieldDisplayHint{Field: field, EnumTones: byValue})
			}
			return hints
		})
	}
}
