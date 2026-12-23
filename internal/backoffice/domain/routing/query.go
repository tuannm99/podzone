package routing

import (
	"context"

	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
)

type RecommendRoutedOrderPartnerQuery struct {
	StoreID string
	Lines   []orderctx.OrderedVariant
	Country string
}

type RoutingQueryUsecase interface {
	RecommendRoutedOrderPartner(
		ctx context.Context,
		query RecommendRoutedOrderPartnerQuery,
	) (*RoutedOrderRecommendation, error)
}
