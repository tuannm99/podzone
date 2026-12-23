package domain

import (
	"context"
	"io"
	"time"

	"github.com/tuannm99/podzone/pkg/collection"
)

type Repository interface {
	CreateDesign(ctx context.Context, design Design) error
	GetDesign(ctx context.Context, scope Scope, id string) (*Design, error)
	// ListReadyDesigns leaves out uploads and rejected files.
	ListReadyDesigns(ctx context.Context, scope Scope, query collection.Query) (collection.Page[Design], error)

	// StartCheck queues the check once; later calls change nothing.
	StartCheck(ctx context.Context, scope Scope, id string, maxWaiting int) error
	// ClaimCheck returns nil when nothing waits. Workspaces take turns.
	ClaimCheck(ctx context.Context, lease time.Duration) (*Design, error)
	// The following return ErrLeaseLost if another worker has the check by now.
	RenewLease(ctx context.Context, design Design, lease time.Duration) error
	FinishCheck(ctx context.Context, design Design) error
	// RetryCheck queues the check again until it has had MaxCheckAttempts, and then rejects
	// the design.
	RetryCheck(ctx context.Context, design Design) error

	// RemoveUploads removes uploaded files that are no longer needed, and the designs that
	// never became ready. The files go first: when that fails the rows stay, and the next
	// cleanup tries again.
	RemoveUploads(ctx context.Context, before time.Time, remove RemoveObjects) (removed int, err error)
}

type RemoveObjects func(ctx context.Context, keys []string) error

type ObjectStore interface {
	// Get leaves the reader to the caller to close.
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// Size and Get fail with fs.ErrNotExist when the object is missing.
	Size(ctx context.Context, key string) (int64, error)
	Put(ctx context.Context, key string, contentType string, data []byte) error
	Delete(ctx context.Context, key string) error
	// UploadURL accepts one PNG of exactly this size.
	UploadURL(ctx context.Context, key string, size int64) (string, error)
	// DownloadURL gives the file a name when filename is not empty.
	DownloadURL(ctx context.Context, key string, filename string) (string, error)
}

// Placement puts one design on one side of a product, in millimeters.
type Placement struct {
	Side            string
	DesignID        string
	CenterXMM       float64
	CenterYMM       float64
	WidthMM         float64
	RotationDegrees float64
}

type PlacedDesign struct {
	Placement
	Design Design
}

// NewRevision is what the Mockup service gets.
type NewRevision struct {
	Scope      Scope
	ProductID  string
	TemplateID string
	Placed     []PlacedDesign
}

type MockupService interface {
	// CreateRevision copies the designs and returns the id of the revision.
	CreateRevision(ctx context.Context, revision NewRevision) (string, error)
}
