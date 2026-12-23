package order

import (
	"time"

	"github.com/tuannm99/podzone/pkg/ddd"
)

type AdvanceFulfillmentOrderCmd struct {
	StoreID string
	OrderID string
	// Version is the one the caller saw. Nil changes any version.
	Version *ddd.Version
}

type UpdateOrderQueueControlCmd struct {
	StoreID          string
	OrderID          string
	OperatorAssignee string
	ShipmentSlaDueAt *time.Time
	IssueSlaDueAt    *time.Time
	// Version is the one the caller saw. Nil changes any version.
	Version *ddd.Version
}

type BulkUpdateOrdersCmd struct {
	StoreID          string
	OrderIDs         []string
	OperatorAssignee *string
	ShipmentSlaDueAt *time.Time
	SettlementStatus *string
}
