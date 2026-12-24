package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/query"
	"github.com/metap-org/metap/pkg/storage"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/limits"
	"github.com/tuannm99/podzone/internal/podzone/media/picture"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

const (
	maxPictureBytes = 200 << 20
	// partBytes is small enough to send again on a bad line.
	partBytes     = 16 << 20
	maxNameLength = 200
	maxLinks      = 100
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
	// PartBytes is the size of each part but the last.
	PartBytes int64 `json:"partBytes"`
	// URLs take one PUT each, of the parts of the file in their order.
	URLs []string `json:"urls"`
}

func (s *Service) upload(ctx context.Context, a *action.Ctx, in uploadInput) (uploadOutput, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > maxNameLength {
		return uploadOutput{}, action.Invalid("name", fmt.Sprintf("must have 1 to %d characters", maxNameLength))
	}
	if in.Bytes <= 0 || in.Bytes > maxPictureBytes {
		return uploadOutput{}, action.Invalid("bytes", fmt.Sprintf("a file has at most %d MB", maxPictureBytes>>20))
	}
	data := pictureData{
		StoreID: in.StoreID, Name: name, Status: entities.PictureUploading, Bytes: in.Bytes, Drawn: in.Drawn,
	}
	var record action.Record
	add := func(ctx context.Context) (err error) {
		if err = s.hasRoom(ctx, a, in.Bytes); err != nil {
			return err
		}
		if record, err = a.Records.Create(ctx, entities.Pictures, records.Object(data), a.RC, nil); err != nil {
			return err
		}
		return askLater(a, jobExpire, record.ID, unusedPictureLifetime)
	}
	err := a.Step(ctx, "make the picture", func(ctx context.Context) error {
		// Many uploads at once must not all see the same room.
		return s.Locker.WithKeyLock(ctx, a.Tenant, "podzone:picture-room", add)
	})
	if err != nil {
		return uploadOutput{}, err
	}
	key := originalKey(record.ID)
	if data.UploadID, err = s.Files.StartParts(ctx, a.Tenant, key, pngType); err != nil {
		return uploadOutput{}, err
	}
	if _, err := a.Records.Update(
		ctx, entities.Pictures, record.ID, record.Version, records.Object(data), a.RC, nil,
	); err != nil {
		return uploadOutput{}, err
	}
	out := uploadOutput{ID: record.ID, PartBytes: partBytes}
	for from := int64(0); from < in.Bytes; from += partBytes {
		url, err := s.Files.PartURL(ctx, a.Tenant, key, storage.Part{
			UploadID: data.UploadID, Number: int32(len(out.URLs) + 1), Size: min(partBytes, in.Bytes-from),
			Lifetime: uploadLifetime,
		})
		if err != nil {
			return uploadOutput{}, err
		}
		out.URLs = append(out.URLs, url)
	}
	return out, nil
}

type spaceOutput struct {
	UsedBytes int64 `json:"usedBytes"`
	// MaxBytes is 0 without a limit.
	MaxBytes int64 `json:"maxBytes"`
}

func (s *Service) space(ctx context.Context, a *action.Ctx, _ empty) (spaceOutput, error) {
	used, err := s.usedBytes(ctx, a)
	return spaceOutput{UsedBytes: used, MaxBytes: s.mostGB(ctx, a) << 30}, err
}

func (s *Service) mostGB(ctx context.Context, a *action.Ctx) int64 {
	return limits.Of(ctx, s.Limits, a.Tenant, limits.PictureGB)
}

func (s *Service) hasRoom(ctx context.Context, a *action.Ctx, bytes int64) error {
	most := s.mostGB(ctx, a)
	if most <= 0 {
		return nil
	}
	used, err := s.usedBytes(ctx, a)
	if err == nil && used+bytes > most<<30 {
		err = action.Conflict("rule_refused", fmt.Sprintf(
			"The pictures of the workspace may have at most %d GB. Delete some that no design uses.", most,
		))
	}
	return err
}

// usedBytes counts all stores, also those that the person does not see.
func (s *Service) usedBytes(ctx context.Context, a *action.Ctx) (int64, error) {
	rows, err := s.Records.Aggregate(
		ctx, entities.Pictures, query.AggregateSpec{Metrics: []string{"sum:bytes"}}, worker(a.Tenant, a.RC.UserID),
	)
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	var sum struct {
		Bytes *float64 `json:"sum_bytes"`
	}
	if err := json.Unmarshal(rows[0], &sum); err != nil || sum.Bytes == nil {
		return 0, err
	}
	return int64(*sum.Bytes), nil
}

func picturesLock(store uuid.UUID) string { return "podzone:pictures:" + store.String() }

