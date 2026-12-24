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

// Limited refuses a store too many.
type Limited struct {
	action.Backend
	Workspaces Workspaces
}

// Create implements action.Backend.
func (g Limited) Create(
	ctx context.Context, entity string, data action.Object, rc *permission.RequestContext, reason *string,
) (action.Record, error) {
	if entity != entities.Stores {
		return g.Backend.Create(ctx, entity, data, rc, reason)
	}
	workspace, err := uuid.Parse(rc.TenantID)
	if err != nil {
		return action.Record{}, err
	}
	most := limits.Of(ctx, g.Workspaces, workspace, limits.Stores)
	if most <= 0 {
		return g.Backend.Create(ctx, entity, data, rc, reason)
	}
	var made action.Record
	err = g.Workspaces.WithKeyLock(ctx, workspace, "podzone:stores", func(ctx context.Context) error {
		has, err := g.stores(ctx, rc)
		if err != nil {
			return err
		}
		if has >= most {
			return refused(fmt.Sprintf("the workspace may have at most %d stores", most))
		}
		made, err = g.Backend.Create(ctx, entity, data, rc, reason)
		return err
	})
	return made, err
}

// stores counts those that the caller may see. Only who sees all may add one.
func (g Limited) stores(ctx context.Context, rc *permission.RequestContext) (int64, error) {
	rows, err := g.Aggregate(ctx, entities.Stores, query.AggregateSpec{Metrics: []string{"count"}}, rc)
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	var counted struct {
		Count int64 `json:"count"`
	}
	return counted.Count, json.Unmarshal(rows[0], &counted)
}
