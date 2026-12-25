package catalog_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/catalog"
	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/media/mediatest"
)

// storage counts what is read, and can be away.
type storage struct {
	mediatest.Files
	reads int
	away  bool
}

func (s *storage) Get(ctx context.Context, owner uuid.UUID, key string) ([]byte, bool, error) {
	s.reads++
	if s.away {
		return nil, false, errors.New("the storage is away")
	}
	return s.Files.Get(ctx, owner, key)
}

type product struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	PhotoURL  string    `json:"photoUrl"`
	MinDPI    int       `json:"minDpi"`
	ExpiresAt time.Time `json:"expiresAt"`
	Views     []struct {
		Base string `json:"base"`
	} `json:"views"`
}

func ask(t *testing.T, service *catalog.Service, path string, into any) int {
	t.Helper()
	answer := httptest.NewRecorder()
	service.Handler().ServeHTTP(answer, httptest.NewRequest(http.MethodGet, path, nil))
	if into != nil {
		body := struct {
			Data any `json:"data"`
		}{into}
		require.NoError(t, json.Unmarshal(answer.Body.Bytes(), &body))
	}
	return answer.Code
}

func TestBrowsersGetTheProducts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const path = "/public/product-templates"
		files := &storage{}
		service := catalog.New(files)
		var list []product
		assert.Equal(t, 200, ask(t, service, path, &list))
		assert.NotNil(t, list, "an empty list, not null")

		old := publish(t, files, "shirt", "Shirt")
		publish(t, files, "mug", "Mug")
		now := publish(t, files, "shirt", "Better shirt")
		time.Sleep(31 * time.Second)
		require.Equal(t, 200, ask(t, service, path, &list))
		require.Len(t, list, 2)
		assert.Equal(t, []string{"Better shirt", "Mug"}, []string{list[0].Name, list[1].Name})
		assert.Equal(t, now, list[0].ID)
		assert.Equal(t, "front.jpg", list[0].PhotoURL)

		var one product
		require.Equal(t, 200, ask(t, service, path+"/"+old.String(), &one), "designs use old versions too")
		assert.Equal(t, "Shirt", one.Name)
		assert.Equal(t, "front.jpg", one.Views[0].Base)
		assert.Equal(t, design.MinDPI, one.MinDPI)
		assert.Equal(t, 30*time.Minute, time.Until(one.ExpiresAt))
		assert.Equal(t, 404, ask(t, service, path+"/"+uuid.NewString(), nil))
		assert.Equal(t, 400, ask(t, service, path+"/shirt", nil))

		before := files.reads
		ask(t, service, path, nil)
		ask(t, service, path+"/"+old.String(), nil)
		assert.Equal(t, before, files.reads, "it is kept for a moment")

		files.away = true
		time.Sleep(time.Minute)
		assert.Equal(t, 200, ask(t, service, path, &list), "an old answer does for a while")
		assert.Equal(t, 503, ask(t, service, path+"/"+uuid.NewString(), nil))
		time.Sleep(10 * time.Minute)
		assert.Equal(t, 503, ask(t, service, path, nil), "its links end soon")
		files.away = false
		assert.Equal(t, 200, ask(t, service, path, nil))
	})
}

func publish(t *testing.T, files *storage, key, name string) uuid.UUID {
	t.Helper()
	template := design.Template{
		ID: uuid.New(), Key: key, Name: name,
		Sides: []design.TemplateSide{{Name: "front", View: "front"}},
		Views: []design.TemplateView{{Name: "front", Base: "front.jpg"}},
	}
	require.NoError(t, blanks.Publish(t.Context(), files, template, "made of "+name))
	latest, err := blanks.Latest(t.Context(), files)
	require.NoError(t, err)
	latest[key] = template.ID
	require.NoError(t, blanks.SetLatest(t.Context(), files, latest))
	return template.ID
}
