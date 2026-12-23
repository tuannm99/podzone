package exception

import (
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/ddd"
)

var (
	ErrOrderIDRequired = ddd.NewDomainError("EXCEPTION_ORDER_ID_REQUIRED", "order id is required")

	ErrStatusInvalid = shared.NewFieldError("status", "invalid exception status")
	ErrTypeInvalid   = shared.NewFieldError("exceptionType", "invalid exception type")

	ErrNoActiveType         = &shared.PreconditionError{Message: "the order has no issue"}
	ErrAlreadyActive        = &shared.PreconditionError{Message: "the order has an issue that is not resolved"}
	ErrResolvedCannotReopen = &shared.PreconditionError{Message: "a resolved issue cannot be reopened; report a new one"}
)
