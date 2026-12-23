package domain

import (
	"encoding/hex"
	"strings"
)

// Scope is the store that owns revisions and their images.
type Scope struct {
	TenantID string
	StoreID  string
}

// Art is the picture of a placement. It is our own copy, so that a design may change later.
type Art struct {
	Name          string
	Key           string
	PreviewKey    string
	SHA256        string
	Width         int
	Height        int
	PreviewWidth  int
	PreviewHeight int
}

// CopyFor returns the same art with the keys of our copy. Equal files share one copy.
func (a Art) CopyFor(scope Scope) (Art, error) {
	designs := tenantPrefix(scope) + "designs/"
	if !strings.HasPrefix(a.Key, designs) || !strings.HasPrefix(a.PreviewKey, designs) {
		return Art{}, &InvalidError{Message: "the art must be a design of the same workspace"}
	}
	if sum, err := hex.DecodeString(a.SHA256); err != nil || len(sum) != 32 {
		return Art{}, &InvalidError{Message: "the art needs its SHA-256"}
	}
	if min(a.Width, a.Height, a.PreviewWidth, a.PreviewHeight) <= 0 {
		return Art{}, &InvalidError{Message: "the art needs its size"}
	}
	folder := tenantPrefix(scope) + "art/" + strings.ToLower(a.SHA256)
	a.Key, a.PreviewKey = folder+"/original.png", folder+"/preview.png"
	return a, nil
}

func tenantPrefix(scope Scope) string {
	return "tenants/" + scope.TenantID + "/"
}
