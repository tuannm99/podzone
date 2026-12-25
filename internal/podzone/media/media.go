// Package media is what people do with pictures and designs: upload, draw, make a revision, make its images
// and approve it. Slow work runs as jobs. The rules are in package design. The entities are behind
// guard.ActionsOnly, so nothing else writes them.
package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/storage"

	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/limits"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

const (
	// linkLifetime is that of links to files of a store.
	linkLifetime = time.Hour
	// uploadLifetime is long, because a large file takes a while on a slow line.
	uploadLifetime = 6 * time.Hour
	// shareLifetime is that of links in files for others: partners and other shops. S3 allows no more.
	shareLifetime = 7 * 24 * time.Hour
	pngType       = "image/png"
	jpegType      = "image/jpeg"
	// maxWaiting is how many images of a store may wait.
	maxWaiting = 200
)

// Files is the storage of pictures and images.
type Files interface {
	storage.ObjectStore
	storage.Linker
	storage.Streamer
	storage.PartsLinker
}

// Locker lets one caller at a time change what a key names, see ordering.Locker.
type Locker interface {
	WithKeyLock(ctx context.Context, tenant uuid.UUID, key string, fn func(ctx context.Context) error) error
}

// Service holds what the actions and jobs need.
type Service struct {
	Files     Files
	Templates *blanks.Reader
	Locker    Locker
	Limits    limits.Source
	// Records is behind no guard and asks no role, for the jobs.
	Records action.Backend
}

// Register adds the actions. deps.Records must check permissions, and be behind no guard.
func (s *Service) Register(registry *action.Registry, deps action.Deps) error {
	for _, a := range []action.Action{
		action.OnEntity(entities.Products, entities.ActionPhotos, s.photos),
		action.OnEntity(entities.Pictures, entities.ActionUpload, s.upload),
		action.OnEntity(entities.Pictures, entities.ActionLinks, s.links),
		action.OnRecord(entities.Pictures, entities.ActionUploaded, s.uploaded),
		action.OnRecord(entities.Pictures, entities.ActionRemove, s.remove),
		action.OnEntity(entities.Pictures, entities.ActionSpace, s.space),
		action.OnEntity(entities.Designs, entities.ActionSave, s.save),
		action.OnRecord(entities.Designs, entities.ActionPublish, s.publish),
		action.OnRecord(entities.Revisions, entities.ActionRender, s.render),
		action.OnRecord(entities.Revisions, entities.ActionImages, s.images),
		action.OnRecord(entities.Revisions, entities.ActionApprove, s.approve),
	} {
		if err := a.Register(registry, deps); err != nil {
			return err
		}
	}
	return nil
}

// Kinds of jobs.
const (
	jobCheck  = "picture.check"
	jobRender = "image.render"
	jobClean  = "store.clean"
	jobExpire = "picture.expire"
)

// job is what all jobs carry. ID is the record that the job is about.
type job struct {
	ID uuid.UUID `json:"id"`
	// By is the person who asked, for the audit trail.
	By string `json:"by"`
}

// Jobs are the handlers for metap.
func (s *Service) Jobs() map[string]queue.Handler {
	run := func(work func(ctx context.Context, rc *permission.RequestContext, id uuid.UUID) error) func(
		context.Context, queue.Job,
	) error {
		return func(ctx context.Context, asked queue.Job) error {
			var in job
			if err := asked.Decode(&in); err != nil {
				return err
			}
			// The storage and the database come back, and nobody should have to ask again then.
			return queue.WaitIfAway(work(ctx, worker(asked.Tenant, in.By), in.ID))
		}
	}
	failed := func(note func(context.Context, *permission.RequestContext, uuid.UUID, string) error) func(
		context.Context, queue.Job, error,
	) error {
		return func(ctx context.Context, asked queue.Job, cause error) error {
			return run(func(ctx context.Context, rc *permission.RequestContext, id uuid.UUID) error {
				return note(ctx, rc, id, problem(cause))
			})(ctx, asked)
		}
	}
	return map[string]queue.Handler{
		jobCheck:  {Run: run(s.check), Failed: failed(s.checkFailed)},
		jobRender: {Run: run(s.makeImage), Failed: failed(s.imageFailed)},
		jobClean:  {Run: run(s.cleanImages)},
		jobExpire: {Run: run(s.expire)},
	}
}

// worker is who a job works as.
func worker(tenant uuid.UUID, by string) *permission.RequestContext {
	return &permission.RequestContext{
		TenantID: tenant.String(), UserID: by, Roles: []string{"admin"}, HasRoles: true,
	}
}

// problem is what a merchant sees. The log has the cause.
func problem(cause error) string {
	var invalid *design.InvalidError
	if errors.As(cause, &invalid) {
		return invalid.Message
	}
	return "an internal error occurred"
}

func ask(a *action.Ctx, kind string, id uuid.UUID) error {
	event, err := queue.Event(a.Tenant, kind, id, job{ID: id, By: a.RC.UserID})
	if err != nil {
		return err
	}
	return a.Emit(event)
}

