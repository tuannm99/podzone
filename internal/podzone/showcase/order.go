package showcase

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/metap-org/metap/pkg/web"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

// States of a parcel, in the words of a buyer. What went wrong with a partner is not for them.
const (
	parcelPreparing = "preparing"
	parcelMaking    = "making"
	parcelSent      = "sent"
	parcelDelivered = "delivered"
	parcelCancelled = "cancelled"
)

// orderOutput has no name, address or price: a link can end up with other people.
type orderOutput struct {
	Store     string         `json:"store"`
	Reference string         `json:"reference"`
	OrderedAt time.Time      `json:"orderedAt"`
	Parcels   []parcelOutput `json:"parcels"`
	// Refund is null when no money goes back.
	Refund *refundOutput `json:"refund"`
}

// refundOutput says no sum, as the rest of the page has none.
type refundOutput struct {
	Status string `json:"status"`
	// PaidOn is the day of the last payment, once all is paid.
	PaidOn *string `json:"paidOn"`
}

type parcelOutput struct {
	Status         string       `json:"status"`
	Carrier        string       `json:"carrier"`
	TrackingNumber string       `json:"trackingNumber"`
	TrackingURL    string       `json:"trackingUrl"`
	SentAt         *time.Time   `json:"sentAt"`
	DeliveredAt    *time.Time   `json:"deliveredAt"`
	Lines          []lineOutput `json:"lines"`
	// Again is true for a parcel with what was printed once more for the buyer.
	Again bool `json:"again"`

	// What the order of the parcels follows from: the place of the first line, and the time for a second print.
	first  int
	madeAt time.Time
}

type lineOutput struct {
	Title    string `json:"title"`
	Color    string `json:"color"`
	Size     string `json:"size"`
	Quantity int    `json:"quantity"`
}

type orderData struct {
	StoreID   uuid.UUID `json:"storeId"`
	Reference string    `json:"reference"`

	RefundStatus string `json:"refundStatus"`
}

type partData struct {
	Status         string     `json:"status"`
	ShipmentStatus string     `json:"shipmentStatus"`
	Carrier        string     `json:"carrier"`
	TrackingNumber string     `json:"trackingNumber"`
	TrackingURL    string     `json:"trackingUrl"`
	ShippedAt      *time.Time `json:"shippedAt"`
	DeliveredAt    *time.Time `json:"deliveredAt"`

	Replaces      *uuid.UUID `json:"replaces"`
	ReplaceReason string     `json:"replaceReason"`
}

type orderedLine struct {
	FulfillmentID uuid.UUID `json:"fulfillmentId"`
	Again         bool      `json:"again"`
	Position      int       `json:"position"`
	lineOutput
}

var shareKey = regexp.MustCompile(`^[0-9a-f]{40}$`)

// ServeOrder answers with what the buyer of an order may know.
func (s *Service) ServeOrder(w http.ResponseWriter, r *http.Request) {
	out, err := s.orderPage(r.Context(), r.PathValue("key"))
	// The address of the page is a secret, and what it shows changes.
	w.Header().Set("Cache-Control", "no-store")
	web.Respond(w, http.StatusOK, out, err)
}

