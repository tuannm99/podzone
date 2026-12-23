package guard

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"

	"github.com/tuannm99/podzone/internal/podzone/entities"
)

// StoreRecord keeps a record in the store it was made in.
type StoreRecord struct{ action.Backend }

// Update implements action.Backend.
func (g StoreRecord) Update(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	expectedVersion int32,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if store, sent := data[entities.StoreField]; sent {
		current, err := g.Get(ctx, entity, id, rc)
		if err != nil {
			return action.Record{}, err
		}
		if !strings.EqualFold(text(store), text(current.Record.Data[entities.StoreField])) {
			return action.Record{}, invalid(entities.StoreField, "cannot be changed")
		}
	}
	return g.Backend.Update(ctx, entity, id, expectedVersion, data, rc, reason)
}

// Transition implements action.Backend. A change of status can carry fields.
func (g StoreRecord) Transition(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	move action.Move,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if _, sent := data[entities.StoreField]; sent {
		return action.Record{}, invalid(entities.StoreField, "cannot be changed")
	}
	return g.Backend.Transition(ctx, entity, id, move, data, rc, reason)
}
