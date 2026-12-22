package order

import (
	"time"

	"github.com/tuannm99/podzone/pkg/ddd"
)

type DomainEvent = ddd.DomainEvent

type FulfillmentOrderReceived struct {
	OrderID    string
	StoreID    string
	Quantity   int
	OccurredAt time.Time
}

var _ DomainEvent = FulfillmentOrderReceived{}

func (e FulfillmentOrderReceived) EventType() string {
	return "FulfillmentOrderReceived"
}

func (e FulfillmentOrderReceived) OccurredAtTime() time.Time {
	return e.OccurredAt
}

type FulfillmentOrderQueued struct {
	OrderID    string
	StoreID    string
	Partner    string
	OccurredAt time.Time
}

var _ DomainEvent = FulfillmentOrderQueued{}

func (e FulfillmentOrderQueued) EventType() string {
	return "FulfillmentOrderQueued"
}

func (e FulfillmentOrderQueued) OccurredAtTime() time.Time {
	return e.OccurredAt
}

type FulfillmentOrderRoutingBlocked struct {
	OrderID    string
	StoreID    string
	ReasonCode string
	Reason     string
	OccurredAt time.Time
}

var _ DomainEvent = FulfillmentOrderRoutingBlocked{}

func (e FulfillmentOrderRoutingBlocked) EventType() string {
	return "FulfillmentOrderRoutingBlocked"
}

func (e FulfillmentOrderRoutingBlocked) OccurredAtTime() time.Time {
	return e.OccurredAt
}

type FulfillmentOrderShipped struct {
	OrderID    string
	StoreID    string
	Partner    string
	OccurredAt time.Time
}

var _ DomainEvent = FulfillmentOrderShipped{}

func (e FulfillmentOrderShipped) EventType() string {
	return "FulfillmentOrderShipped"
}

func (e FulfillmentOrderShipped) OccurredAtTime() time.Time {
	return e.OccurredAt
}

type FulfillmentOrderAdvanced struct {
	OrderID    string
	StoreID    string
	Status     string
	Partner    string
	OccurredAt time.Time
}

var _ DomainEvent = FulfillmentOrderAdvanced{}

func (e FulfillmentOrderAdvanced) EventType() string {
	return "FulfillmentOrderAdvanced"
}

func (e FulfillmentOrderAdvanced) OccurredAtTime() time.Time {
	return e.OccurredAt
}

type FulfillmentOrderQueueControlUpdated struct {
	OrderID          string
	StoreID          string
	OperatorAssignee string
	OccurredAt       time.Time
}

var _ DomainEvent = FulfillmentOrderQueueControlUpdated{}

func (e FulfillmentOrderQueueControlUpdated) EventType() string {
	return "FulfillmentOrderQueueControlUpdated"
}

func (e FulfillmentOrderQueueControlUpdated) OccurredAtTime() time.Time {
	return e.OccurredAt
}

type FulfillmentOrderRoutingResolved struct {
	OrderID                  string
	StoreID                  string
	Partner                  string
	PreviousPartner          string
	PreviousRoutingBlockCode string
	OccurredAt               time.Time
}

var _ DomainEvent = FulfillmentOrderRoutingResolved{}

func (e FulfillmentOrderRoutingResolved) EventType() string {
	return "FulfillmentOrderRoutingResolved"
}

func (e FulfillmentOrderRoutingResolved) OccurredAtTime() time.Time {
	return e.OccurredAt
}
