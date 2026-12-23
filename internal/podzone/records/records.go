// Package records reads and writes the records of metap as Go types.
package records

import (
	"context"
	"encoding/json"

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
	Data    T
}

// All reads every record that matches. sort may be empty.
func All[T any](
	ctx context.Context,
	backend action.Backend,
	rc *permission.RequestContext,
	entity, sort string,
	filters ...[2]string,
) ([]Stored[T], error) {
	var out []Stored[T]
	for {
		page, err := backend.List(ctx, entity, query.ListInput{
			Limit: pageSize, Offset: int64(len(out)), Sort: &sort, Filters: filters,
		}, rc)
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

// ByID leaves out those that do not exist or that the caller may not read.
func ByID[T any](
	ctx context.Context,
	backend action.Backend,
	rc *permission.RequestContext,
	entity string,
	ids []uuid.UUID,
) (map[uuid.UUID]T, error) {
	got, err := backend.GetMany(ctx, entity, ids, rc)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]T, len(got))
	for _, one := range got {
		record, err := Read[T](one.Record)
		if err != nil {
			return nil, err
		}
		out[one.ID] = record.Data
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
	out := Stored[T]{ID: record.ID, Version: record.Version}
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
