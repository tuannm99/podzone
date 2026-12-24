package guard

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/query"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/limits"
)

// Workspaces knows what a workspace may have, and lets one caller at a time in, *tenancy.Router in the service.
type Workspaces interface {
	limits.Source
	WithKeyLock(ctx context.Context, tenant uuid.UUID, key string, fn func(ctx context.Context) error) error
}

// Limited refuses a store too many, and a product too many in a store.
type Limited struct {
	action.Backend
	Workspaces Workspaces
}

// Create implements action.Backend.
func (g Limited) Create(
	ctx context.Context, entity string, data action.Object, rc *permission.RequestContext, reason *string,
) (action.Record, error) {
	var name, key, of string
	var where map[string]string
	switch entity {
	case entities.Stores:
		name, key, of = limits.Stores, "podzone:stores", "the workspace may have at most %d stores"
	case entities.Products:
		// Without a valid store the record is refused further on.
		store, err := uuid.Parse(text(data[entities.StoreField]))
		if err != nil {
			return g.Backend.Create(ctx, entity, data, rc, reason)
		}
		name, key = limits.ProductsPerStore, "podzone:products:"+store.String()
		of = "a store may have at most %d products"
		where = map[string]string{entities.StoreField: store.String()}
	default:
		return g.Backend.Create(ctx, entity, data, rc, reason)
	}
	workspace, err := uuid.Parse(rc.TenantID)
	if err != nil {
		return action.Record{}, err
	}
	most := limits.Of(ctx, g.Workspaces, workspace, name)
	if most <= 0 {
		return g.Backend.Create(ctx, entity, data, rc, reason)
	}
	var made action.Record
	err = g.Workspaces.WithKeyLock(ctx, workspace, key, func(ctx context.Context) error {
		has, err := g.count(ctx, entity, where, rc)
		if err != nil {
			return err
		}
		if has >= most {
			return refused(fmt.Sprintf(of, most))
		}
		made, err = g.Backend.Create(ctx, entity, data, rc, reason)
		return err
	})
	return made, err
}

// count counts those that the caller may see. Only who sees all stores may add one, and who may add a product to a store
// sees all of its products.
func (g Limited) count(
	ctx context.Context, entity string, where map[string]string, rc *permission.RequestContext,
) (int64, error) {
	rows, err := g.Aggregate(ctx, entity, query.AggregateSpec{Metrics: []string{"count"}, Filters: where}, rc)
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	var counted struct {
		Count int64 `json:"count"`
	}
	return counted.Count, json.Unmarshal(rows[0], &counted)
}
