package entities

import (
	"github.com/metap-org/metap/pkg/metadata"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/reconciler"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

// What a store sells.
const (
	Products = "pod.products"
	Variants = "pod.variants"
)

// Fields of a product and a variant that the rules read.
const (
	ProductTitle       = "title"
	ProductDescription = "description"
	ProductType        = "productType"
	ProductCurrency    = "currency"
	ProductPartner     = "preferredPartnerId"

	VariantProduct = "productId"
	VariantSKU     = "sku"
	VariantColor   = "color"
	VariantSize    = "size"
	VariantCost    = "baseCost"
	VariantPrice   = "retailPrice"

	Status = "status"
)

// States of a product. A variant is active or archived.
const (
	Draft    = "draft"
	Active   = "active"
	Archived = "archived"
)

const (
	// ActionMargins says what each variant would earn.
	ActionMargins = "margins"
	// ActionViews counts how often buyers opened a product.
	ActionViews = "views"
	// ActionPhotos has links for another shop.
	ActionPhotos = "photos"
)

// ActivateProduct is the change of status that needs variants with a price.
const ActivateProduct = "activate"

// MaxVariants is how many variants a product takes. One page of a list holds them all: metap gives 200.
const MaxVariants = 200

// ProductEntity is a product of a store. guard.Catalog holds its rules.
func ProductEntity() metadata.EntityDefinition {
	title := required(ProductTitle, "Title", 200).Sort().Search()
	description := metadata.NewField(ProductDescription, "Description", metadata.KindString).
		WithWidget(metadata.WidgetTextarea)
	description.MaxLength = metadata.Ptr(uint32(5000))
	return StoreRecord(metadata.EntityDefinition{
		Name:      Products,
		Label:     "Product",
		TableName: reconciler.QualifiedTableNameIn(Products, Schema),
		Fields: []metadata.EntityField{
			title,
			description,
			required(ProductType, "Product type", 64).Index().Search(),
			metadata.EnumField(ProductCurrency, "Currency", money.Currencies()...).Require(),
			metadata.RefField(ProductPartner, "Preferred partner", Partners, PartnerName),
			metadata.EnumField(Status, "Status", Draft, Active, Archived).Index(),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Products",
			Fields:      []string{ProductTitle, ProductType, StoreField, Status},
			Filters:     []string{StoreField, Status, ProductType},
			DefaultSort: metadata.Ptr(ProductTitle),
			MaxLimit:    100,
		}},
		Workflow: &metadata.EntityWorkflow{
			StateField:     Status,
			InitialState:   Draft,
			TerminalStates: []string{},
			Transitions: []metadata.WorkflowTransition{
				metadata.Transition(ActivateProduct, Draft, Active, "Activate"),
				metadata.Transition("withdraw", Active, Draft, "Back to draft"),
				metadata.Transition("archive", Active, Archived, "Archive"),
				metadata.Transition("archiveDraft", Draft, Archived, "Archive"),
				metadata.Transition("restore", Archived, Draft, "Restore as draft"),
			},
		},
		Actions: []metadata.EntityAction{
			onEntity(ActionPhotos, "Photos for another shop", permission.PolicyActionRead,
				"Photos of the approved designs of up to 50 products. The links work for 7 days without an account."),
			onRecord(ActionMargins, "Expected margins", permission.PolicyActionRead,
				"Says what one piece of each active variant would earn in a country. Changes nothing."),
			onRecord(ActionViews, "Views", permission.PolicyActionRead,
				"How often buyers opened the product on the public page: today, in 7 and in 30 days."),
		},
		Audit: &metadata.EntityAuditConfig{Enabled: true},
	})
}

// VariantEntity is one color and size of a product: what a buyer orders.
func VariantEntity() metadata.EntityDefinition {
	return StoreRecord(metadata.EntityDefinition{
		Name:      Variants,
		Label:     "Variant",
		TableName: reconciler.QualifiedTableNameIn(Variants, Schema),
		Fields: []metadata.EntityField{
			SameStoreRef(VariantProduct, "Product", Products, ProductTitle).Require().Index(),
			required(VariantSKU, "SKU", 64).Uniq().Sort().Search(),
			short(VariantColor, "Color", 64),
			short(VariantSize, "Size", 64),
			amount(VariantCost, "Base cost"),
			amount(VariantPrice, "Price"),
			metadata.EnumField(Status, "Status", Active, Archived).Index(),
		},
		UniqueConstraints: []metadata.EntityUniqueConstraint{
			{Fields: []string{VariantProduct, VariantColor, VariantSize}},
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Variants",
			Fields:      []string{VariantSKU, VariantProduct, VariantColor, VariantSize, VariantPrice, Status},
			Filters:     []string{VariantProduct, StoreField, Status},
			DefaultSort: metadata.Ptr(VariantSKU),
			MaxLimit:    MaxVariants,
		}},
		Workflow: &metadata.EntityWorkflow{
			StateField:     Status,
			InitialState:   Active,
			TerminalStates: []string{},
			Transitions: []metadata.WorkflowTransition{
				metadata.Transition("archive", Active, Archived, "Archive"),
				metadata.Transition("restore", Archived, Active, "Restore"),
			},
		},
		Audit: &metadata.EntityAuditConfig{Enabled: true},
	})
}

func short(name, label string, most uint32) metadata.EntityField {
	field := metadata.NewField(name, label, metadata.KindString)
	field.MaxLength = metadata.Ptr(most)
	return field
}

func required(name, label string, most uint32) metadata.EntityField {
	field := short(name, label, most).Require()
	field.MinLength = metadata.Ptr(uint32(1))
	return field
}

// amount is money that cannot be negative.
func amount(name, label string) metadata.EntityField {
	field := metadata.NewField(name, label, metadata.KindMoney)
	field.Min = metadata.Ptr(0.0)
	return field
}

func init() {
	metadata.SubmitEntity(ProductEntity)
	metadata.SubmitEntity(VariantEntity)
	metadata.SubmitRelatedViews(Products, func() []metadata.RelatedView {
		return []metadata.RelatedView{{
			Name: "variants", Label: "Variants", Entity: Variants, FilterField: VariantProduct,
			Fields: []string{VariantSKU, VariantColor, VariantSize, VariantCost, VariantPrice, Status},
			Limit:  metadata.Ptr(uint32(MaxVariants)),
		}}
	})
}
