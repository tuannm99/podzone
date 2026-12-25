package templates_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/media/templates"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

func TestPublishGivesTheOldTemplatesToCatalog(t *testing.T) {
	shop := shoptest.New(t, "templates_publish")
	add := func(key string, version int) uuid.UUID {
		template := design.Template{ID: uuid.New(), Key: key, Name: key}
		_, err := shop.Pool.Exec(t.Context(), `
			INSERT INTO pod.mockup_templates (id, key, version, content, source) VALUES ($1, $2, $3, $4, $5)`,
			template.ID, key, version, template, template.ID.String())
		require.NoError(t, err)
		return template.ID
	}
	first, second, mug := add("shirt", 1), add("shirt", 2), add("mug", 1)
	imported := uuid.New()
	require.NoError(t, blanks.FromFolders.Write(t.Context(), shop.Files, map[string]uuid.UUID{"mug": imported}))

	for range 2 { // The setup job runs it each time.
		require.NoError(t, templates.Publish(t.Context(), shop.Pool, shop.Files))
		latest, err := blanks.Latest(t.Context(), shop.Files)
		require.NoError(t, err)
		assert.Equal(t, map[string]uuid.UUID{"shirt": second, "mug": imported}, latest)
	}
	for _, id := range []uuid.UUID{first, second, mug} {
		found, err := shop.Blanks.Get(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, id, found.ID)
	}
}
