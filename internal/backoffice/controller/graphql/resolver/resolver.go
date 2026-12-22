package resolver

import (
	backofficeoperations "github.com/tuannm99/podzone/internal/backoffice/application/operations"
	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	storectx "github.com/tuannm99/podzone/internal/backoffice/domain/store"
)

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require here.

type Resolver struct {
	StoreUsecase        storectx.StoreUsecase
	ProductUsecase      catalogctx.ProductUsecase
	OrderRoutingUsecase backofficeoperations.OrderRoutingUsecase
}

func NewResolver(
	storeUC storectx.StoreUsecase,
	productUC catalogctx.ProductUsecase,
	orderRoutingUC backofficeoperations.OrderRoutingUsecase,
) *Resolver {
	return &Resolver{
		StoreUsecase:        storeUC,
		ProductUsecase:      productUC,
		OrderRoutingUsecase: orderRoutingUC,
	}
}
