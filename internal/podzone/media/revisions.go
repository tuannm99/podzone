package media

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

type renderInput struct {
	Colors []string `json:"colors"`
	// Views are photos besides those that are always made. Without any it adds one scene.
	Views []string `json:"views"`
}

type renderOutput struct {
	// Asked is how many images are made now. Those that exist stay.
	Asked int `json:"asked"`
}

// render asks for images. One that failed starts again.
func (s *Service) render(ctx context.Context, a *action.Ctx, data revisionData, in renderInput) (renderOutput, error) {
	template, err := s.Templates.Get(ctx, data.TemplateID)
	if err != nil {
		return renderOutput{}, asError("templateId", err)
	}
	used, err := printable(ctx, a.Records, a.RC, data.StoreID, picturesOf(data.Placements))
	if err != nil {
		return renderOutput{}, asError("placements", err)
	}
	wanted, err := template.Images(data.Placements, used, in.Colors, in.Views)
	if err != nil {
		return renderOutput{}, asError("colors", err)
	}
	var asked int
	err = a.Step(ctx, "ask for the images", func(ctx context.Context) error {
		// One request at a time in a store, or two could ask for the same image.
		return s.Locker.WithKeyLock(ctx, a.Tenant, imagesLock(data.StoreID), func(ctx context.Context) error {
			asked, err = s.askImages(ctx, a, data.StoreID, wanted)
			if err != nil {
				return err
			}
			return askLater(a, jobClean, data.StoreID, imageLifetime+time.Minute)
		})
	})
	return renderOutput{Asked: asked}, err
}

func imagesLock(store uuid.UUID) string { return "podzone:images:" + store.String() }

func (s *Service) askImages(ctx context.Context, a *action.Ctx, store uuid.UUID, wanted []design.Image) (int, error) {
	waiting, err := records.All[imageData](ctx, a.Records, a.RC, entities.Images, "",
		[2]string{entities.StoreField, store.String()}, [2]string{entities.Status, design.ImageQueued})
	if err != nil {
		return 0, err
	}
	have, err := imagesOf(ctx, a, a.ID)
	if err != nil {
		return 0, err
	}
	asked := 0
	for _, image := range wanted {
		index := slices.IndexFunc(have, func(one records.Stored[imageData]) bool {
			return one.Data.Kind == image.Kind && one.Data.Side == image.Side &&
				one.Data.View == image.View && one.Data.Color == image.Color
		})
		if index >= 0 && have[index].Data.Status != design.ImageFailed {
			continue
		}
		if asked++; len(waiting)+asked > maxWaiting {
			return 0, action.Conflict("rule_refused", fmt.Sprintf(
				"The store has %d images waiting. Try again when some of them are ready.", len(waiting),
			))
		}
		data := records.Object(imageData{
			StoreID: store, RevisionID: a.ID, Kind: image.Kind, Side: image.Side, View: image.View,
			Color: image.Color, Hash: image.Hash, Status: design.ImageQueued,
		})
		var id uuid.UUID
		if index >= 0 {
			id = have[index].ID
			_, err = a.Records.Update(ctx, entities.Images, id, have[index].Version, data, a.RC, nil)
		} else {
			var record action.Record
			record, err = a.Records.Create(ctx, entities.Images, data, a.RC, nil)
			id = record.ID
		}
		if err != nil {
			return 0, err
		}
		if err := ask(a, jobRender, id); err != nil {
			return 0, err
		}
	}
	return asked, nil
}

func imagesOf(ctx context.Context, a *action.Ctx, revision uuid.UUID) ([]records.Stored[imageData], error) {
	return records.All[imageData](ctx, a.Records, a.RC, entities.Images, "",
		[2]string{entities.RevisionField, revision.String()})
}

func picturesOf(placements []design.Placement) []string {
	ids := make([]string, 0, len(placements))
	for _, placement := range placements {
		ids = append(ids, placement.PictureID)
	}
	return ids
}

type imagesOutput struct {
	Images []imageLinks `json:"images"`
	// Problems are what an approval still needs, in English.
	Problems []string `json:"problems"`
	// Needs are the same for a page that has words of its own.
	Needs []need `json:"needs"`
}

type need struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

type imageLinks struct {
	ID      uuid.UUID `json:"id"`
	Kind    string    `json:"kind"`
	Side    string    `json:"side"`
	View    string    `json:"view"`
	Color   string    `json:"color"`
	Status  string    `json:"status"`
	Problem string    `json:"problem,omitempty"`
	// The links are empty until the image is done.
	URL         string `json:"url"`
	DownloadURL string `json:"downloadUrl"`
}

