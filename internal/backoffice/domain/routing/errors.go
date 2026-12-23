package routing

import (
	"errors"

	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/ddd"
)

var (
	ErrStoreScopeRequired = ddd.NewDomainError("STORE_SCOPE_REQUIRED", "store scope is required")
	ErrStoreScopeMismatch = ddd.NewDomainError(
		"STORE_SCOPE_MISMATCH",
		"explicit store id does not match the authorized request scope",
	)
	ErrRoutedOrderNotFound = ddd.NewDomainError("ROUTED_ORDER_NOT_FOUND", "routed order not found")

	ErrOrderNotFound = &shared.NotFoundError{Message: "order not found"}
	// ErrRequestIDUsed is internal: the caller reads the order that has the id.
	ErrRequestIDUsed   = errors.New("request id is already used")
	ErrRequestIDReused = &shared.ConflictError{Message: "the request id was used for a different order"}
	ErrProductsChanged = &shared.ConflictError{Message: "a product was changed at the same time; try again"}
	ErrMixedCurrencies = shared.NewFieldError("lines", "all products of an order must have the same currency")
)