func (s *Service) orderPage(ctx context.Context, key string) (orderOutput, error) {
	unknown := action.NotFound("There is no such order.")
	tenant := tenantctx.From(ctx)
	if tenant == uuid.Nil || !shareKey.MatchString(key) {
		return orderOutput{}, unknown
	}
	rc := &permission.RequestContext{TenantID: tenant.String()}
	found, err := records.Where[orderData](ctx, s.Records, rc, entities.Orders,
		fmt.Sprintf("%s = %q", entities.ShareKey, key))
	if err != nil {
		return orderOutput{}, err
	}
	if len(found) == 0 {
		return orderOutput{}, unknown
	}
	order := found[0]
	store, err := records.One[storeRow](ctx, s.Records, rc, entities.Stores, order.Data.StoreID)
	if err != nil {
		return orderOutput{}, err
	}
	ofOrder := [2]string{entities.OrderField, order.ID.String()}
	parts, err := records.All[partData](ctx, s.Records, rc, entities.Fulfillments, "", ofOrder)
	if err != nil {
		return orderOutput{}, err
	}
	lines, err := records.All[orderedLine](ctx, s.Records, rc, entities.OrderLines, "position", ofOrder)
	if err != nil {
		return orderOutput{}, err
	}
	out := orderOutput{
		Store: store.Data.Name, Reference: order.Data.Reference, OrderedAt: order.CreatedAt,
		Parcels: make([]parcelOutput, 0, len(parts)),
	}
	if out.Refund, err = s.refundOf(ctx, rc, order.Data.RefundStatus, ofOrder); err != nil {
		return orderOutput{}, err
	}
	// Which partner makes it is not for the buyer, so work that another one took over is no parcel.
	handedOver := map[uuid.UUID]bool{}
	for _, part := range parts {
		if part.Data.Replaces != nil && part.Data.ReplaceReason == orders.ReplaceOtherPartner {
			handedOver[*part.Data.Replaces] = true
		}
	}
	for _, part := range parts {
		if handedOver[part.ID] {
			continue
		}
		parcel := parcel(part.Data)
		parcel.madeAt = part.CreatedAt
		for _, line := range lines {
			if line.Data.FulfillmentID == part.ID {
				if len(parcel.Lines) == 0 {
					parcel.first = line.Data.Position
				}
				parcel.Lines = append(parcel.Lines, line.Data.lineOutput)
				parcel.Again = parcel.Again || line.Data.Again
			}
		}
		out.Parcels = append(out.Parcels, parcel)
	}
	// The number of a parcel stays when another partner takes it over, and when more is sent.
	slices.SortFunc(out.Parcels, func(x, y parcelOutput) int {
		if x.Again != y.Again {
			if y.Again {
				return -1
			}
			return 1
		}
		if x.Again {
			return x.madeAt.Compare(y.madeAt)
		}
		return cmp.Compare(x.first, y.first)
	})
	return out, nil
}

func parcel(part partData) parcelOutput {
	out := parcelOutput{Status: parcelPreparing, Lines: []lineOutput{}}
	switch {
	case part.Status == orders.StatusCancelled:
		out.Status = parcelCancelled
		return out
	case part.ShipmentStatus == orders.ShipmentDelivered:
		out.Status = parcelDelivered
	// Work that was marked as sent by hand has no time.
	case part.ShippedAt != nil || part.Status == orders.StatusShipped:
		out.Status = parcelSent
	case part.Status == orders.StatusInProduction:
		out.Status = parcelMaking
		return out
	default:
		return out
	}
	// A number that a partner made before the parcel left leads nowhere yet.
	out.Carrier, out.TrackingNumber, out.TrackingURL = part.Carrier, part.TrackingNumber, part.TrackingURL
	out.SentAt, out.DeliveredAt = part.ShippedAt, part.DeliveredAt
	return out
}

func (s *Service) refundOf(
	ctx context.Context, rc *permission.RequestContext, status string, ofOrder [2]string,
) (*refundOutput, error) {
	if status == "" {
		return nil, nil //nolint:nilnil // No money goes back.
	}
	out := &refundOutput{Status: status}
	if status != orders.RefundPaid {
		return out, nil
	}
	type paymentData struct {
		PaidOn string `json:"paidOn"`
	}
	paid, err := records.All[paymentData](ctx, s.Records, rc, entities.Refunds, "",
		ofOrder, [2]string{entities.Status, orders.PaymentPaid})
	for _, payment := range paid {
		if out.PaidOn == nil || *out.PaidOn < payment.Data.PaidOn {
			out.PaidOn = &payment.Data.PaidOn
		}
	}
	return out, err
}
