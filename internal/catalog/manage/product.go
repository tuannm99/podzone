// Package manage is the page for blank products: people of the platform add one with its photos, print areas and
// colors, and publish it without a new version of podzone. It has a database and accounts of its own, and runs as
// `catalog manage`, apart from the program that answers browsers. See docs/09-pzep/PZEP-0071-page-for-blank-products.md
package manage

import (
	"os"

	"github.com/metap-org/metap/pkg/bootstrap"
	"github.com/metap-org/metap/pkg/metadata"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/reconciler"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

// Products is the name of the entity.
const Products = "cat.products"

// Editor is the role that adds, changes and publishes products. An admin also manages the accounts.
const Editor = "catalog_editor"

const (
	draft     = "draft"
	published = "published"
	withdrawn = "withdrawn"

	actionPublish  = "publish"
	actionWithdraw = "withdraw"

	keyField = "key"
)

// ownFields are written by the actions only.
var ownFields = []string{"status", "publishedId", "publishedVersion", "publishedAt"}

// product is a record. Its photos name files in the storage.
type product struct {
	Key         string                 `json:"key"`
	Name        string                 `json:"name"`
	ProductType string                 `json:"productType"`
	Source      string                 `json:"source"`
	License     string                 `json:"license"`
	Colors      []design.TemplateColor `json:"colors"`
	Sides       []design.TemplateSide  `json:"sides"`
	Views       []design.TemplateView  `json:"views"`
	Status      string                 `json:"status"`
	// PublishedID is the version that the editor shows, or showed last.
	PublishedID string `json:"publishedId"`
}

// ProductEntity is a blank product that people work on. What designs use is a version of it, which never changes.
func ProductEntity() metadata.EntityDefinition {
	text := func(name, label string, longest uint32) metadata.EntityField {
		field := metadata.NewField(name, label, metadata.KindString).Require()
		field.MinLength, field.MaxLength = metadata.Ptr(uint32(1)), metadata.Ptr(longest)
		return field
	}
	return metadata.EntityDefinition{
		Name:      Products,
		Label:     "Blank product",
		TableName: reconciler.QualifiedTableNameIn(Products, "cat"),
		Fields: []metadata.EntityField{
			text("name", "Name", 200).Sort().Search(),
			text(keyField, "Key", 63).Uniq().Sort().Search(),
			text("productType", "Product type", 100).Sort(),
			text("source", "Who made the photos", 500),
			text("license", "Why we may use them", 500),
			metadata.EnumField("status", "Status", draft, published, withdrawn).Require().Index(),
			metadata.NewField("colors", "Colors", metadata.KindJSON),
			metadata.NewField("sides", "Print areas", metadata.KindJSON),
			metadata.NewField("views", "Photos", metadata.KindJSON),
			metadata.NewField("publishedId", "Published version", metadata.KindString),
			// The version of the record right after it was published. A later one has changes that nobody sees yet.
			metadata.NewField("publishedVersion", "Published record version", metadata.KindNumber),
			metadata.NewField("publishedAt", "Published", metadata.KindDatetime),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Blank products",
			Fields:      []string{"name", keyField, "productType", "status", "publishedAt"},
			Filters:     []string{"status"},
			DefaultSort: metadata.Ptr("name"),
			MaxLimit:    100,
		}},
		Actions: []metadata.EntityAction{
			{
				Name: actionPublish, Label: "Publish", Scope: metadata.ActionScopeRecord,
				Requires:    permission.PolicyActionUpdate,
				Description: "Makes a version of the product, which the editor shows within a minute.",
			},
			{
				Name: actionWithdraw, Label: "Withdraw", Scope: metadata.ActionScopeRecord,
				Requires:    permission.PolicyActionUpdate,
				Description: "Nobody can choose the product any more. Designs that have it go on.",
			},
		},
		Audit: &metadata.EntityAuditConfig{Enabled: true},
	}
}

func init() {
	metadata.SubmitEntity(ProductEntity)
	metadata.SubmitFieldDisplayHints(Products, func() []metadata.FieldDisplayHint {
		return []metadata.FieldDisplayHint{{
			Field: "status", EnumTones: map[string]string{draft: "outline", published: "success", withdrawn: "warning"},
		}}
	})
	bootstrap.Submit(func() bootstrap.Bootstrap {
		start := bootstrap.Bootstrap{
			Roles: []string{Editor},
			Grants: []bootstrap.Grant{{
				Role: Editor, Entities: []string{Products}, Actions: []string{"read", "create", "update", "delete"},
			}},
		}
		// Without an address there is no first account, and nobody can sign in.
		if email := os.Getenv("CATALOG_ADMIN_EMAIL"); email != "" {
			start.Users = []bootstrap.User{{
				Email: email, Roles: []string{permission.RoleAdmin}, SecretRef: "CATALOG_ADMIN_PASSWORD",
			}}
		}
		return start
	})
}
