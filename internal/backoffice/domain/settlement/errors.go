package settlement

import (
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/ddd"
)

var (
	ErrOrderIDRequired = ddd.NewDomainError("SETTLEMENT_ORDER_ID_REQUIRED", "settlement order id is required")

	ErrStatusInvalid          = shared.NewFieldError("settlementStatus", "invalid settlement status")
	ErrFulfillmentCostInvalid = shared.NewFieldError("fulfillmentCost", "invalid fulfillment cost")
	ErrShippingCostInvalid    = shared.NewFieldError("shippingCost", "invalid shipping cost")
	ErrIssueCostInvalid       = shared.NewFieldError("issueCost", "invalid issue cost")
	ErrIssueResolutionInvalid = shared.NewFieldError("issueResolution", "invalid issue resolution")

	ErrIssueContextRequired = &shared.PreconditionError{
		Message: "the cost of an issue needs an active exception or delivery issue",
	}
)
