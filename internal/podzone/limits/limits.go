// Package limits says how much one workspace may have, so that it cannot take the service from the others. A
// workspace with a number of its own has it in tenant-manager, see PZEP-0061.
package limits

import (
	"context"

	"github.com/google/uuid"
)

// Names of the limits, as `tenant-manager limit-tenant` takes them. metap has one more, requestsPerSecond.
const (
	Stores           = "stores"
	ProductsPerStore = "productsPerStore"
	PictureGB        = "pictureGB"
)

// everybody has the limits of a workspace without a number of its own.
var everybody = map[string]int64{
	Stores: 50,
	// ProductsPerStore counts every status. entities.MaxVariants is how many variants each has.
	ProductsPerStore: 5000,
	// PictureGB is for the uploads of all stores. Copies and images do not count.
	PictureGB: 20,
}

// Source knows the numbers of a workspace, *tenancy.Router in the service.
type Source interface {
	Limit(ctx context.Context, workspace uuid.UUID, name string, otherwise int64) int64
}

// Of is the limit of a workspace. 0 is none.
func Of(ctx context.Context, from Source, workspace uuid.UUID, name string) int64 {
	return from.Limit(ctx, workspace, name, everybody[name])
}
