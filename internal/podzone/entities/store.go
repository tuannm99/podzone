// Package entities declares what the podzone service stores. metap makes the tables, the REST
// routes, the checks and the audit trail from these definitions.
package entities

import (
	"github.com/metap-org/metap/pkg/metadata"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/reconciler"
)

// Schema is the database schema of the tables.
const Schema = "pod"

// Stores is the name of the store entity.
const Stores = "pod.stores"

// ScopeStore is the scope of a role that a person holds in one store only.
const ScopeStore = "store"

// States of a store.
const (
	StoreDraft    = "draft"
	StoreActive   = "active"
	StoreInactive = "inactive"
)

// StoreAddress is where everybody can see the products of the store. The page is closed without one.
const StoreAddress = "shopAddress"

// SMSWhenShipped turns on the SMS to buyers whose order is on its way.
const SMSWhenShipped = "smsWhenShipped"

// MailWhenOrdered turns on the mail with the link to the order, to buyers who ordered in the shop.
const MailWhenOrdered = "mailWhenOrdered"

// MailWhenShipped turns on the mail to buyers whose order is on its way.
const MailWhenShipped = "mailWhenShipped"

// MailWhenCancelled turns on the mail to buyers whose order was cancelled, or a part of it.
const MailWhenCancelled = "mailWhenCancelled"

// MailWhenPaidBack turns on the mail to buyers who were paid back.
const MailWhenPaidBack = "mailWhenPaidBack"

// StoreEntity is one shop of a workspace.
func StoreEntity() metadata.EntityDefinition {
	name := metadata.NewField("name", "Name", metadata.KindString).Require().Uniq().Sort().Search()
	name.MinLength, name.MaxLength = metadata.Ptr(uint32(1)), metadata.Ptr(uint32(200))
	description := metadata.NewField("description", "Description", metadata.KindString)
	description.MaxLength = metadata.Ptr(uint32(2000))

	return metadata.EntityDefinition{
		Name:      Stores,
		Label:     "Store",
		TableName: reconciler.QualifiedTableNameIn(Stores, Schema),
		Fields: []metadata.EntityField{
			name,
			description,
			short(StoreAddress, "Address of the public page", 60).Uniq(),
			metadata.NewField(ShippingPrices, "Shipping prices for buyers", metadata.KindJSON),
			metadata.NewField(MailWhenOrdered, "Mail to the buyer with the link to the order", metadata.KindBoolean),
			metadata.NewField(MailWhenShipped, "Mail to the buyer with the tracking number", metadata.KindBoolean),
			metadata.NewField(MailWhenCancelled, "Mail to the buyer when the order is cancelled", metadata.KindBoolean),
			metadata.NewField(MailWhenPaidBack, "Mail to the buyer when money was paid back", metadata.KindBoolean),
			metadata.NewField(SMSWhenShipped, "SMS to the buyer with the tracking number", metadata.KindBoolean),
			metadata.EnumField("status", "Status", StoreDraft, StoreActive, StoreInactive).Index(),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Stores",
			Fields:      []string{"name", "status"},
			Filters:     []string{"status"},
			DefaultSort: metadata.Ptr("name"),
			MaxLimit:    100,
		}},
		Workflow: &metadata.EntityWorkflow{
			StateField:     "status",
			InitialState:   StoreDraft,
			TerminalStates: []string{},
			Transitions: []metadata.WorkflowTransition{
				metadata.Transition("activate", StoreDraft, StoreActive, "Activate"),
				metadata.Transition("deactivate", StoreActive, StoreInactive, "Deactivate"),
				metadata.Transition("reactivate", StoreInactive, StoreActive, "Activate again"),
			},
		},
		Audit:  &metadata.EntityAuditConfig{Enabled: true},
		Scopes: []permission.ScopeBinding{metadata.ScopeSelf(ScopeStore)},
	}
}

func init() { metadata.SubmitEntity(StoreEntity) }
