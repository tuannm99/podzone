// Package mediatest is what tests of package media and its parts share.
package mediatest

import (
	"bytes"
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/storage"
)

// Files is a storage in memory. Its links are the keys.
type Files struct {
	mutex   sync.Mutex
	objects map[string][]byte
}

func objectKey(owner uuid.UUID, key string) string { return owner.String() + "/" + key }

// Put stores a copy.
func (f *Files) Put(_ context.Context, owner uuid.UUID, key string, data []byte, _ string) error {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if f.objects == nil {
		f.objects = map[string][]byte{}
	}
	f.objects[objectKey(owner, key)] = bytes.Clone(data)
	return nil
}

// Get reads an object.
func (f *Files) Get(_ context.Context, owner uuid.UUID, key string) ([]byte, bool, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	data, ok := f.objects[objectKey(owner, key)]
	return data, ok, nil
}

// Delete removes an object.
func (f *Files) Delete(_ context.Context, owner uuid.UUID, key string) error {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	delete(f.objects, objectKey(owner, key))
	return nil
}

// Exists tells whether there is an object.
func (f *Files) Exists(ctx context.Context, owner uuid.UUID, key string) (bool, error) {
	_, ok, err := f.Get(ctx, owner, key)
	return ok, err
}

// UploadURL returns the key.
func (f *Files) UploadURL(_ context.Context, _ uuid.UUID, key string, _ storage.Upload) (string, error) {
	return key, nil
}

// DownloadURL returns the key.
func (f *Files) DownloadURL(_ context.Context, _ uuid.UUID, key, _ string, _ time.Duration) (string, error) {
	return key, nil
}
