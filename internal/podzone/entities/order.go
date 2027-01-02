package entities

import (
	"github.com/metap-org/metap/pkg/metadata"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/reconciler"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
)

// What buyers ordered. These records are written by the actions of package ordering only.
const (
	Orders        = "pod.orders"
	OrderContacts = "pod.order_contacts"
	OrderLines    = "pod.order_lines"
	Fulfillments  = "pod.fulfillments"
)

// OrderNotes is what people write about an order. They make a note as a plain record.
const OrderNotes = "pod.order_notes"

// Refunds are the payments that brought money back to buyers.
const Refunds = "pod.refunds"

// RefundStatus says whether an order owes its buyer money.
const RefundStatus = "refundStatus"

// NoteText is the only field of a note that a person fills in.
const NoteText = "text"

// OrderField names the order on each record that belongs to one.
const OrderField = "orderId"

// ShareKey opens the page of an order for its buyer. Whoever knows it sees the page.
const ShareKey = "shareKey"

// Actions of orders and fulfillments.
const (
	ActionPlace          = "place"
	ActionCancel         = "cancel"
	ActionChangeContact  = "changeContact"
	ActionShare          = "share"
	ActionForgetBuyer    = "forgetBuyer"
	ActionMailAgain      = "mailAgain"
	ActionPayBack        = "payBack"
	ActionPayBackMany    = "payBackMany"
	ActionTakeBack       = "takeBack"
	ActionRecommend      = "recommend"
	ActionAdvance        = "advance"
	ActionPartnerOptions = "partnerOptions"
	ActionReroute        = "reroute"
	ActionPrintAgain     = "printAgain"
	ActionChangePartner  = "changePartner"
	ActionOpenIssue      = "openIssue"
	ActionSetIssueStatus = "setIssueStatus"
	ActionHandleIssue    = "handleIssue"
	ActionShip           = "ship"
	ActionSettle         = "settle"
	ActionPlan           = "plan"
	ActionSheet          = "sheet"
)

// OrderEntity is what one buyer ordered.
func OrderEntity() metadata.EntityDefinition {
	return StoreRecord(metadata.EntityDefinition{
		Name:      Orders,
		Label:     "Order",
		TableName: reconciler.QualifiedTableNameIn(Orders, Schema),
		Indexes:   newestFirst(),
		Fields: []metadata.EntityField{
			required("title", "Products", 300).Search(),
			required("customerName", "Buyer", 200).Sort().Search(),
			required("country", "Country", 2),
			metadata.EnumField(Status, "Status", orders.OrderStatuses...).Require().Index(),
			metadata.NewField("pieces", "Pieces", metadata.KindNumber).Require(),
			metadata.EnumField("currency", "Currency", money.Currencies()...).Require(),
			amount("subtotal", "Subtotal").Require(),
			amount("discount", "Discount").Require(),
			amount("shippingCharged", "Shipping paid by the buyer").Require(),
			amount("tax", "Tax").Require(),
			amount("total", "Total").Require(),
			metadata.NewField("margin", "Margin", metadata.KindMoney),
			amount("refund", "To pay back"),
			amount("refunded", "Paid back"),
			metadata.EnumField(RefundStatus, "Money back", orders.RefundStatuses...).Index(),
			required("requestId", "Request", 100).Uniq(),
			// The number that the order has in the shop where the buyer ordered. People ask with it.
			short("reference", "Reference", orders.MaxReferenceChars).Search(),
			short(ShareKey, "Key of the page for the buyer", 64).Index(),
			// The payment provider, for an order that the buyer made in our shop.
			short(PaidWith, "Paid with", 40),
			metadata.EnumField("buyerMail", "Mail to the buyer", orders.MailStates...),
			metadata.EnumField("cancelMail", "Mail about the cancellation", orders.MailStates...),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Orders",
			Fields:   []string{"title", "customerName", "reference", StoreField, "total", "currency", Status},
			Filters:  []string{StoreField, Status, RefundStatus, "requestId"},
			MaxLimit: 100,
		}},
		// The history can never be changed, so who ordered is not in it. The key opens a page.
		Audit: &metadata.EntityAuditConfig{Enabled: true, RedactedFields: []string{"customerName", ShareKey}},
		Actions: []metadata.EntityAction{
			{
				Name: ActionPlace, Label: "Place an order", Scope: metadata.ActionScopeEntity,
				Description: "Copies the variants, chooses partners and starts their work. " +
					"The same requestId returns the first order.",
				Requires: permission.PolicyActionCreate,
			},
			{
				Name: ActionRecommend, Label: "Compare partners", Scope: metadata.ActionScopeEntity,
				Description: "Says which partners would make an order. Changes nothing.",
				Requires:    permission.PolicyActionCreate,
			},
			{
				Name: ActionCancel, Label: "Cancel the order", Scope: metadata.ActionScopeRecord,
				Description: "Cancels all its fulfillments, while no partner has started.",
				Requires:    permission.PolicyActionUpdate,
			},
			{
				Name: ActionChangeContact, Label: "Correct the buyer", Scope: metadata.ActionScopeRecord,
				Description: "Replaces the name, the contact and the address. The country stays.",
				Requires:    permission.PolicyActionUpdate,
			},
			{
				Name: ActionShare, Label: "Page for the buyer", Scope: metadata.ActionScopeRecord,
				Description: "Opens or closes the page where the buyer follows the order.",
				Requires:    permission.PolicyActionUpdate,
			},
			{
				Name: ActionMailAgain, Label: "Send the mail again", Scope: metadata.ActionScopeRecord,
				Description: "Sends the buyer the mail with the link once more, such as to a corrected address.",
				Requires:    permission.PolicyActionUpdate,
			},
			{
				Name: ActionPayBack, Label: "Paid back", Scope: metadata.ActionScopeRecord,
				Description: "Notes that a person paid the buyer all that was open. Moves no money.",
				Requires:    permission.PolicyActionUpdate,
			},
			{
				Name: ActionPayBackMany, Label: "Paid back", Scope: metadata.ActionScopeEntity,
				Description: "Does payBack for up to 100 orders, and says which were refused.",
				Requires:    permission.PolicyActionUpdate,
			},
			{
				Name: ActionForgetBuyer, Label: "Remove the buyer", Scope: metadata.ActionScopeRecord,
				Description: "Removes the name, the contact, the address and the notes of an order that is done.",
				Requires:    permission.PolicyActionUpdate,
			},
		},
	})
}

