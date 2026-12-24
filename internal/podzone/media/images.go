package media

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg" // Photos of a template may be JPEG.
	_ "image/png"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/permission"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/media/picture"
	"github.com/tuannm99/podzone/internal/podzone/media/render"
	"github.com/tuannm99/podzone/internal/podzone/media/templates"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

// smallSize is enough for a list on a sharp screen.
const smallSize = 600

// makeImage is the job of one image. An equal one of the store is used again.
func (s *Service) makeImage(ctx context.Context, rc *permission.RequestContext, id uuid.UUID) error {
	record, err := records.One[imageData](ctx, s.Records, rc, entities.Images, id)
	if err != nil || record.Data.Status != design.ImageQueued {
		return err
	}
	tenant := uuid.MustParse(rc.TenantID)
	if made, err := s.finish(ctx, rc, id, nil, nil); made || err != nil {
		return err
	}
	revision, err := records.One[revisionData](ctx, s.Records, rc, entities.Revisions, record.Data.RevisionID)
	if err != nil {
		return err
	}
	template, err := s.Templates.Get(ctx, revision.Data.TemplateID)
	if err != nil {
		return err
	}
	used, err := printable(ctx, s.Records, rc, revision.Data.StoreID, picturesOf(revision.Data.Placements))
	if err != nil {
		return err
	}
	work := drawing{
		files: s.Files, tenant: tenant, template: template, placements: revision.Data.Placements, pictures: used,
	}
	var encoded, small []byte
	if record.Data.Kind == design.KindPrint {
		encoded, err = work.print(ctx, record.Data.Side)
	} else {
		encoded, small, err = work.mockup(ctx, record.Data.View, record.Data.Color)
	}
	if err != nil {
		return err
	}
	_, err = s.finish(ctx, rc, id, encoded, small)
	return err
}

// finish marks the image as done when its file is there. It stores the file first if it is given. The lock
// keeps the clean-up from deleting a file that the image is about to use.
func (s *Service) finish(
	ctx context.Context, rc *permission.RequestContext, id uuid.UUID, file, small []byte,
) (bool, error) {
	record, err := records.One[imageData](ctx, s.Records, rc, entities.Images, id)
	if err != nil {
		return false, err
	}
	tenant, done := uuid.MustParse(rc.TenantID), false
	err = s.Locker.WithKeyLock(ctx, tenant, imagesLock(record.Data.StoreID), func(ctx context.Context) error {
		key := record.Data.key()
		if file != nil {
			contentType := jpegType
			if record.Data.Kind == design.KindPrint {
				contentType = pngType
			}
			// The small one goes first: who finds the large one can count on both.
			if small != nil {
				if err := s.Files.Put(ctx, tenant, record.Data.smallKey(), small, jpegType); err != nil {
					return err
				}
			}
			if err := s.Files.Put(ctx, tenant, key, file, contentType); err != nil {
				return err
			}
			done = true
		} else if done, err = s.Files.Exists(ctx, tenant, key); err != nil || !done {
			return err
		}
		record.Data.Status, record.Data.Problem = design.ImageDone, ""
		_, err := s.Records.Update(ctx, entities.Images, id, record.Version, records.Object(record.Data), rc, nil)
		return err
	})
	return done, err
}

func (s *Service) imageFailed(
	ctx context.Context, rc *permission.RequestContext, id uuid.UUID, reason string,
) error {
	record, err := records.One[imageData](ctx, s.Records, rc, entities.Images, id)
	if err != nil || record.Data.Status != design.ImageQueued {
		return err
	}
	record.Data.Status, record.Data.Problem = design.ImageFailed, reason
	_, err = s.Records.Update(ctx, entities.Images, id, record.Version, records.Object(record.Data), rc, nil)
	return err
}

// drawing makes the images of one revision.
type drawing struct {
	files      Files
	tenant     uuid.UUID
	template   design.Template
	placements []design.Placement
	pictures   map[string]design.Picture
	// decoded are the files so far. Places of a photo may share them.
	decoded map[string]image.Image
	art     map[artKey]render.Art
}

func (d *drawing) placement(side string) (design.Placement, bool) {
	for _, placement := range d.placements {
		if placement.Side == side {
			return placement, true
		}
	}
	return design.Placement{}, false
}

