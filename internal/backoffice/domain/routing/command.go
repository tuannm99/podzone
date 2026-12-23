package routing

import (
	"context"

	"github.com/tuannm99/podzone/pkg/ddd"
)

type ForceRerouteBlockedOrderCmd struct {
	StoreID          string
	OrderID          string
	PreferredPartner string
	// Version is the one the caller saw. Nil changes any version.
	Version *ddd.Version
}

type RoutingCommandUsecase interface {
	ForceRerouteBlockedOrder(ctx context.Context, cmd ForceRerouteBlockedOrderCmd) (*RoutedOrder, error)
}
