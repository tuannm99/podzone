package order

import (
	"time"
)

type AdvanceFulfillmentOrderCmd struct {
	StoreID string
	OrderID string
}

type UpdateOrderQueueControlCmd struct {
	StoreID          string
	OrderID          string
	OperatorAssignee string
	ShipmentSlaDueAt *time.Time
	IssueSlaDueAt    *time.Time
}

type BulkUpdateOrdersCmd struct {
	StoreID          string
	OrderIDs         []string
	OperatorAssignee *string
	ShipmentSlaDueAt *time.Time
	SettlementStatus *string
}
