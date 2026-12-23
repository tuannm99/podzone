package routing

import (
	"time"

	orderctx "github.com/tuannm99/podzone/internal/backoffice/domain/order"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/ddd"
)

const (
	RoutedOrderStatusQueued         = "queued"
	RoutedOrderStatusRoutingBlocked = "routing_blocked"
	RoutedOrderStatusInProduction   = "in_production"
	RoutedOrderStatusShipped        = "shipped"

	RoutedOrderExceptionStatusOpen      = "open"
	RoutedOrderExceptionStatusEscalated = "escalated"
	RoutedOrderExceptionStatusResolved  = "resolved"

	RoutedOrderShipmentStatusAwaitingLabel = "awaiting_label"
	RoutedOrderShipmentStatusLabelReady    = "label_ready"
	RoutedOrderShipmentStatusInTransit     = "in_transit"
	RoutedOrderShipmentStatusDelivered     = "delivered"
	RoutedOrderShipmentStatusDeliveryIssue = "delivery_issue"

	RoutedOrderSettlementStatusPending    = "pending"
	RoutedOrderSettlementStatusReconciled = "reconciled"
	RoutedOrderSettlementStatusPaid       = "paid"
	RoutedOrderSettlementStatusDisputed   = "disputed"

	RoutedOrderIssueResolutionMonitor      = "monitor"
	RoutedOrderIssueResolutionReprint      = "reprint"
	RoutedOrderIssueResolutionRefund       = "refund"
	RoutedOrderIssueResolutionCarrierClaim = "carrier_claim"
	RoutedOrderIssueResolutionAddressRetry = "address_retry"

	RoutedOrderActivityTypeSystem         = "system"
	RoutedOrderActivityTypeShipmentNote   = "shipment_note"
	RoutedOrderActivityTypeSettlementNote = "settlement_note"
	RoutedOrderActivityTypeIssueNote      = "issue_note"
)

type RoutedOrderActivity struct {
	Type      string                      `json:"type"`
	Actor     string                      `json:"actor"`
	Message   string                      `json:"message"`
	Details   []RoutedOrderActivityDetail `json:"details"`
	CreatedAt time.Time                   `json:"createdAt"`
}

type RoutedOrderActivityDetail struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type RoutedOrderActivityFeedEntry struct {
	StoreID          string              `json:"storeId"`
	OrderID          string              `json:"orderId"`
	ProductTitle     string              `json:"productTitle"`
	Partner          string              `json:"partner"`
	OperatorAssignee string              `json:"operatorAssignee"`
	Activity         RoutedOrderActivity `json:"activity"`
}

type RoutedOrderActivityFeedPage struct {
	Entries    []RoutedOrderActivityFeedEntry `json:"entries"`
	Total      int                            `json:"total"`
	NextCursor *string                        `json:"nextCursor,omitempty"`
}

// RoutedOrder is a fulfillment order: the work of one partner for a customer order.
// ProductTitle, Quantity and Total sum up its lines; Total is after the discount.
type RoutedOrder struct {
	ID                     string
	AggregateVersion       ddd.Version
	StoreID                string
	CustomerOrderID        string
	Currency               string
	Country                string
	Lines                  []orderctx.Line
	ProductTitle           string
	PartnerID              string
	Partner                string
	Quantity               int
	Total                  shared.Money
	CustomerName           string
	Status                 string
	Timeline               []string
	ActivityLog            []RoutedOrderActivity
	ExceptionType          string
	ExceptionStatus        string
	ShipmentStatus         string
	ShipmentCarrier        string
	ShipmentTrackingNumber string
	ShipmentTrackingURL    string
	ShipmentNotes          string
	OperatorAssignee       string
	ShipmentSlaDueAt       *time.Time
	IssueSlaDueAt          *time.Time
	RoutingBlockCode       string
	RoutingBlockReason     string
	BaseCostSnapshot       shared.Money
	FulfillmentCost        shared.Money
	ShippingCost           shared.Money
	IssueCost              shared.Money
	IssueResolution        string
	IssueNotes             string
	RealizedMargin         shared.Money
	SettlementStatus       string
	SettlementNotes        string
	ShippedAt              *time.Time
	DeliveredAt            *time.Time
	CreatedAt              time.Time
	UpdatedAt              time.Time
}
