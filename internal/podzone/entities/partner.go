package entities

import (
	"github.com/metap-org/metap/pkg/metadata"
	"github.com/metap-org/metap/pkg/reconciler"
)

// Partners is the name of the partner entity.
const Partners = "pod.partners"

// Fields of a partner that the guard reads.
const (
	PartnerCode         = "partnerCode"
	PartnerName         = "name"
	PartnerEmail        = "contactEmail"
	PartnerProductTypes = "supportedProductTypes"
	PartnerRegions      = "supportedRegions"
	PartnerShipping     = "shippingCostRules"
)

// PartnerEntity is a company that prints, packs or ships for the workspace.
func PartnerEntity() metadata.EntityDefinition {
	code := metadata.NewField(PartnerCode, "Code", metadata.KindString).Uniq().Sort().Search()
	code.MaxLength = metadata.Ptr(uint32(120))
	name := metadata.NewField(PartnerName, "Name", metadata.KindString).Require().Sort().Search()
	name.MinLength, name.MaxLength = metadata.Ptr(uint32(1)), metadata.Ptr(uint32(200))
	slaDays := metadata.NewField("slaDays", "SLA (days)", metadata.KindNumber)
	slaDays.Min = metadata.Ptr(0.0)
	priority := metadata.NewField("routingPriority", "Routing priority", metadata.KindNumber).Sort()
	priority.Min = metadata.Ptr(0.0)
	cost := metadata.NewField("baseFulfillmentCost", "Base fulfillment cost", metadata.KindMoney)
	cost.Min = metadata.Ptr(0.0)

	return metadata.EntityDefinition{
		Name:      Partners,
		Label:     "Partner",
		TableName: reconciler.QualifiedTableNameIn(Partners, Schema),
		Fields: []metadata.EntityField{
			code,
			name,
			metadata.EnumField("partnerType", "Type", "print_on_demand", "fulfillment", "dropship_supplier").
				Require().
				Index(),
			metadata.NewField("contactName", "Contact", metadata.KindString),
			metadata.NewField(PartnerEmail, "Contact email", metadata.KindString),
			metadata.NewField("notes", "Notes", metadata.KindString).WithWidget(metadata.WidgetTextarea),
			metadata.NewField(PartnerProductTypes, "Product types", metadata.KindJSON).
				WithWidget(metadata.WidgetTags),
			metadata.NewField(PartnerRegions, "Regions", metadata.KindJSON).
				WithWidget(metadata.WidgetTags),
			slaDays,
			priority,
			cost,
			metadata.NewField(PartnerShipping, "Shipping costs", metadata.KindJSON),
			metadata.EnumField("status", "Status", "active", "inactive").Index(),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Partners",
			Fields:      []string{PartnerCode, PartnerName, "partnerType", "status"},
			Filters:     []string{"status", "partnerType"},
			DefaultSort: metadata.Ptr(PartnerName),
			MaxLimit:    100,
		}},
		Workflow: &metadata.EntityWorkflow{
			StateField:     "status",
			InitialState:   "active",
			TerminalStates: []string{},
			Transitions: []metadata.WorkflowTransition{
				metadata.Transition("deactivate", "active", "inactive", "Deactivate"),
				metadata.Transition("activate", "inactive", "active", "Activate"),
			},
		},
		Audit: &metadata.EntityAuditConfig{Enabled: true},
	}
}

func init() { metadata.SubmitEntity(PartnerEntity) }
