package entities

import (
	"github.com/metap-org/metap/pkg/metadata"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/reconciler"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

// What people draw for products. These records are written by package media only.
const (
	Pictures  = "pod.pictures"
	Designs   = "pod.designs"
	Revisions = "pod.revisions"
	Images    = "pod.images"
)

// Fields that connect these records.
const (
	ProductField  = "productId"
	RevisionField = "revisionId"
)

// Actions of pictures, designs and revisions.
const (
	ActionUpload   = "upload"
	ActionUploaded = "uploaded"
	ActionLinks    = "links"
	ActionRemove   = "remove"
	ActionSpace    = "space"
	ActionSave     = "save"
	ActionPublish  = "publish"
	ActionRender   = "render"
	ActionImages   = "images"
	ActionApprove  = "approve"
)

// States of a picture.
const (
	PictureUploading = "uploading"
	PictureChecking  = "checking"
	PictureReady     = "ready"
	PictureRejected  = "rejected"
)

// States of a revision. A product has at most one that is approved, and new orders print it.
const (
	RevisionMade     = "made"
	RevisionApproved = "approved"
	RevisionReplaced = "replaced"
)

func onEntity(name, label, requires, description string) metadata.EntityAction {
	return metadata.EntityAction{
		Name: name, Label: label, Scope: metadata.ActionScopeEntity, Requires: requires, Description: description,
	}
}

func onRecord(name, label, requires, description string) metadata.EntityAction {
	action := onEntity(name, label, requires, description)
	action.Scope = metadata.ActionScopeRecord
	return action
}

func count(name, label string) metadata.EntityField {
	return metadata.NewField(name, label, metadata.KindNumber)
}

// PictureEntity is an uploaded PNG. The file is in the storage.
func PictureEntity() metadata.EntityDefinition {
	return StoreRecord(metadata.EntityDefinition{
		Name:      Pictures,
		Label:     "Picture",
		TableName: reconciler.QualifiedTableNameIn(Pictures, Schema),
		Fields: []metadata.EntityField{
			required("name", "Name", 200).Sort().Search(),
			metadata.EnumField(Status, "Status",
				PictureUploading, PictureChecking, PictureReady, PictureRejected).Require().Index(),
			short("problem", "Why it was rejected", 500),
			metadata.NewField("drawn", "Drawn by the editor", metadata.KindBoolean).Require().Index(),
			// The revision that a drawn picture was made for. Without one it is deleted after a day.
			SameStoreRef(RevisionField, "Revision", Revisions, "title"),
			count("bytes", "Size of the file").Require(),
			count("width", "Width"),
			count("height", "Height"),
			count("previewWidth", "Width of the preview"),
			count("previewHeight", "Height of the preview"),
			// Of the copy that most prints use. Only large pictures have one.
			count("workWidth", "Width of the work copy"),
			short("sha256", "SHA-256", 64),
			// In the storage, until all parts have arrived.
			short("uploadId", "Upload", 1000),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Pictures",
			Fields:   []string{"name", StoreField, "width", "height", Status},
			Filters:  []string{StoreField, Status, "drawn"},
			MaxLimit: 100,
		}},
		Actions: []metadata.EntityAction{
			onEntity(ActionUpload, "Upload", permission.PolicyActionCreate,
				"Makes a picture, and links that take its PNG file of exactly the given size in parts."),
			onEntity(ActionLinks, "Links", permission.PolicyActionRead,
				"Links to the files of up to 100 pictures. They work for one hour."),
			onRecord(ActionUploaded, "Check", permission.PolicyActionUpdate,
				"Puts the parts of the file together and starts its check."),
			onRecord(ActionRemove, "Delete", permission.PolicyActionUpdate,
				"Deletes a picture and its files. Refused when a design or a revision has it."),
			onEntity(ActionSpace, "Space", permission.PolicyActionRead,
				"How many bytes the uploads of the workspace have, and how many they may have."),
		},
	})
}

