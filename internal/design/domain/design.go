package domain

import (
	"fmt"
	"strings"
	"time"
)

const (
	DesignUploading = "uploading"
	DesignChecking  = "checking"
	DesignReady     = "ready"
	DesignRejected  = "rejected"

	MaxDesignBytes = 50 << 20

	// MaxCheckAttempts limits files that stop the worker.
	MaxCheckAttempts = 3

	maxDesignNameLength = 200
)

// Scope is the store that owns designs.
type Scope struct {
	TenantID string
	StoreID  string
}

type Design struct {
	ID     string
	Scope  Scope
	Name   string
	Status string
	// Drawn files come from the editor and are only needed until the Mockup service has a copy.
	Drawn bool
	// Error says why the design was rejected.
	Error string
	// UploadKey is where the client writes. Nothing but the check reads it.
	UploadKey string
	// Bytes is the size the client announced.
	Bytes     int64
	Image     DesignImage
	CreatedAt time.Time

	// While a worker checks the file.
	Attempts   int
	LeaseToken string
}

// DesignImage is known after the check.
type DesignImage struct {
	Key           string
	PreviewKey    string
	SHA256        string
	Width         int
	Height        int
	PreviewWidth  int
	PreviewHeight int
}

func NewDesign(id string, scope Scope, name string, size int64, drawn bool) (*Design, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > maxDesignNameLength {
		return nil, &InvalidError{
			Message: fmt.Sprintf("the design needs a name of at most %d characters", maxDesignNameLength),
		}
	}
	if size <= 0 || size > MaxDesignBytes {
		return nil, &InvalidError{
			Message: fmt.Sprintf("the file must not be empty and has at most %d MB", MaxDesignBytes>>20),
		}
	}
	return &Design{
		ID:        id,
		Scope:     scope,
		Name:      name,
		Status:    DesignUploading,
		Drawn:     drawn,
		UploadKey: tenantPrefix(scope) + "uploads/" + id + ".png",
		Bytes:     size,
	}, nil
}

// ImageKeys are where the check stores the design and its preview.
func (d Design) ImageKeys() (original string, preview string) {
	folder := tenantPrefix(d.Scope) + "designs/" + d.ID
	return folder + "/original.png", folder + "/preview.png"
}

func tenantPrefix(scope Scope) string {
	return "tenants/" + scope.TenantID + "/"
}
