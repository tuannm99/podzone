package exception

import "github.com/tuannm99/podzone/pkg/ddd"

type OpenOrderExceptionCmd struct {
	StoreID       string
	OrderID       string
	ExceptionType string
	// Version is the one the caller saw. Nil changes any version.
	Version *ddd.Version
}

type UpdateOrderExceptionStatusCmd struct {
	StoreID string
	OrderID string
	Status  string
	// Version is the one the caller saw. Nil changes any version.
	Version *ddd.Version
}
