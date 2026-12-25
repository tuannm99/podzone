package media

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

// Mockup is a photo of a product with its approved design.
type Mockup struct {
	Color string `json:"color"`
	View  string `json:"view"`
	// The links work without an account. Those in the pages of a shop never change, see publicPhoto.
	URL string `json:"url"`
	// SmallURL is for lists. Photos from before there were small ones have a link to nothing.
	SmallURL string `json:"smallUrl"`
}

// Approved is an approved design of a product with its mockups, the newest first.
type Approved struct {
	TemplateID uuid.UUID `json:"templateId"`
	Photos     []struct {
		View  string `json:"view"`
		Color string `json:"color"`
		Hash  string `json:"hash"`
	} `json:"photos"`
}

// Public is the photos of a product for people without an account. Those that show the first side come first.
func (s *Service) Public(ctx context.Context, store uuid.UUID, designs []Approved) ([]Mockup, error) {
	out := []Mockup{}
	for _, approved := range designs {
		for _, one := range approved.Photos {
			image := imageData{StoreID: store, Kind: design.KindMockup, Hash: one.Hash}
			out = append(out, Mockup{
				Color: one.Color, View: one.View, URL: publicPhoto(image.key()), SmallURL: publicPhoto(image.smallKey()),
			})
		}
		if err := s.firstSideFirst(ctx, approved.TemplateID, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) firstSideFirst(ctx context.Context, templateID uuid.UUID, photos []Mockup) error {
	if len(photos) < 2 {
		return nil
	}
	template, err := s.Templates.Get(ctx, templateID)
	if err != nil {
		return err
	}
	slices.SortStableFunc(photos, func(a, b Mockup) int { return place(template, a.View) - place(template, b.View) })
	return nil
}

// mockups finds the photos of products, by product, in the order of Public. A product without an approved design has
// none.
func (s *Service) mockups(
	ctx context.Context, backend action.Backend, rc *permission.RequestContext, products []uuid.UUID,
	link func(key string) (string, error),
) (map[uuid.UUID][]Mockup, error) {
	out := map[uuid.UUID][]Mockup{}
	if len(products) == 0 {
		return out, nil
	}
	approved, err := records.Where[revisionData](ctx, backend, rc, entities.Revisions, fmt.Sprintf(
		"%s AND %s = %q", records.OneOf(entities.ProductField, products), entities.Status, entities.RevisionApproved))
	if err != nil || len(approved) == 0 {
		return out, err
	}
	ids, revisions := make([]uuid.UUID, 0, len(approved)), map[uuid.UUID]revisionData{}
	for _, revision := range approved {
		ids, revisions[revision.ID] = append(ids, revision.ID), revision.Data
	}
	images, err := records.Where[imageData](ctx, backend, rc, entities.Images, fmt.Sprintf(
		"%s AND kind = %q AND %s = %q", records.OneOf(entities.RevisionField, ids), design.KindMockup,
		entities.Status, design.ImageDone))
	if err != nil {
		return nil, err
	}
	for _, image := range images {
		product := revisions[image.Data.RevisionID].ProductID
		url, err := link(image.Data.key())
		if err != nil {
			return nil, err
		}
		small, err := link(image.Data.smallKey())
		if err != nil {
			return nil, err
		}
		out[product] = append(out[product], Mockup{
			Color: image.Data.Color, View: image.Data.View, URL: url, SmallURL: small,
		})
	}
	for _, revision := range revisions {
		if err := s.firstSideFirst(ctx, revision.TemplateID, out[revision.ProductID]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// place of a view: that of its side, and scenes after them.
func place(template design.Template, view string) int {
	for i, side := range template.Sides {
		if side.View == view {
			return i
		}
	}
	return len(template.Sides)
}
