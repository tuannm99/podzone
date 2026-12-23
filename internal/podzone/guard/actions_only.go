package guard

import (
	"context"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/kit/errcode"
	"github.com/metap-org/metap/pkg/permission"
)

// ActionsOnly refuses every plain write to some entities. Only the actions of the service, which write
// behind this guard, know all the rules of these records. The capabilities of a record still say who may
// change it: that is who may run its actions.
type ActionsOnly struct {
	action.Backend
	Entities []string
}

func (g ActionsOnly) holds(entity string) bool { return slices.Contains(g.Entities, entity) }

func refusedWrite() error {
	return action.NewError(http.StatusForbidden, errcode.Forbidden, "This record is changed by its actions only.")
}

// Create implements action.Backend.
func (g ActionsOnly) Create(
	ctx context.Context,
	entity string,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if g.holds(entity) {
		return action.Record{}, refusedWrite()
	}
	return g.Backend.Create(ctx, entity, data, rc, reason)
}

// Update implements action.Backend.
func (g ActionsOnly) Update(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	expectedVersion int32,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if g.holds(entity) {
		return action.Record{}, refusedWrite()
	}
	return g.Backend.Update(ctx, entity, id, expectedVersion, data, rc, reason)
}

// Transition implements action.Backend.
func (g ActionsOnly) Transition(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	move action.Move,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if g.holds(entity) {
		return action.Record{}, refusedWrite()
	}
	return g.Backend.Transition(ctx, entity, id, move, data, rc, reason)
}

// Delete implements action.Backend.
func (g ActionsOnly) Delete(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	expectedVersion int32,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if g.holds(entity) {
		return action.Record{}, refusedWrite()
	}
	return g.Backend.Delete(ctx, entity, id, expectedVersion, rc, reason)
}
