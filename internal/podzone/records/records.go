// Package records reads and writes the records of metap as Go types.
package records

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/query"
)

const pageSize = 100

// Stored is a record with its data in a type.
type Stored[T any] struct {
	ID      uuid.UUID
	Version int32
	// CreatedAt is when somebody made the record.
	CreatedAt time.Time
	Data      T
}

// All reads every record that matches. sort may be empty.
func All[T any](
	ctx context.Context,
	backend action.Backend,
	rc *permission.RequestContext,
	entity, sort string,
	filters ...[2]string,
) ([]Stored[T], error) {
	return every[T](ctx, backend, rc, entity, query.ListInput{Sort: &sort, Filters: filters})
}

// Where reads every record that a condition in the query language of metap finds.
func Where[T any](
	ctx context.Context, backend action.Backend, rc *permission.RequestContext, entity, condition string,
) ([]Stored[T], error) {
	return every[T](ctx, backend, rc, entity, query.ListInput{JQL: &condition})
}

// OneOf is the condition that a field has one of these ids. There must be one at least.
func OneOf(field string, ids []uuid.UUID) string {
	quoted := make([]string, 0, len(ids))
	for _, id := range ids {
		quoted = append(quoted, `"`+id.String()+`"`)
	}
	return field + " IN (" + strings.Join(quoted, ", ") + ")"
}

func every[T any](
	ctx context.Context, backend action.Backend, rc *permission.RequestContext, entity string, input query.ListInput,
) ([]Stored[T], error) {
	var out []Stored[T]
	input.Limit = pageSize
	for {
		input.Offset = int64(len(out))
		page, err := backend.List(ctx, entity, input, rc)
		if err != nil {
			return nil, err
		}
		for _, record := range page.Data {
			item, err := Read[T](record)
			if err != nil {
				return nil, err
			}
			out = append(out, item)
		}
		if len(page.Data) < pageSize {
			return out, nil
		}
	}
}

// CreateAll makes records that belong together: all of them, or none.
func CreateAll(
	ctx context.Context, backend action.Backend, rc *permission.RequestContext, made []action.New,
) error {
	return ChangeAll(ctx, backend, rc, made, nil)
}

// ChangeAll makes records and changes others: all of it, or nothing.
func ChangeAll(
	ctx context.Context, backend action.Backend, rc *permission.RequestContext, made []action.New, changed []action.Change,
) error {
	changer, ok := backend.(action.Changer)
	if !ok {
		return errors.New("these records cannot be written together")
	}
	return changer.ChangeAll(ctx, made, changed, rc, nil)
}

// ByID leaves out those that do not exist or that the caller may not read.
func ByID[T any](
	ctx context.Context,
	backend action.Backend,
	rc *permission.RequestContext,
	entity string,
	ids []uuid.UUID,
) (map[uuid.UUID]T, error) {
	found, err := Some[T](ctx, backend, rc, entity, ids)
	out := make(map[uuid.UUID]T, len(found))
	for _, one := range found {
		out[one.ID] = one.Data
	}
	return out, err
}

// Some is ByID with the versions, in the order of the ids.
func Some[T any](
	ctx context.Context,
	backend action.Backend,
	rc *permission.RequestContext,
	entity string,
	ids []uuid.UUID,
) ([]Stored[T], error) {
	got, err := backend.GetMany(ctx, entity, ids, rc)
	if err != nil {
		return nil, err
	}
	out := make([]Stored[T], 0, len(got))
	for _, one := range got {
		record, err := Read[T](one.Record)
		if err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	return out, nil
}

// One reads a record.
func One[T any](
	ctx context.Context,
	backend action.Backend,
	rc *permission.RequestContext,
	entity string,
	id uuid.UUID,
) (Stored[T], error) {
	got, err := backend.Get(ctx, entity, id, rc)
	if err != nil {
		return Stored[T]{}, err
	}
	return Read[T](got.Record)
}

// Read is the record with its data in a type.
func Read[T any](record action.Record) (Stored[T], error) {
	out := Stored[T]{ID: record.ID, Version: record.Version, CreatedAt: record.CreatedAt}
	raw, err := json.Marshal(record.Data)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(raw, &out.Data)
}

// Object is the data of a record as metap takes it.
func Object(v any) action.Object {
	out, _ := action.ToObject(v, nil)
	return out
}

// Raw is the value of a field as metap takes it.
func Raw(v any) json.RawMessage {
	raw, _ := json.Marshal(v)
	return raw
}