// remove deletes a picture that nothing needs. Its files follow in a job.
func (s *Service) remove(ctx context.Context, a *action.Ctx, data pictureData, _ empty) (empty, error) {
	// An unfinished one goes by itself.
	if data.Status == entities.PictureUploading || data.Status == entities.PictureChecking || data.Drawn {
		return empty{}, action.Conflict("rule_refused", "This picture cannot be deleted now.")
	}
	// Nobody may delete the record in another way.
	rc := worker(a.Tenant, a.RC.UserID)
	return empty{}, a.Step(ctx, "delete the picture", func(ctx context.Context) error {
		// Nobody saves a design meanwhile.
		return s.Locker.WithKeyLock(ctx, a.Tenant, picturesLock(data.StoreID), func(ctx context.Context) error {
			for _, one := range []struct{ entity, field, problem string }{
				{entities.Designs, "document", "A design uses this picture. Remove its layer first."},
				{entities.Revisions, "placements", "A mockup was made with this picture, so it has to stay."},
			} {
				has := fmt.Sprintf("%s = %q AND %s ~ %q", entities.StoreField, data.StoreID, one.field, a.ID)
				page, err := s.Records.List(ctx, one.entity, query.ListInput{Limit: 1, JQL: &has}, rc)
				if err != nil {
					return err
				}
				if len(page.Data) > 0 {
					return action.Conflict("rule_refused", one.problem)
				}
			}
			// Who may change the picture may do this, so change it as that person first.
			record, err := a.Records.Update(
				ctx, a.Entity, a.ID, a.Current.Version, records.Object(data), a.RC, nil,
			)
			if err != nil {
				return err
			}
			if _, err := s.Records.Delete(ctx, a.Entity, a.ID, record.Version, rc, nil); err != nil {
				return err
			}
			return ask(a, jobExpire, a.ID)
		})
	})
}

// uploaded starts the check. A repeated call changes nothing.
func (s *Service) uploaded(ctx context.Context, a *action.Ctx, data pictureData, _ empty) (empty, error) {
	if data.Status != entities.PictureUploading {
		return empty{}, nil
	}
	key := originalKey(a.ID)
	err := s.Files.FinishParts(ctx, a.Tenant, key, data.UploadID, data.Bytes)
	arrived := err == nil
	switch {
	case errors.Is(err, storage.ErrNoUpload):
		// An earlier call may have finished it, and failed after that.
		if arrived, err = s.Files.Exists(ctx, a.Tenant, key); err != nil {
			return empty{}, err
		}
	case errors.Is(err, storage.ErrPartsMissing):
	case err != nil:
		return empty{}, err
	}
	if !arrived {
		return empty{}, action.Conflict("rule_refused", "The file has not been uploaded.")
	}
	return empty{}, a.Step(ctx, "start the check", func(ctx context.Context) error {
		data.Status, data.UploadID = entities.PictureChecking, ""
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
	// The work copy has fewer pixels than the original. Without one there is no link.
	WorkURL   string `json:"workUrl"`
	WorkWidth int    `json:"workWidth"`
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
			if links.WorkWidth = data.WorkWidth; data.WorkWidth > 0 {
				if links.WorkURL, err = s.Files.DownloadURL(ctx, a.Tenant, workKey(key), "", linkLifetime); err != nil {
					return out, err
				}
			}
		}
		out.Pictures = append(out.Pictures, links)
	}
	return out, nil
}

// check is a job. It makes the copies while it reads the file.
func (s *Service) check(ctx context.Context, rc *permission.RequestContext, id uuid.UUID) error {
	record, err := records.One[pictureData](ctx, s.Records, rc, entities.Pictures, id)
	if err != nil || record.Data.Status != entities.PictureChecking {
		return err
	}
	tenant := uuid.MustParse(rc.TenantID)
	file, _, found, err := s.Files.Open(ctx, tenant, originalKey(id))
	if err != nil {
		return err
	}
	if !found {
		return s.checkFailed(ctx, rc, id, "the file has not been uploaded")
	}
	defer file.Close()
	data := record.Data
	preview, err := s.readPicture(ctx, tenant, id, file, &data)
	var invalid *design.InvalidError
	if errors.As(err, &invalid) {
		return s.checkFailed(ctx, rc, id, invalid.Message)
	}
	if err != nil {
		return err
	}
	if err := s.Files.Put(ctx, tenant, previewKey(id), preview.PNG, pngType); err != nil {
		return err
	}
	data.Status = entities.PictureReady
	data.PreviewWidth, data.PreviewHeight = preview.Size.X, preview.Size.Y
	_, err = s.Records.Update(ctx, entities.Pictures, id, record.Version, records.Object(data), rc, nil)
	return err
}

// readPicture reads a file once: for its checksum, for its size, and for the copies. It stores the work copy.
func (s *Service) readPicture(
	ctx context.Context, tenant, id uuid.UUID, file io.Reader, data *pictureData,
) (picture.Preview, error) {
	sum := sha256.New()
	file = io.TeeReader(file, sum)
	reader, err := picture.NewReader(file)
	if err != nil {
		return picture.Preview{}, err
	}
	data.Width, data.Height, data.WorkWidth = reader.Size.X, reader.Size.Y, 0
	var preview picture.Preview
	if work, ok := picture.WorkSize(reader.Size); ok {
		data.WorkWidth = work.X
		from, to := io.Pipe()
		stored := make(chan error, 1)
		go func() {
			err := s.Files.PutStream(ctx, tenant, workKey(id), from, pngType)
			// So that the check does not wait for a storage that has given up.
			from.CloseWithError(err)
			stored <- err
		}()
		preview, err = reader.Check(to)
		to.CloseWithError(err)
		// When the storage failed, the check has the same error.
		if failed := <-stored; err == nil {
			err = failed
		}
	} else {
		preview, err = reader.Check(nil)
	}
	if err != nil {
		return picture.Preview{}, err
	}
	// What may be behind the picture.
	if _, err := io.Copy(io.Discard, file); err != nil {
		return picture.Preview{}, err
	}
	data.SHA256 = hex.EncodeToString(sum.Sum(nil))
	return preview, nil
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