func (d *drawing) print(ctx context.Context, sideName string) ([]byte, error) {
	placement, placed := d.placement(sideName)
	side, known := d.template.Side(sideName)
	if !placed || !known {
		return nil, fmt.Errorf("revision or template has no side %q", sideName)
	}
	of := d.pictures[placement.PictureID]
	key := originalKey
	if of.WorkWidth > 0 && float64(of.WorkWidth) >= render.PrintWidth(placement, side) {
		key = workKey
	}
	art, err := d.picture(ctx, key, placement, side)
	if err != nil {
		return nil, err
	}
	return render.EncodePrintFile(render.Print(art, placement, side))
}

// mockup returns the photo, and a small one for lists.
func (d *drawing) mockup(ctx context.Context, viewName, colorName string) (photo, small []byte, err error) {
	color, known := d.template.Color(colorName)
	view, found := d.template.View(viewName)
	if !known || !found {
		return nil, nil, fmt.Errorf("template has no color %q or no view %q", colorName, viewName)
	}
	var input render.Input
	baseKey := view.Bases[color.Name]
	if baseKey == "" {
		baseKey = view.Base
		tint, err := render.ParseHex(color.Hex)
		if err != nil {
			return nil, nil, err
		}
		input.Tint = &tint
	}
	for key, target := range map[string]*image.Image{
		baseKey: &input.Base, view.Mask: &input.Mask, view.Shading: &input.Shading,
	} {
		if *target, err = d.layer(ctx, key); err != nil {
			return nil, nil, err
		}
	}
	for _, surface := range view.Surfaces {
		placement, placed := d.placement(surface.Side)
		if !placed {
			continue
		}
		side, known := d.template.Side(surface.Side)
		if !known {
			return nil, nil, fmt.Errorf("template has no side %q", surface.Side)
		}
		print := render.PrintInput{Side: side, Surface: surface, Placement: placement}
		if print.Mask, err = d.layer(ctx, surface.Mask); err != nil {
			return nil, nil, err
		}
		if print.Displacement, err = d.layer(ctx, surface.Displacement); err != nil {
			return nil, nil, err
		}
		of := d.pictures[placement.PictureID]
		key := originalKey
		if of.PreviewWidth == of.Width || float64(of.PreviewWidth) >= render.MockupWidth(placement, side, surface) {
			key = previewKey
		} else if of.WorkWidth > 0 {
			// No photo shows more than it has.
			key = workKey
		}
		if print.Picture, err = d.picture(ctx, key, placement, side); err != nil {
			return nil, nil, err
		}
		input.Prints = append(input.Prints, print)
	}
	result, err := render.Mockup(input)
	if err != nil {
		return nil, nil, err
	}
	if photo, err = render.EncodeJPEG(result); err != nil {
		return nil, nil, err
	}
	small, err = render.EncodeJPEG(picture.Shrink(result, smallSize))
	return photo, small, err
}

func (d *drawing) layer(ctx context.Context, key string) (image.Image, error) {
	if known, ok := d.decoded[key]; ok {
		return known, nil
	}
	data, found, err := d.files.Get(ctx, templates.Owner, key)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("the file %q is missing", key)
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}
	if d.decoded == nil {
		d.decoded = map[string]image.Image{}
	}
	d.decoded[key] = decoded
	return decoded, nil
}

// artKey is a file and what is needed of it.
type artKey struct {
	file      string
	placement design.Placement
}

// picture reads what a side shows of one of the files of a picture.
func (d *drawing) picture(
	ctx context.Context, keyOf func(uuid.UUID) string, placement design.Placement, side design.TemplateSide,
) (render.Art, error) {
	id, err := uuid.Parse(placement.PictureID)
	if err != nil {
		return render.Art{}, err
	}
	key := artKey{file: keyOf(id), placement: placement}
	if known, ok := d.art[key]; ok {
		return known, nil
	}
	file, _, found, err := d.files.Open(ctx, d.tenant, key.file)
	if err != nil {
		return render.Art{}, err
	}
	if !found {
		return render.Art{}, fmt.Errorf("the file %q is missing", key.file)
	}
	defer file.Close()
	part, size, err := picture.ReadPart(file, func(size image.Point) image.Rectangle {
		return render.PartOf(size, placement, side)
	})
	if err != nil {
		return render.Art{}, fmt.Errorf("%s: %w", key.file, err)
	}
	if d.art == nil {
		d.art = map[artKey]render.Art{}
	}
	d.art[key] = render.Art{Image: part, Size: size}
	return d.art[key], nil
}