func (s *Service) images(ctx context.Context, a *action.Ctx, data revisionData, _ empty) (imagesOutput, error) {
	out := imagesOutput{Images: []imageLinks{}, Problems: []string{}, Needs: []need{}}
	have, err := imagesOf(ctx, a, a.ID)
	if err != nil {
		return out, err
	}
	problems, err := s.problems(ctx, a, data, have)
	if err != nil {
		return out, err
	}
	for _, problem := range problems {
		out.Problems = append(out.Problems, problem.Message)
		out.Needs = append(out.Needs, need{Code: problem.Code, Detail: problem.Detail})
	}
	for _, image := range have {
		d := image.Data
		links := imageLinks{
			ID: image.ID, Kind: d.Kind, Side: d.Side, View: d.View, Color: d.Color, Status: d.Status, Problem: d.Problem,
		}
		if d.Status == design.ImageDone {
			if links.URL, err = s.Files.DownloadURL(ctx, a.Tenant, d.key(), "", linkLifetime); err != nil {
				return out, err
			}
			links.DownloadURL, err = s.Files.DownloadURL(ctx, a.Tenant, d.key(), fileName(data.Title, d), linkLifetime)
			if err != nil {
				return out, err
			}
		}
		out.Images = append(out.Images, links)
	}
	return out, nil
}

func fileName(title string, d imageData) string {
	parts := slices.DeleteFunc([]string{title, d.Side, d.View, d.Color}, func(part string) bool { return part == "" })
	extension := ".jpg"
	if d.Kind == design.KindPrint {
		extension = " print.png"
	}
	return strings.Join(parts, " ") + extension
}

// problems say why the revision cannot be approved. It must fit the colors that the product is sold in.
func (s *Service) problems(
	ctx context.Context, a *action.Ctx, data revisionData, have []records.Stored[imageData],
) ([]design.Problem, error) {
	template, err := s.Templates.Get(ctx, data.TemplateID)
	if err != nil {
		return nil, asError("templateId", err)
	}
	variants, err := records.All[struct {
		Color string `json:"color"`
	}](ctx, a.Records, a.RC, entities.Variants, "",
		[2]string{entities.VariantProduct, data.ProductID.String()}, [2]string{entities.Status, entities.Active})
	if err != nil {
		return nil, err
	}
	var colors []string
	for _, variant := range variants {
		if variant.Data.Color != "" {
			colors = append(colors, variant.Data.Color)
		}
	}
	images := make([]design.Image, 0, len(have))
	for _, image := range have {
		images = append(images, image.Data.image())
	}
	return template.Problems(data.Placements, images, colors), nil
}

type approved struct {
	Status string `json:"status"`
}

// approve makes new orders print the revision. The one before it is replaced.
func (s *Service) approve(ctx context.Context, a *action.Ctx, data revisionData, _ empty) (approved, error) {
	if data.Status == entities.RevisionApproved {
		return approved{Status: data.Status}, nil
	}
	err := a.Step(ctx, "approve the revision", func(ctx context.Context) error {
		lock := "podzone:approve:" + data.ProductID.String()
		return s.Locker.WithKeyLock(ctx, a.Tenant, lock, func(ctx context.Context) error {
			// The clean-up takes this lock too, so the images cannot go meanwhile.
			return s.Locker.WithKeyLock(ctx, a.Tenant, imagesLock(data.StoreID), func(ctx context.Context) error {
				have, err := imagesOf(ctx, a, a.ID)
				if err != nil {
					return err
				}
				problems, err := s.problems(ctx, a, data, have)
				if err != nil {
					return err
				}
				if len(problems) > 0 {
					messages := make([]string, 0, len(problems))
					for _, problem := range problems {
						messages = append(messages, problem.Message)
					}
					return action.Conflict("rule_refused", strings.Join(messages, "; "))
				}
				return replace(ctx, a, data)
			})
		})
	})
	return approved{Status: entities.RevisionApproved}, err
}

func replace(ctx context.Context, a *action.Ctx, data revisionData) error {
	before, err := records.All[revisionData](ctx, a.Records, a.RC, entities.Revisions, "",
		[2]string{entities.ProductField, data.ProductID.String()},
		[2]string{entities.Status, entities.RevisionApproved})
	if err != nil {
		return err
	}
	for _, revision := range before {
		revision.Data.Status = entities.RevisionReplaced
		if _, err := a.Records.Update(
			ctx, a.Entity, revision.ID, revision.Version, records.Object(revision.Data), a.RC, nil,
		); err != nil {
			return err
		}
	}
	data.Status = entities.RevisionApproved
	_, err = a.Records.Update(ctx, a.Entity, a.ID, a.Current.Version, records.Object(data), a.RC, nil)
	return err
}
