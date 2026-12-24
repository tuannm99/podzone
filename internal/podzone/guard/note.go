package guard

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/kit/errcode"
	"github.com/metap-org/metap/pkg/permission"

	"github.com/tuannm99/podzone/internal/podzone/entities"
)

// Note keeps a note as it was written, also from an admin. Deleting one is left to the permissions: only an
// admin can, for a note that should not have been written.
type Note struct{ action.Backend }

// Create implements action.Backend.
func (g Note) Create(
	ctx context.Context,
	entity string,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if entity == entities.OrderNotes && strings.TrimSpace(text(data[entities.NoteText])) == "" {
		return action.Record{}, invalid(entities.NoteText, "is required")
	}
	return g.Backend.Create(ctx, entity, data, rc, reason)
}

// Update implements action.Backend.
func (g Note) Update(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	expectedVersion int32,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if entity == entities.OrderNotes {
		return action.Record{}, action.NewError(http.StatusForbidden, errcode.Forbidden, "A note cannot be changed.")
	}
	return g.Backend.Update(ctx, entity, id, expectedVersion, data, rc, reason)
}
