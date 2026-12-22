package catalog

import "github.com/tuannm99/podzone/internal/backoffice/domain/shared"

var (
	ErrProductNotFound = &shared.NotFoundError{Message: "product not found"}
	ErrProductStale    = &shared.ConflictError{
		Message: "the product was changed by someone else; reload it and try again",
	}
	ErrSKUUsed        = &shared.ConflictError{Message: "the SKU is already used in this store"}
	ErrOptionsUsed    = &shared.ConflictError{Message: "two variants have the same color and size"}
	ErrVariantOrdered = &shared.PreconditionError{
		Message: "a variant that was ordered can be archived, not deleted",
	}
	ErrDesignRevisionNotFound = &shared.NotFoundError{Message: "design not found for this product"}
	ErrPartnerNotFound        = shared.NewFieldError(
		"preferredPartnerId",
		"the preferred partner is not an active partner",
	)
)
