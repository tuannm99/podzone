package manage

import (
	"context"
	"encoding/json"
	"maps"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"

	"github.com/tuannm99/podzone/internal/podzone/records"
)

// Guard refuses what the actions alone may write, a new key for a product that was published, and the end of a
// published one.
type Guard struct{ action.Backend }

func notOurs(data action.Object) error {
	for _, field := range ownFields {
		if _, sent := data[field]; sent {
			return action.Invalid(field, "is changed by publishing only")
		}
	}
	return nil
}

// Create implements action.Backend.
func (g Guard) Create(
	ctx context.Context, entity string, data action.Object, rc *permission.RequestContext, reason *string,
) (action.Record, error) {
	if entity == Products {
		if err := notOurs(data); err != nil {
			return action.Record{}, err
		}
		data = maps.Clone(data)
		data["status"] = records.Raw(draft)
	}
	return g.Backend.Create(ctx, entity, data, rc, reason)
}

// Update implements action.Backend.
func (g Guard) Update(
	ctx context.Context, entity string, id uuid.UUID, version int32, data action.Object,
	rc *permission.RequestContext, reason *string,
) (action.Record, error) {
	if entity == Products {
		if err := notOurs(data); err != nil {
			return action.Record{}, err
		}
		if key, sent := data[keyField]; sent {
			current, err := g.current(ctx, id, rc)
			if err != nil {
				return action.Record{}, err
			}
			var wanted string
			if err := json.Unmarshal(key, &wanted); err != nil {
				return action.Record{}, action.Invalid(keyField, "must be a text")
			}
			if current.PublishedID != "" && current.Key != wanted {
				return action.Record{}, action.Invalid(keyField, "cannot be changed after the product was published")
			}
		}
	}
	return g.Backend.Update(ctx, entity, id, version, data, rc, reason)
}

// Delete implements action.Backend.
func (g Guard) Delete(
	ctx context.Context, entity string, id uuid.UUID, version int32, rc *permission.RequestContext, reason *string,
) (action.Record, error) {
	if entity == Products {
		current, err := g.current(ctx, id, rc)
		if err != nil {
			return action.Record{}, err
		}
		if current.Status == published {
			return action.Record{}, action.Conflict("rule_refused", "Withdraw the product before you delete it.")
		}
	}
	return g.Backend.Delete(ctx, entity, id, version, rc, reason)
}

func (g Guard) current(ctx context.Context, id uuid.UUID, rc *permission.RequestContext) (product, error) {
	found, err := g.Get(ctx, Products, id, rc)
	if err != nil {
		return product{}, err
	}
	record, err := records.Read[product](found.Record)
	return record.Data, err
}