// OrderNoteEntity is a note about an order. People write phone numbers and addresses into notes, so the same
// roles read it as OrderContactEntity.
func OrderNoteEntity() metadata.EntityDefinition {
	return StoreRecord(metadata.EntityDefinition{
		Name:      OrderNotes,
		Label:     "Note",
		TableName: reconciler.QualifiedTableNameIn(OrderNotes, Schema),
		Fields: []metadata.EntityField{
			SameStoreRef(OrderField, "Order", Orders, "title").Require().Index(),
			required(NoteText, "Note", 2000).WithWidget(metadata.WidgetTextarea),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Notes",
			Fields: []string{OrderField, NoteText}, Filters: []string{StoreField, OrderField}, MaxLimit: 100,
		}},
	})
}

// OrderContactEntity is how to reach the buyer. It is a record of its own, because only those who work on
// orders may read it, and it has no history, so that nothing keeps a second copy.
func OrderContactEntity() metadata.EntityDefinition {
	return StoreRecord(metadata.EntityDefinition{
		Name:      OrderContacts,
		Label:     "Buyer contact",
		TableName: reconciler.QualifiedTableNameIn(OrderContacts, Schema),
		Fields: []metadata.EntityField{
			SameStoreRef(OrderField, "Order", Orders, "title").Require().Uniq(),
			short("email", "Email", 200),
			short("phone", "Phone", 200),
			required("addressLine1", "Address", 200),
			short("addressLine2", "Address line 2", 200),
			required("city", "City", 200),
			short("region", "State or region", 200),
			short("postalCode", "Postal code", 200),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Buyer contacts",
			Fields: []string{OrderField, "email", "city"}, Filters: []string{StoreField, OrderField},
			MaxLimit: 100,
		}},
	})
}

