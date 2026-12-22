package domain

import (
	"context"
	"image"
	"io"
	"time"

	"github.com/tuannm99/podzone/pkg/collection"
)

type TemplateRepository interface {
	// SaveTemplate stores a new version, unless the latest one has the same content.
	SaveTemplate(ctx context.Context, template Template) (saved *Template, created bool, err error)
	ListLatestTemplates(ctx context.Context) ([]Template, error)
	GetTemplate(ctx context.Context, id string) (*Template, error)
}

type DesignRepository interface {
	CreateDesign(ctx context.Context, design Design) error
	GetDesign(ctx context.Context, scope Scope, id string) (*Design, error)
	// ListReadyDesigns leaves out uploads and rejected files.
	ListReadyDesigns(ctx context.Context, scope Scope, query collection.Query) (collection.Page[Design], error)
	// StartCheck queues the job once; later calls change nothing.
	StartCheck(ctx context.Context, job Job, maxWaiting int) error
	FinishCheck(ctx context.Context, job Job, design Design) error
}

type RevisionRepository interface {
	CreateRevision(ctx context.Context, revision Revision) error
	GetRevision(ctx context.Context, scope Scope, id string) (*Revision, error)
	ListRevisions(
		ctx context.Context,
		scope Scope,
		productID string,
		query collection.Query,
	) (collection.Page[Revision], error)
	// KeepRevision protects the images of the revision from the cleanup. It returns
	// ErrNotFound when fewer images than expected are left.
	KeepRevision(ctx context.Context, scope Scope, id string, images int) error
}

type JobRepository interface {
	// QueueRenders links the images to the revision. An image that exists is reused,
	// and one that failed starts again.
	QueueRenders(ctx context.Context, revision Revision, jobs []Job, maxWaiting int) error
	// RendersOf returns the images of each revision.
	RendersOf(ctx context.Context, revisionIDs []string) (map[string][]Job, error)
	// ClaimJob returns nil when no job waits. Workspaces take turns.
	ClaimJob(ctx context.Context, lease time.Duration) (*Job, error)
	// The following return ErrLeaseLost if another worker has the job by now.
	RenewLease(ctx context.Context, job Job, lease time.Duration) error
	FinishRender(ctx context.Context, job Job) error
	// FailJob queues the job again until it has had MaxJobAttempts. A design whose
	// check fails for good is rejected.
	FailJob(ctx context.Context, job Job, reason string, retry bool) error
}

// CleanupRepository removes rows with the stored objects that belong to them. The
// objects go first: when that fails the rows stay, and the next cleanup tries again.
type CleanupRepository interface {
	// RemoveUploads covers uploaded files that are no longer needed, and the designs
	// that never became ready.
	RemoveUploads(ctx context.Context, before time.Time, remove RemoveObjects) (removed int, err error)
	// RemoveRenders covers images that no kept revision uses.
	RemoveRenders(ctx context.Context, before time.Time, remove RemoveObjects) (removed int, err error)
}

type RemoveObjects func(ctx context.Context, keys []string) error

type Repository interface {
	TemplateRepository
	DesignRepository
	RevisionRepository
	JobRepository
	CleanupRepository
}

type ObjectStore interface {
	// Get returns ErrNotFound for a missing object. The caller closes the reader.
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Size(ctx context.Context, key string) (int64, error)
	Put(ctx context.Context, key string, contentType string, data []byte) error
	Delete(ctx context.Context, key string) error
	// UploadURL accepts one PNG of exactly this size.
	UploadURL(ctx context.Context, key string, size int64) (string, error)
	// DownloadURL gives the file a name when filename is not empty.
	DownloadURL(ctx context.Context, key string, filename string) (string, error)
}

// Renderer turns placements into images.
type Renderer interface {
	Mockup(input MockupInput) (*image.RGBA, error)
	Print(design image.Image, placement Placement, side TemplateSide) *image.RGBA
}

type MockupInput struct {
	Side TemplateSide
	Base image.Image
	// Tint is nil when the base photo already has the color.
	Tint         *[3]uint8
	Mask         image.Image
	Shading      image.Image
	Displacement image.Image
	Design       image.Image
	Placement    Placement
}
