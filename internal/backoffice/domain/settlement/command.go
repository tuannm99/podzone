package settlement

import "github.com/tuannm99/podzone/pkg/ddd"

type UpdateOrderSettlementCmd struct {
	StoreID          string
	OrderID          string
	FulfillmentCost  string
	ShippingCost     string
	SettlementStatus string
	Notes            string
	// Version is the one the caller saw. Nil changes any version.
	Version *ddd.Version
}

type UpdateOrderIssueHandlingCmd struct {
	StoreID         string
	OrderID         string
	IssueCost       string
	IssueResolution string
	Notes           string
	// Version is the one the caller saw. Nil changes any version.
	Version *ddd.Version
}
