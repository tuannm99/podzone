package media

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

// maxPhotos is how many products one answer has the photos of.
const maxPhotos = 50

type photosInput struct {
	IDs []uuid.UUID `json:"ids"`
}

type photosOutput struct {
	Products []productPhotos `json:"products"`
}

type productPhotos struct {
	ID     uuid.UUID `json:"id"`
	Photos []photo   `json:"photos"`
}

type photo struct {
	Color string `json:"color"`
	View  string `json:"view"`
	URL   string `json:"url"`
}

// photos has the photos of the approved designs of products, with links for another shop: it copies the files
// some time after somebody gave it the list.
func (s *Service) photos(ctx context.Context, a *action.Ctx, in photosInput) (photosOutput, error) {
	out := photosOutput{Products: []productPhotos{}}
	if len(in.IDs) == 0 || len(in.IDs) > maxPhotos {
		return out, action.Invalid("ids", fmt.Sprintf("choose 1 to %d products", maxPhotos))
	}
	known, err := records.ByID[productData](ctx, a.Records, a.RC, entities.Products, in.IDs)
	if err != nil {
		return out, err
	}
	found, err := s.mockups(ctx, a.Records, a.RC, in.IDs, func(key string) (string, error) {
		return s.Files.DownloadURL(ctx, a.Tenant, key, "", shareLifetime)
	})
	if err != nil {
		return out, err
	}
	for _, id := range in.IDs {
		if _, ok := known[id]; !ok {
			return out, action.NotFound("there is no such product")
		}
		one := productPhotos{ID: id, Photos: []photo{}}
		for _, m := range found[id] {
			one.Photos = append(one.Photos, photo{Color: m.Color, View: m.View, URL: m.URL})
		}
		out.Products = append(out.Products, one)
	}
	return out, nil
}
