package entities

import (
	"slices"

	"github.com/metap-org/metap/pkg/metadata"
)

// StoreField names the store on each record that belongs to one. The records of a workspace have
// no field with this name.
const StoreField = "storeId"

// StoreRecord makes the records of an entity belong to a store:
//
//   - storeId is required and names a store of the workspace;
//   - a role in one store reaches the records of that store and no other;
//   - what was unique in the workspace is unique in the store;
//   - records of the same store can refer to it with SameStoreRef.
//
// guard.StoreRecord keeps storeId as it is after the record is made.
func StoreRecord(entity metadata.EntityDefinition) metadata.EntityDefinition {
	fields := []metadata.EntityField{metadata.RefField(StoreField, "Store", Stores, "name").Require().Index()}
	constraints := make([]metadata.EntityUniqueConstraint, 0, len(entity.UniqueConstraints))
	for _, constraint := range entity.UniqueConstraints {
		if !slices.Contains(constraint.Fields, StoreField) {
			constraint.Fields = append([]string{StoreField}, constraint.Fields...)
		}
		constraints = append(constraints, constraint)
	}
	for _, field := range entity.Fields {
		if field.Unique != nil && *field.Unique {
			field.Unique = nil
			constraints = append(constraints, metadata.EntityUniqueConstraint{
				Fields: []string{StoreField, field.Name},
			})
		}
		fields = append(fields, field)
	}
	entity.Fields = fields
	entity.UniqueConstraints = constraints
	entity.Scopes = append(slices.Clone(entity.Scopes), metadata.ScopeKey(ScopeStore, StoreField))
	return entity
}

// SameStoreRef is a reference from a record of a store to another record of the same store. The
// database refuses one of another store.
func SameStoreRef(name, label, entity, displayField string) metadata.EntityField {
	return metadata.RefField(name, label, entity, displayField).SameScope(ScopeStore)
}

// newestFirst is for lists that grow with every order and start with the newest. Without it each page reads and sorts
// all records. It has no store: a list may be over all of them, and Postgres takes the index of storeId for a store
// with few records.
func newestFirst() []metadata.EntityIndex {
	return []metadata.EntityIndex{{Fields: []string{"-createdAt"}}}
}