// FulfillmentEntity is the work of one partner for an order.
func FulfillmentEntity() metadata.EntityDefinition {
	date := func(name, label string) metadata.EntityField {
		return metadata.NewField(name, label, metadata.KindDatetime)
	}
	action := func(name, label string) metadata.EntityAction {
		return metadata.EntityAction{
			Name: name, Label: label, Scope: metadata.ActionScopeRecord, Requires: permission.PolicyActionUpdate,
		}
	}
	return StoreRecord(metadata.EntityDefinition{
		Name:      Fulfillments,
		Label:     "Fulfillment",
		TableName: reconciler.QualifiedTableNameIn(Fulfillments, Schema),
		Indexes:   newestFirst(),
		Fields: []metadata.EntityField{
			SameStoreRef(OrderField, "Order", Orders, "title").Require().Index(),
			metadata.RefField("partnerId", "Partner", Partners, PartnerName).Index(),
			required("title", "Products", 300).Search(),
			required("customerName", "Buyer", 200).Search(),
			required("country", "Country", 2),
			metadata.NewField("pieces", "Pieces", metadata.KindNumber).Require(),
			metadata.EnumField(Status, "Status", orders.Statuses...).Require().Index(),
			short("summary", "Why this partner", 2000),
			short("blockCode", "Block", 64),
			short("blockReason", "Why it is blocked", 2000),
			note("cancelReason", "Why it was cancelled"),
			date("cancelledAt", "Cancelled"),

			short("assignee", "Assigned to", 200).Search(),
			date("shipBy", "Ship by").Sort(),
			date("resolveIssueBy", "Resolve the issue by"),
			// Counted once, when the work leaves the partner. daysLate is empty for work that was in time.
			metadata.NewField("daysToShip", "Days until shipped", metadata.KindNumber),
			metadata.NewField("daysLate", "Days late", metadata.KindNumber),

			metadata.EnumField("currency", "Currency", money.Currencies()...).Require(),
			amount("total", "Paid by the buyer").Require(),
			amount("fulfillmentCost", "Fulfillment cost"),
			amount("shippingCost", "Shipping cost"),
			amount("issueCost", "Cost of the issue for the store"),
			amount("issueRefund", "Money back to the buyer"),
			metadata.NewField("margin", "Margin", metadata.KindMoney),

			metadata.EnumField("issueType", "Issue", orders.IssueTypes...),
			metadata.EnumField("issueStatus", "Issue status", orders.IssueStatuses...).Index(),
			metadata.EnumField("issueResolution", "Issue resolution", orders.IssueResolutions...),
			note("issueNotes", "Issue notes"),

			metadata.EnumField("shipmentStatus", "Shipment", orders.ShipmentStatuses...).Require().Index(),
			short("carrier", "Carrier", 200),
			short("trackingNumber", "Tracking number", 200).Search(),
			short("trackingUrl", "Tracking link", 2000),
			note("shipmentNotes", "Shipment notes"),
			date("shippedAt", "Shipped"),
			date("deliveredAt", "Delivered"),

			metadata.EnumField("settlementStatus", "Settlement", orders.SettlementStatuses...).Require().Index(),
			note("settlementNotes", "Settlement notes"),

			metadata.EnumField("buyerSms", "SMS to the buyer", orders.SMSStates...),
			metadata.EnumField("buyerMail", "Mail to the buyer", orders.MailStates...),

			SameStoreRef("replaces", "Goes on for", Fulfillments, "title").Index(),
			metadata.EnumField("replaceReason", "Why there is new work", orders.ReplaceReasons...),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Fulfillments",
			Fields: []string{"title", "customerName", "partnerId", Status, "issueStatus", "shipmentStatus", "assignee"},
			Filters: []string{
				StoreField, OrderField, "partnerId", Status, "issueStatus", "shipmentStatus", "settlementStatus",
				"replaces",
			},
			MaxLimit: 100,
		}},
		Audit: &metadata.EntityAuditConfig{Enabled: true, RedactedFields: []string{"customerName"}},
		Actions: []metadata.EntityAction{
			action(ActionAdvance, "Next step"),
			action(ActionPartnerOptions, "Compare partners"),
			action(ActionReroute, "Choose a partner"),
			action(ActionPrintAgain, "Print again"),
			action(ActionChangePartner, "Another partner"),
			action(ActionOpenIssue, "Report an issue"),
			action(ActionSetIssueStatus, "Change the issue"),
			action(ActionHandleIssue, "Record the cost of the issue"),
			action(ActionShip, "Record the shipment"),
			action(ActionSettle, "Record the costs"),
			action(ActionPlan, "Assign"),
			action(ActionCancel, "Cancel"),
			{
				Name: ActionSheet, Label: "Work sheet", Scope: metadata.ActionScopeEntity,
				Description: "What partners need to make and send the work. Changes nothing.",
				Requires:    permission.PolicyActionUpdate,
			},
		},
	})
}

