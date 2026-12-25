// Package mediatest is what tests of package media and its parts share.
package mediatest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/storage"
)

// Files is a storage in memory. Its links are the keys.
type Files struct {
	mutex   sync.Mutex
	objects map[string][]byte
	uploads map[string]map[int32]storage.Part
	away    bool
}

// Away lets nobody read, as if the storage did not run.
func (f *Files) Away(away bool) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.away = away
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
	if f.away {
		return nil, false, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	}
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

// Open reads an object.
func (f *Files) Open(ctx context.Context, owner uuid.UUID, key string) (io.ReadCloser, int64, bool, error) {
	data, ok, err := f.Get(ctx, owner, key)
	return io.NopCloser(bytes.NewReader(data)), int64(len(data)), ok, err
}

// PutStream stores what body has.
func (f *Files) PutStream(ctx context.Context, owner uuid.UUID, key string, body io.Reader, kind string) error {
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	return f.Put(ctx, owner, key, data, kind)
}

// StartParts returns an id for each upload.
func (f *Files) StartParts(_ context.Context, _ uuid.UUID, _, _ string) (string, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if f.uploads == nil {
		f.uploads = map[string]map[int32]storage.Part{}
	}
	id := uuid.NewString()
	f.uploads[id] = map[int32]storage.Part{}
	return id, nil
}

// PartURL returns a key that takes the part with Put.
func (f *Files) PartURL(_ context.Context, _ uuid.UUID, _ string, part storage.Part) (string, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.uploads[part.UploadID][part.Number] = part
	return partKey(part.UploadID, part.Number), nil
}

func partKey(upload string, number int32) string { return fmt.Sprintf("parts/%s/%d", upload, number) }

// FinishParts joins the parts.
func (f *Files) FinishParts(ctx context.Context, owner uuid.UUID, key, upload string, size int64) error {
	f.mutex.Lock()
	parts, ok := f.uploads[upload]
	f.mutex.Unlock()
	if !ok {
		return storage.ErrNoUpload
	}
	var whole []byte
	for number := range int32(len(parts)) {
		data, _, err := f.Get(ctx, owner, partKey(upload, number+1))
		if err != nil {
			return err
		}
		whole = append(whole, data...)
	}
	if int64(len(whole)) != size {
		return storage.ErrPartsMissing
	}
	if err := f.Put(ctx, owner, key, whole, ""); err != nil {
		return err
	}
	return f.AbortParts(ctx, owner, key, upload)
}

// AbortParts forgets an upload.
func (f *Files) AbortParts(_ context.Context, owner uuid.UUID, _, upload string) error {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	for number := range f.uploads[upload] {
		delete(f.objects, objectKey(owner, partKey(upload, number)))
	}
	delete(f.uploads, upload)
	return nil
}

// Uploads is how many have not ended.
func (f *Files) Uploads() int {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return len(f.uploads)
}
