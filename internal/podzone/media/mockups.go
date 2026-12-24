package media

import (
	"context"
	"fmt"
	"slices"
	"time"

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
	// The links work without an account, for an hour in the pages of a shop.
	URL string `json:"url"`
	// SmallURL is for lists. Photos from before there were small ones have a link to nothing.
	SmallURL string `json:"smallUrl"`
}

// Mockups finds the photos of products, by product. Those that show the first side come first. A product
// without an approved design has none.
func (s *Service) Mockups(
	ctx context.Context, backend action.Backend, rc *permission.RequestContext, products []uuid.UUID,
) (map[uuid.UUID][]Mockup, error) {
	return s.mockups(ctx, backend, rc, products, linkLifetime)
}

func (s *Service) mockups(
	ctx context.Context, backend action.Backend, rc *permission.RequestContext, products []uuid.UUID,
	lifetime time.Duration,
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
	tenant := uuid.MustParse(rc.TenantID)
	for _, image := range images {
		product := revisions[image.Data.RevisionID].ProductID
		url, err := s.Files.DownloadURL(ctx, tenant, image.Data.key(), "", lifetime)
		if err != nil {
			return nil, err
		}
		small, err := s.Files.DownloadURL(ctx, tenant, image.Data.smallKey(), "", lifetime)
		if err != nil {
			return nil, err
		}
		out[product] = append(out[product], Mockup{
			Color: image.Data.Color, View: image.Data.View, URL: url, SmallURL: small,
		})
	}
	for _, revision := range revisions {
		template, err := s.Templates.Get(ctx, revision.TemplateID)
		if err != nil {
			return nil, err
		}
		slices.SortStableFunc(out[revision.ProductID], func(a, b Mockup) int {
			return place(template, a.View) - place(template, b.View)
		})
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
