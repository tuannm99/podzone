package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/storage"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/media/picture"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

const (
	maxPictureBytes = 50 << 20
	maxNameLength   = 200
	maxLinks        = 100
)

type uploadInput struct {
	StoreID uuid.UUID `json:"storeId"`
	Name    string    `json:"name"`
	Bytes   int64     `json:"bytes"`
	// Drawn files come from the editor and hold all layers of a side.
	Drawn bool `json:"drawn"`
}

type uploadOutput struct {
	ID uuid.UUID `json:"id"`
	// URL takes one PUT of the file, with the Content-Type image/png.
	URL string `json:"url"`
}

func (s *Service) upload(ctx context.Context, a *action.Ctx, in uploadInput) (uploadOutput, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > maxNameLength {
		return uploadOutput{}, action.Invalid("name", fmt.Sprintf("must have 1 to %d characters", maxNameLength))
	}
	if in.Bytes <= 0 || in.Bytes > maxPictureBytes {
		return uploadOutput{}, action.Invalid("bytes", fmt.Sprintf("a file has at most %d MB", maxPictureBytes>>20))
	}
	record, err := a.Records.Create(ctx, entities.Pictures, records.Object(pictureData{
		StoreID: in.StoreID, Name: name, Status: entities.PictureUploading, Bytes: in.Bytes, Drawn: in.Drawn,
	}), a.RC, nil)
	if err != nil {
		return uploadOutput{}, err
	}
	url, err := s.Files.UploadURL(ctx, a.Tenant, uploadKey(record.ID), storage.Upload{
		Size: in.Bytes, ContentType: pngType, Lifetime: uploadLifetime,
	})
	return uploadOutput{ID: record.ID, URL: url}, err
}

// uploaded starts the check. A repeated call changes nothing.
func (s *Service) uploaded(ctx context.Context, a *action.Ctx, data pictureData, _ empty) (empty, error) {
	if data.Status != entities.PictureUploading {
		return empty{}, nil
	}
	arrived, err := s.Files.Exists(ctx, a.Tenant, uploadKey(a.ID))
	if err != nil {
		return empty{}, err
	}
	if !arrived {
		return empty{}, action.Conflict("rule_refused", "The file has not been uploaded.")
	}
	return empty{}, a.Step(ctx, "start the check", func(ctx context.Context) error {
		data.Status = entities.PictureChecking
		if _, err := a.Records.Update(
			ctx, a.Entity, a.ID, a.Current.Version, records.Object(data), a.RC, nil,
		); err != nil {
			return err
		}
		return ask(a, jobCheck, a.ID)
	})
}

type linksInput struct {
	IDs []string `json:"ids"`
}

type linksOutput struct {
	Pictures []pictureLinks `json:"pictures"`
}

type pictureLinks struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Problem string `json:"problem,omitempty"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	// The links are empty until the picture is ready.
	PreviewURL  string `json:"previewUrl"`
	OriginalURL string `json:"originalUrl"`
}

// links leaves out pictures that do not exist.
func (s *Service) links(ctx context.Context, a *action.Ctx, in linksInput) (linksOutput, error) {
	out := linksOutput{Pictures: []pictureLinks{}}
	if len(in.IDs) > maxLinks {
		return out, action.Invalid("ids", fmt.Sprintf("takes at most %d", maxLinks))
	}
	found, err := pictures(ctx, a.Records, a.RC, in.IDs)
	if err != nil {
		return out, err
	}
	for _, id := range in.IDs {
		data, ok := found[id]
		if !ok {
			continue
		}
		links := pictureLinks{
			ID: id, Name: data.Name, Status: data.Status, Problem: data.Problem, Width: data.Width, Height: data.Height,
		}
		if data.Status == entities.PictureReady {
			key := uuid.MustParse(id)
			if links.PreviewURL, err = s.Files.DownloadURL(ctx, a.Tenant, previewKey(key), "", linkLifetime); err != nil {
				return out, err
			}
			links.OriginalURL, err = s.Files.DownloadURL(
				ctx,
				a.Tenant,
				originalKey(key),
				data.Name+".png",
				linkLifetime,
			)
			if err != nil {
				return out, err
			}
		}
		out.Pictures = append(out.Pictures, links)
	}
	return out, nil
}

// check is a job. It keeps the checked file apart from the upload, which can still change.
func (s *Service) check(ctx context.Context, rc *permission.RequestContext, id uuid.UUID) error {
	record, err := records.One[pictureData](ctx, s.Records, rc, entities.Pictures, id)
	if err != nil || record.Data.Status != entities.PictureChecking {
		return err
	}
	tenant := uuid.MustParse(rc.TenantID)
	file, found, err := s.Files.Get(ctx, tenant, uploadKey(id))
	if err != nil {
		return err
	}
	if !found {
		return s.checkFailed(ctx, rc, id, "the file has not been uploaded")
	}
	size, preview, err := picture.Check(file)
	var invalid *design.InvalidError
	if errors.As(err, &invalid) {
		return s.checkFailed(ctx, rc, id, invalid.Message)
	}
	if err != nil {
		return err
	}
	if err := s.Files.Put(ctx, tenant, originalKey(id), file, pngType); err != nil {
		return err
	}
	if err := s.Files.Put(ctx, tenant, previewKey(id), preview.PNG, pngType); err != nil {
		return err
	}
	sum := sha256.Sum256(file)
	data := record.Data
	data.Status, data.SHA256 = entities.PictureReady, hex.EncodeToString(sum[:])
	data.Width, data.Height = size.X, size.Y
	data.PreviewWidth, data.PreviewHeight = preview.Size.X, preview.Size.Y
	if _, err := s.Records.Update(
		ctx, entities.Pictures, id, record.Version, records.Object(data), rc, nil,
	); err != nil {
		return err
	}
	return s.Files.Delete(ctx, tenant, uploadKey(id))
}

func (s *Service) checkFailed(
	ctx context.Context, rc *permission.RequestContext, id uuid.UUID, reason string,
) error {
	record, err := records.One[pictureData](ctx, s.Records, rc, entities.Pictures, id)
	if err != nil || record.Data.Status != entities.PictureChecking {
		return err
	}
	record.Data.Status, record.Data.Problem = entities.PictureRejected, reason
	_, err = s.Records.Update(ctx, entities.Pictures, id, record.Version, records.Object(record.Data), rc, nil)
	return err
}

// printable are pictures of a store that can be printed. It refuses ids of any other.
func printable(
	ctx context.Context, backend action.Backend, rc *permission.RequestContext, store uuid.UUID, ids []string,
) (map[string]design.Picture, error) {
	found, err := pictures(ctx, backend, rc, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]design.Picture, len(ids))
	for _, id := range ids {
		data, ok := found[id]
		if !ok || data.StoreID != store || data.Status != entities.PictureReady {
			return nil, &design.InvalidError{
				Message: "a picture of the design does not exist any more; remove its layer",
			}
		}
		out[id] = data.picture()
	}
	return out, nil
}
