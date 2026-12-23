package order

import (
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/ddd"
)

var (
	ErrOrderIDRequired      = ddd.NewDomainError("ORDER_ID_REQUIRED", "fulfillment order id is required")
	ErrStoreIDRequired      = ddd.NewDomainError("STORE_ID_REQUIRED", "fulfillment order store id is required")
	ErrProductTitleRequired = ddd.NewDomainError(
		"ORDER_PRODUCT_TITLE_REQUIRED",
		"fulfillment order product title is required",
	)
	ErrQuantityInvalid       = ddd.NewDomainError("ORDER_QUANTITY_INVALID", "fulfillment order quantity is invalid")
	ErrRoutingReasonRequired = ddd.NewDomainError(
		"ORDER_ROUTING_REASON_REQUIRED",
		"routing block reason is required when partner is empty",
	)
	ErrStatusInvalid = ddd.NewDomainError("ORDER_STATUS_INVALID", "invalid fulfillment order status")

	ErrActiveException = &shared.PreconditionError{
		Message: "resolve the active exception before advancing the routed order",
	}
	ErrRoutingBlocked = &shared.PreconditionError{
		Message: "resolve the routing block before advancing the routed order",
	}
	ErrSettlementStatusInvalid = shared.NewFieldError("settlementStatus", "invalid settlement status")

	ErrNotRoutingBlocked = ddd.NewDomainError(
		"ORDER_NOT_ROUTING_BLOCKED",
		"fulfillment order is not routing blocked",
	)
	ErrRoutingPartnerRequired = ddd.NewDomainError(
		"ORDER_ROUTING_PARTNER_REQUIRED",
		"selected routing partner is required",
	)
)
