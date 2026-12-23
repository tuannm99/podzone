package fulfillment

import "github.com/tuannm99/podzone/pkg/ddd"

type UpdateOrderShipmentCmd struct {
	StoreID        string
	OrderID        string
	ShipmentStatus string
	Carrier        string
	TrackingNumber string
	TrackingURL    string
	Notes          string
	// Version is the one the caller saw. Nil changes any version.
	Version *ddd.Version
}
