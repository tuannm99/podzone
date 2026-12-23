package fulfillment

import (
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/ddd"
)

var (
	ErrOrderIDRequired = ddd.NewDomainError("FULFILLMENT_ORDER_ID_REQUIRED", "fulfillment order id is required")

	ErrShipmentStatusInvalid = shared.NewFieldError("shipmentStatus", "invalid shipment status")
	ErrCarrierRequired       = shared.NewFieldError("carrier", "a carrier is required for this shipment status")
	ErrTrackingURLInvalid    = shared.NewFieldError(
		"trackingUrl",
		"the tracking link must start with http:// or https://",
	)
	ErrPartnerRequired = &shared.PreconditionError{Message: "choose a partner before shipping"}
	ErrAlreadyShipped  = &shared.PreconditionError{
		Message: "the order was shipped already; its shipment cannot go back to the label",
	}
)