func askLater(a *action.Ctx, kind string, id uuid.UUID, after time.Duration) error {
	event, err := queue.EventAt(a.Tenant, kind, id, job{ID: id, By: a.RC.UserID}, time.Now().Add(after))
	if err != nil {
		return err
	}
	return a.Emit(event)
}

// asError gives a broken rule the answer that a client understands. field is the input that broke it.
func asError(field string, err error) error {
	var invalid *design.InvalidError
	var refused *design.RefusedError
	switch {
	case errors.As(err, &invalid):
		return action.Invalid(field, invalid.Message)
	case errors.As(err, &refused):
		return action.Conflict("rule_refused", refused.Message)
	case errors.Is(err, blanks.ErrNotFound):
		return action.Invalid("templateId", "the product template does not exist")
	default:
		return err
	}
}

type empty struct{}

type pictureData struct {
	StoreID       uuid.UUID  `json:"storeId"`
	Name          string     `json:"name"`
	Status        string     `json:"status"`
	Problem       string     `json:"problem"`
	Drawn         bool       `json:"drawn"`
	RevisionID    *uuid.UUID `json:"revisionId"`
	Bytes         int64      `json:"bytes"`
	Width         int        `json:"width"`
	Height        int        `json:"height"`
	PreviewWidth  int        `json:"previewWidth"`
	PreviewHeight int        `json:"previewHeight"`
	WorkWidth     int        `json:"workWidth"`
	SHA256        string     `json:"sha256"`
	UploadID      string     `json:"uploadId"`
}

func (d pictureData) picture() design.Picture {
	return design.Picture{
		Width: d.Width, Height: d.Height, SHA256: d.SHA256, PreviewWidth: d.PreviewWidth, WorkWidth: d.WorkWidth,
		Drawn: d.Drawn,
	}
}

type designData struct {
	StoreID    uuid.UUID       `json:"storeId"`
	ProductID  uuid.UUID       `json:"productId"`
	TemplateID uuid.UUID       `json:"templateId"`
	Document   json.RawMessage `json:"document"`
	RevisionID *uuid.UUID      `json:"revisionId"`
}

type revisionData struct {
	StoreID    uuid.UUID          `json:"storeId"`
	ProductID  uuid.UUID          `json:"productId"`
	Title      string             `json:"title"`
	TemplateID uuid.UUID          `json:"templateId"`
	Placements []design.Placement `json:"placements"`
	Status     string             `json:"status"`
}

type imageData struct {
	StoreID    uuid.UUID `json:"storeId"`
	RevisionID uuid.UUID `json:"revisionId"`
	Kind       string    `json:"kind"`
	Side       string    `json:"side"`
	View       string    `json:"view"`
	Color      string    `json:"color"`
	Hash       string    `json:"hash"`
	Status     string    `json:"status"`
	Problem    string    `json:"problem"`
}

func (d imageData) image() design.Image {
	return design.Image{Kind: d.Kind, Side: d.Side, View: d.View, Color: d.Color, Hash: d.Hash, Status: d.Status}
}

// key is shared by equal images of a store.
func (d imageData) key() string { return imageKey(d.StoreID, d.Kind, d.Hash) }

// smallKey is a photo for lists. A print file has none.
func (d imageData) smallKey() string {
	if d.Kind == design.KindPrint {
		return ""
	}
	return fmt.Sprintf("%s%s/%s-small.jpg", imagesFolder, d.StoreID, d.Hash)
}

func imageKey(store uuid.UUID, kind, hash string) string {
	extension := ".jpg"
	if kind == design.KindPrint {
		extension = ".png"
	}
	return fmt.Sprintf("%s%s/%s%s", imagesFolder, store, hash, extension)
}

// originalKey is the file that somebody uploaded. It never changes, because an upload ends once.
func originalKey(id uuid.UUID) string { return "pictures/" + id.String() + "/original.png" }

// workKey is a copy with fewer pixels, enough for nearly every print. Only large pictures have it.
func workKey(id uuid.UUID) string    { return "pictures/" + id.String() + "/work.png" }
func previewKey(id uuid.UUID) string { return "pictures/" + id.String() + "/preview.png" }

// pictures returns those that exist, by id. The ids come from a browser.
func pictures(
	ctx context.Context, backend action.Backend, rc *permission.RequestContext, ids []string,
) (map[string]pictureData, error) {
	parsed := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if one, err := uuid.Parse(id); err == nil {
			parsed = append(parsed, one)
		}
	}
	if len(parsed) == 0 {
		return nil, nil
	}
	found, err := records.ByID[pictureData](ctx, backend, rc, entities.Pictures, parsed)
	if err != nil {
		return nil, err
	}
	out := make(map[string]pictureData, len(found))
	for id, picture := range found {
		out[id.String()] = picture
	}
	return out, nil
}
