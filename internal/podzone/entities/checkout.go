package entities

import (
	"github.com/metap-org/metap/pkg/metadata"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/reconciler"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

// Checkouts are what buyers want to order in a shop, before there is an order.
const Checkouts = "pod.checkouts"

// Fields of a checkout, and of what belongs to one.
const (
	// CheckoutKey opens the page of the checkout for its buyer, and later that of the order.
	CheckoutKey = "key"
	// PaidWith is the payment provider.
	PaidWith = "paidWith"
	// ShippingPrices of a store is what its buyers pay. A store without any sells nothing.
	ShippingPrices = "shippingPrices"
)

// States of a checkout.
const (
	CheckoutOpen = "open"
	// CheckoutPaid waits for its order.
	CheckoutPaid   = "paid"
	CheckoutPlaced = "placed"
	// CheckoutStuck is paid, and its order could not be placed.
	CheckoutStuck = "stuck"
	// CheckoutEnded was not paid in time, and has forgotten its buyer.
	CheckoutEnded = "ended"
)

// CheckoutEntity has the address of the buyer until there is an order. So only those who work on orders may read it,
// and it has no history.
func CheckoutEntity() metadata.EntityDefinition {
	return StoreRecord(metadata.EntityDefinition{
		Name:      Checkouts,
		Label:     "Checkout",
		TableName: reconciler.QualifiedTableNameIn(Checkouts, Schema),
		Indexes:   newestFirst(),
		Fields: []metadata.EntityField{
			metadata.EnumField(Status, "Status",
				CheckoutOpen, CheckoutPaid, CheckoutPlaced, CheckoutStuck, CheckoutEnded).Require().Index(),
			required("title", "Products", 300),
			required(CheckoutKey, "Key of the page for the buyer", 64).Index(),
			required("requestId", "Request", 100).Uniq(),
			required("country", "Country", 2),
			metadata.EnumField("currency", "Currency", money.Currencies()...).Require(),
			amount("subtotal", "Subtotal").Require(),
			amount("shipping", "Shipping").Require(),
			amount("total", "Total").Require(),
			// The variants with the prices and costs of the start.
			metadata.NewField("lines", "Lines", metadata.KindJSON).Require(),
			// Empty once there is an order, or when nobody paid.
			metadata.NewField("buyer", "Buyer", metadata.KindJSON),
			short(PaidWith, "Paid with", 40),
			short("payment", "Payment", 200),
			SameStoreRef(OrderField, "Order", Orders, "title").Index(),
			short("problem", "Why there is no order", 2000),
			short("origin", "Address for the mail to the buyer", 300),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Checkouts",
			Fields:   []string{"title", "country", StoreField, "total", "currency", Status, OrderField},
			Filters:  []string{StoreField, Status, OrderField, "requestId"},
			MaxLimit: 100,
		}},
		Actions: []metadata.EntityAction{{
			Name: ActionPlace, Label: "Place the order again", Scope: metadata.ActionScopeRecord,
			Description: "Tries again after the order of a paid checkout could not be placed.",
			Requires:    permission.PolicyActionUpdate,
		}},
	})
}

func init() { metadata.SubmitEntity(CheckoutEntity) }
