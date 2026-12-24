package media

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

type saveInput struct {
	ProductID  uuid.UUID       `json:"productId"`
	TemplateID uuid.UUID       `json:"templateId"`
	Document   json.RawMessage `json:"document"`
	// Version is that of the design that was changed, 0 for the first one of a product.
	Version int32 `json:"version"`
}

type saved struct {
	ID      uuid.UUID `json:"id"`
	Version int32     `json:"version"`
}

func changedElsewhere() error {
	return action.Conflict("version_conflict", "The design was changed in another window.")
}

func (s *Service) save(ctx context.Context, a *action.Ctx, in saveInput) (saved, error) {
	document, err := design.ParseDocument(string(in.Document))
	if err != nil {
		return saved{}, asError("document", err)
	}
	if _, err := s.Templates.Get(ctx, in.TemplateID); err != nil {
		return saved{}, asError("templateId", err)
	}
	products, err := records.ByID[productData](ctx, a.Records, a.RC, entities.Products, []uuid.UUID{in.ProductID})
	if err != nil {
		return saved{}, err
	}
	product, ok := products[in.ProductID]
	if !ok {
		return saved{}, action.Invalid("productId", "is not a product of this store")
	}
	used, err := printable(ctx, a.Records, a.RC, product.StoreID, document.PictureIDs())
	if err != nil {
		return saved{}, asError("document", err)
	}
	for _, picture := range used {
		if picture.Drawn {
			return saved{}, action.Invalid("document", "a layer cannot use a file that was drawn for printing")
		}
	}
	found, err := records.All[json.RawMessage](ctx, a.Records, a.RC, entities.Designs, "",
		[2]string{entities.ProductField, in.ProductID.String()})
	if err != nil {
		return saved{}, err
	}
	data := records.Object(designData{
		StoreID: product.StoreID, ProductID: in.ProductID, TemplateID: in.TemplateID, Document: in.Document,
	})
	var record action.Record
	write := func(ctx context.Context) error {
		// Somebody may have deleted a picture since.
		if _, err := printable(ctx, a.Records, a.RC, product.StoreID, document.PictureIDs()); err != nil {
			return asError("document", err)
		}
		switch {
		case len(found) == 0 && in.Version == 0:
			// Two first saves at once: the unique key of the product refuses the second.
			record, err = a.Records.Create(ctx, entities.Designs, data, a.RC, nil)
		case len(found) == 1 && in.Version == found[0].Version:
			record, err = a.Records.Update(ctx, entities.Designs, found[0].ID, in.Version, data, a.RC, nil)
		default:
			err = changedElsewhere()
		}
		return err
	}
	err = a.Step(ctx, "keep the design", func(ctx context.Context) error {
		return s.Locker.WithKeyLock(ctx, a.Tenant, picturesLock(product.StoreID), write)
	})
	return saved{ID: record.ID, Version: record.Version}, err
}

type productData struct {
	StoreID uuid.UUID `json:"storeId"`
	Title   string    `json:"title"`
}

type publishInput struct {
	Version int32 `json:"version"`
	// Drawn are the pictures that the editor drew, by side.
	Drawn map[string]string `json:"drawn"`
}

type published struct {
	RevisionID uuid.UUID `json:"revisionId"`
	// Version is the new one of the design.
	Version int32 `json:"version"`
}

func (s *Service) publish(ctx context.Context, a *action.Ctx, data designData, in publishInput) (published, error) {
	if in.Version != a.Current.Version {
		return published{}, changedElsewhere()
	}
	document, err := design.ParseDocument(string(data.Document))
	if err != nil {
		return published{}, asError("document", err)
	}
	template, err := s.Templates.Get(ctx, data.TemplateID)
	if err != nil {
		return published{}, asError("templateId", err)
	}
	drawnIDs := slices.Collect(maps.Values(in.Drawn))
	used, err := printable(ctx, a.Records, a.RC, data.StoreID, slices.Concat(document.PictureIDs(), drawnIDs))
	if err != nil {
		return published{}, asError("document", err)
	}
	placements, err := document.Placements(template, used, in.Drawn)
	if err != nil {
		return published{}, asError("document", err)
	}
	if err := design.CheckPlacements(template, placements, used); err != nil {
		return published{}, asError("document", err)
	}
	product, err := records.One[productData](ctx, a.Records, a.RC, entities.Products, data.ProductID)
	if err != nil {
		return published{}, err
	}

	var out published
	err = a.Step(ctx, "make the revision", func(ctx context.Context) error {
		revision, err := a.Records.Create(ctx, entities.Revisions, records.Object(revisionData{
			StoreID: data.StoreID, ProductID: data.ProductID, Title: product.Data.Title, TemplateID: data.TemplateID,
			Placements: placements, Status: entities.RevisionMade,
		}), a.RC, nil)
		if err != nil {
			return err
		}
		data.RevisionID = &revision.ID
		changed, err := a.Records.Update(ctx, a.Entity, a.ID, in.Version, records.Object(data), a.RC, nil)
		if err != nil {
			return err
		}
		out = published{RevisionID: revision.ID, Version: changed.Version}
		for _, placement := range placements {
			if used[placement.PictureID].Drawn {
				if err := keep(ctx, a, placement.PictureID, revision.ID); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return out, err
}

// keep ties a drawn picture to its revision, so that it is not cleaned up.
func keep(ctx context.Context, a *action.Ctx, pictureID string, revision uuid.UUID) error {
	id, err := uuid.Parse(pictureID)
	if err != nil {
		return err
	}
	picture, err := records.One[pictureData](ctx, a.Records, a.RC, entities.Pictures, id)
	if err != nil {
		return err
	}
	if picture.Data.RevisionID != nil {
		return nil
	}
	picture.Data.RevisionID = &revision
	if _, err := a.Records.Update(
		ctx, entities.Pictures, id, picture.Version, records.Object(picture.Data), a.RC, nil,
	); err != nil {
		return fmt.Errorf("keeping a drawn picture: %w", err)
	}
	return nil
}
