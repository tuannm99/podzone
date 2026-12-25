// Package blanks reads the blank products where the program catalog publishes them: in the storage, one file for each
// version. A version never changes, so whoever needs one neither asks catalog nor waits for it. See PZEP-0064.
package blanks

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"sync"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/storage"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

// Owner takes the place of a workspace in the storage keys of the files.
var Owner = uuid.MustParse("7e3a1a5e-0000-4000-8000-000000000001")

// ErrNotFound is returned for an unknown blank product.
var ErrNotFound = errors.New("the product template does not exist")

// A List has the id of the newest version by key. Each list has one writer, so none can lose what another one wrote.
type List string

const (
	// FromFolders is written by `catalog import` alone.
	FromFolders List = "catalog/latest.json"
	// FromPages is written by `catalog manage` alone, from its database.
	FromPages List = "catalog/made.json"
)

func versionKey(name string) string { return "catalog/" + name + ".json" }

// Reader reads versions, each once.
type Reader struct {
	Files storage.ObjectStore

	mu   sync.Mutex
	byID map[uuid.UUID]design.Template
}

// Knows says whether Get needs no storage for this one.
func (r *Reader) Knows(id uuid.UUID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.byID[id]
	return ok
}

// Get returns any version, or ErrNotFound.
func (r *Reader) Get(ctx context.Context, id uuid.UUID) (design.Template, error) {
	r.mu.Lock()
	known, ok := r.byID[id]
	r.mu.Unlock()
	if ok {
		return known, nil
	}
	found, err := MadeOf(ctx, r.Files, id.String())
	if err != nil {
		return design.Template{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byID == nil {
		r.byID = map[uuid.UUID]design.Template{}
	}
	r.byID[id] = found
	return found, nil
}

// MadeOf finds a version by its id, or by the hash of what it was made of.
func MadeOf(ctx context.Context, files storage.ObjectStore, name string) (design.Template, error) {
	var found design.Template
	content, ok, err := files.Get(ctx, Owner, versionKey(name))
	if err != nil {
		return found, err
	}
	if !ok {
		return found, ErrNotFound
	}
	return found, json.Unmarshal(content, &found)
}

// Publish puts a version where MadeOf finds it. One that is there stays.
func Publish(ctx context.Context, files storage.ObjectStore, template design.Template, source string) error {
	// Who finds the second name can count on the first.
	for _, name := range []string{template.ID.String(), source} {
		if there, err := files.Exists(ctx, Owner, versionKey(name)); err != nil {
			return err
		} else if there {
			continue
		}
		if err := put(ctx, files, versionKey(name), template); err != nil {
			return err
		}
	}
	return nil
}

// Latest returns the id of the newest version by key, from both lists. When both have a key, that of the pages counts.
func Latest(ctx context.Context, files storage.ObjectStore) (map[string]uuid.UUID, error) {
	latest, err := FromFolders.Read(ctx, files)
	if err != nil {
		return nil, err
	}
	made, err := FromPages.Read(ctx, files)
	maps.Copy(latest, made)
	return latest, err
}

// Read returns the list. It is empty before the first Write.
func (l List) Read(ctx context.Context, files storage.ObjectStore) (map[string]uuid.UUID, error) {
	latest := map[string]uuid.UUID{}
	content, ok, err := files.Get(ctx, Owner, string(l))
	if err != nil || !ok {
		return latest, err
	}
	return latest, json.Unmarshal(content, &latest)
}

// Write replaces the list.
func (l List) Write(ctx context.Context, files storage.ObjectStore, latest map[string]uuid.UUID) error {
	return put(ctx, files, string(l), latest)
}

func put(ctx context.Context, files storage.ObjectStore, key string, value any) error {
	content, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return files.Put(ctx, Owner, key, content, "application/json")
}