// OrderLineEntity is a copy of a variant as it was ordered, so a later change of the product does not
// change the order. It refers to the variant too, which therefore cannot be deleted.
func OrderLineEntity() metadata.EntityDefinition {
	return StoreRecord(metadata.EntityDefinition{
		Name:      OrderLines,
		Label:     "Order line",
		TableName: reconciler.QualifiedTableNameIn(OrderLines, Schema),
		Fields: []metadata.EntityField{
			SameStoreRef(OrderField, "Order", Orders, "title").Require().Index(),
			SameStoreRef("fulfillmentId", "Fulfillment", Fulfillments, "title").Require().Index(),
			metadata.NewField("position", "Position", metadata.KindNumber).Require().Sort(),
			SameStoreRef("variantId", "Variant", Variants, VariantSKU).Require().Index(),
			required("title", "Product", 200),
			required(ProductType, "Product type", 64),
			required(VariantSKU, "SKU", 64),
			short(VariantColor, "Color", 64),
			short(VariantSize, "Size", 64),
			metadata.NewField("quantity", "Quantity", metadata.KindNumber).Require(),
			amount("unitPrice", "Price").Require(),
			amount("unitBaseCost", "Base cost"),
			amount("discount", "Discount").Require(),
			// What to print. Empty when the product had no approved design at the time of the order.
			SameStoreRef(RevisionField, "Design", Revisions, "title").Index(),
			// A line that is printed once more, which the buyer did not order again.
			metadata.NewField("again", "Printed again", metadata.KindBoolean),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Order lines",
			Fields:      []string{"position", "title", VariantSKU, VariantColor, VariantSize, "quantity", "unitPrice"},
			Filters:     []string{StoreField, OrderField, "fulfillmentId", "variantId", "again"},
			DefaultSort: metadata.Ptr("position"),
			MaxLimit:    100,
		}},
	})
}

// RefundEntity is money that a person paid back to the buyer of an order. An order that was cancelled in parts can have
// several.
func RefundEntity() metadata.EntityDefinition {
	return StoreRecord(metadata.EntityDefinition{
		Name:      Refunds,
		Label:     "Payment to a buyer",
		TableName: reconciler.QualifiedTableNameIn(Refunds, Schema),
		Indexes:   newestFirst(),
		Fields: []metadata.EntityField{
			SameStoreRef(OrderField, "Order", Orders, "title").Require().Index(),
			amount("amount", "Amount").Require(),
			metadata.EnumField("currency", "Currency", money.Currencies()...).Require(),
			metadata.NewField("paidOn", "Paid on", metadata.KindDate).Require(),
			short("reference", "Reference of the payment", orders.MaxPaymentReference),
			metadata.EnumField(Status, "Status", orders.PaymentStates...).Require().Index(),
			note("takenBackReason", "Why it was taken back"),
			metadata.EnumField("buyerMail", "Mail to the buyer", orders.MailStates...),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Payments to buyers",
			Fields:   []string{OrderField, StoreField, "amount", "currency", "paidOn", "reference", Status},
			Filters:  []string{StoreField, OrderField, Status},
			MaxLimit: 100,
		}},
		Audit: &metadata.EntityAuditConfig{Enabled: true},
		Actions: []metadata.EntityAction{{
			Name: ActionTakeBack, Label: "Take back", Scope: metadata.ActionScopeRecord,
			Description: "Says that the payment was noted by mistake. The order owes the money again.",
			Requires:    permission.PolicyActionUpdate,
		}},
	})
}

func note(name, label string) metadata.EntityField {
	return short(name, label, 2000).WithWidget(metadata.WidgetTextarea)
}

func init() {
	metadata.SubmitEntity(OrderEntity)
	metadata.SubmitEntity(OrderContactEntity)
	metadata.SubmitEntity(FulfillmentEntity)
	metadata.SubmitEntity(OrderLineEntity)
	metadata.SubmitEntity(OrderNoteEntity)
	metadata.SubmitEntity(RefundEntity)

	lines := []string{"title", VariantSKU, VariantColor, VariantSize, "quantity", "unitPrice", "discount"}
	metadata.SubmitRelatedViews(Orders, func() []metadata.RelatedView {
		return []metadata.RelatedView{
			{Name: "lines", Label: "Lines", Entity: OrderLines, FilterField: OrderField, Fields: lines},
			{
				Name: "fulfillments", Label: "Fulfillments", Entity: Fulfillments, FilterField: OrderField,
				Fields: []string{"title", "partnerId", Status, "shipmentStatus", "margin"},
			},
		}
	})
	metadata.SubmitRelatedViews(Fulfillments, func() []metadata.RelatedView {
		return []metadata.RelatedView{
			{Name: "lines", Label: "Lines", Entity: OrderLines, FilterField: "fulfillmentId", Fields: lines},
		}
	})
}
