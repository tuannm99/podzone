package pds3_test

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/pkg/pds3"
	"github.com/tuannm99/podzone/pkg/testkit"
)

func newStore(t *testing.T) *pds3.Store {
	t.Helper()
	store := pds3.New(pds3.Config{
		Endpoint: testkit.ObjectStorageURL(t), PublicEndpoint: testkit.ObjectStorageURL(t),
		Region: "us-east-1", Bucket: "test-" + uuid.NewString(),
		AccessKey: testkit.ObjectStorageAccessKey, SecretKey: testkit.ObjectStorageSecretKey,
	})
	require.NoError(t, store.EnsureBucket(t.Context()))
	require.NoError(t, store.EnsureBucket(t.Context()))
	return store
}

func send(t *testing.T, method string, target string, contentType string, body string) (int, string, http.Header) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	require.NoError(t, err)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	request.Header.Set("Origin", "http://localhost:3004")
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return response.StatusCode, string(answer), response.Header
}

func read(ctx context.Context, store *pds3.Store, key string) (string, error) {
	body, err := store.Get(ctx, key)
	if err != nil {
		return "", err
	}
	defer func() { _ = body.Close() }()
	data, err := io.ReadAll(body)
	return string(data), err
}

func TestObjects(t *testing.T) {
	store := newStore(t)
	key := "tenants/t/designs/d/original.png"
	_, err := store.Get(t.Context(), key)
	require.ErrorIs(t, err, fs.ErrNotExist)
	_, err = store.Size(t.Context(), key)
	require.ErrorIs(t, err, fs.ErrNotExist)

	large := bytes.Repeat([]byte("0123456789"), 1_000_000)
	require.NoError(t, store.Put(t.Context(), key, "image/png", large))
	size, err := store.Size(t.Context(), key)
	require.NoError(t, err)
	assert.EqualValues(t, len(large), size)
	stored, err := read(t.Context(), store, key)
	require.NoError(t, err)
	assert.Equal(t, string(large), stored)

	require.NoError(t, store.Delete(t.Context(), key))
	require.NoError(t, store.Delete(t.Context(), key), "a missing object is fine")
	_, err = store.Get(t.Context(), key)
	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestCopyFromAnotherBucket(t *testing.T) {
	store, other := newStore(t), newStore(t)
	require.NoError(t, other.Put(t.Context(), "tenants/t/a b+c.png", "image/png", []byte("image")))
	require.NoError(t, store.Copy(t.Context(), other, "tenants/t/a b+c.png", "copy.png"))
	require.NoError(t, other.Delete(t.Context(), "tenants/t/a b+c.png"))
	stored, err := read(t.Context(), store, "copy.png")
	require.NoError(t, err)
	assert.Equal(t, "image", stored)
	require.ErrorIs(t, store.Copy(t.Context(), other, "tenants/t/none.png", "copy.png"), fs.ErrNotExist)
}

func TestUploadURL(t *testing.T) {
	store := newStore(t)
	target, err := store.UploadURL(t.Context(), "tenants/t/uploads/d.png", 5)
	require.NoError(t, err)

	code, _, _ := send(t, http.MethodPut, target, "image/png", "123456")
	assert.Equal(t, http.StatusForbidden, code, "another size than announced")
	code, _, _ = send(t, http.MethodPut, target, "text/html", "12345")
	assert.Equal(t, http.StatusForbidden, code, "another type")
	other := strings.Replace(target, "d.png", "e.png", 1)
	code, _, _ = send(t, http.MethodPut, other, "image/png", "12345")
	assert.Equal(t, http.StatusForbidden, code, "another key")
	code, _, headers := send(t, http.MethodPut, target, "image/png", "12345")
	assert.Equal(t, http.StatusOK, code)
	assert.NotEmpty(t, headers.Get("Access-Control-Allow-Origin"), "the browser may read the answer")
	stored, err := read(t.Context(), store, "tenants/t/uploads/d.png")
	require.NoError(t, err)
	assert.Equal(t, "12345", stored)
}

func TestDownloadURL(t *testing.T) {
	store := newStore(t)
	require.NoError(t, store.Put(t.Context(), "tenants/t/renders/j.png", "image/png", []byte("image")))
	target, err := store.DownloadURL(t.Context(), "tenants/t/renders/j.png", "print-front.png")
	require.NoError(t, err)
	code, body, headers := send(t, http.MethodGet, target, "", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "image", body)
	assert.Equal(t, "image/png", headers.Get("Content-Type"))
	assert.Equal(t, "attachment; filename=print-front.png", headers.Get("Content-Disposition"))

	parsed, err := url.Parse(target)
	require.NoError(t, err)
	assert.Equal(t, "900", parsed.Query().Get("X-Amz-Expires"))
	parsed.RawQuery = ""
	code, _, _ = send(t, http.MethodGet, parsed.String(), "", "")
	assert.Equal(t, http.StatusForbidden, code, "files are private")
}