// DesignEntity is what people work on for a product: layers for each print place. It changes, and a
// revision does not.
func DesignEntity() metadata.EntityDefinition {
	return StoreRecord(metadata.EntityDefinition{
		Name:      Designs,
		Label:     "Design",
		TableName: reconciler.QualifiedTableNameIn(Designs, Schema),
		Fields: []metadata.EntityField{
			SameStoreRef(ProductField, "Product", Products, ProductTitle).Require().Uniq(),
			required("templateId", "Product template", 36),
			metadata.NewField("document", "Layers", metadata.KindJSON).Require(),
			// The revision that was made of exactly this document.
			SameStoreRef(RevisionField, "Revision", Revisions, "title"),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Designs",
			Fields: []string{ProductField, StoreField}, Filters: []string{ProductField, StoreField},
			MaxLimit: 100,
		}},
		Actions: []metadata.EntityAction{
			onEntity(ActionSave, "Save", permission.PolicyActionCreate,
				"Saves the design of a product. The version must be that of the last save, or 0."),
			onRecord(ActionPublish, "Make a revision", permission.PolicyActionUpdate,
				"Makes a revision of the design. Sides with more than one plain picture need a drawn file."),
		},
	})
}

// RevisionEntity is what will be printed on a product. Only its status changes.
func RevisionEntity() metadata.EntityDefinition {
	return StoreRecord(metadata.EntityDefinition{
		Name:      Revisions,
		Label:     "Design revision",
		TableName: reconciler.QualifiedTableNameIn(Revisions, Schema),
		Fields: []metadata.EntityField{
			SameStoreRef(ProductField, "Product", Products, ProductTitle).Require().Index(),
			required("title", "Title", 200),
			required("templateId", "Product template", 36),
			metadata.NewField("placements", "Pictures by side", metadata.KindJSON).Require(),
			metadata.EnumField(Status, "Status", RevisionMade, RevisionApproved, RevisionReplaced).Require().Index(),
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Design revisions",
			Fields:   []string{"title", ProductField, StoreField, Status},
			Filters:  []string{ProductField, StoreField, Status},
			MaxLimit: 100,
		}},
		Audit: &metadata.EntityAuditConfig{Enabled: true},
		Actions: []metadata.EntityAction{
			onRecord(ActionRender, "Make images", permission.PolicyActionUpdate,
				"Asks for the photos in each color and the print files. Without views it adds one scene."),
			onRecord(ActionImages, "Images", permission.PolicyActionRead,
				"The images with their state and links, which work for one hour, and what an approval still needs."),
			onRecord(ActionApprove, "Approve", permission.PolicyActionUpdate,
				"New orders of the product print this revision."),
		},
	})
}

// ImageEntity is a photo of a product with its design, or a file for the printer.
func ImageEntity() metadata.EntityDefinition {
	return StoreRecord(metadata.EntityDefinition{
		Name:      Images,
		Label:     "Image",
		TableName: reconciler.QualifiedTableNameIn(Images, Schema),
		Fields: []metadata.EntityField{
			SameStoreRef(RevisionField, "Revision", Revisions, "title").Require().Index(),
			metadata.EnumField("kind", "Kind", design.KindMockup, design.KindPrint).Require(),
			short("side", "Side", 63),
			short("view", "View", 63),
			short("color", "Color", 64),
			required("hash", "Hash", 64).Index(),
			metadata.EnumField(Status, "Status", design.ImageQueued, design.ImageDone, design.ImageFailed).
				Require().Index(),
			short("problem", "Problem", 500),
		},
		UniqueConstraints: []metadata.EntityUniqueConstraint{
			{Fields: []string{RevisionField, "kind", "side", "view", "color"}},
		},
		ListViews: []metadata.EntityListView{{
			Name: "default", Label: "Images",
			Fields:   []string{RevisionField, "kind", "side", "view", "color", Status},
			Filters:  []string{RevisionField, StoreField, Status, "hash"},
			MaxLimit: MaxImages,
		}},
	})
}

// MaxImages is how many images metap gives in one page of a list.
const MaxImages = 200

func init() {
	metadata.SubmitEntity(PictureEntity)
	metadata.SubmitEntity(DesignEntity)
	metadata.SubmitEntity(RevisionEntity)
	metadata.SubmitEntity(ImageEntity)
}
