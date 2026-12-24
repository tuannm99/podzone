package templates_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/media/mediatest"
	"github.com/tuannm99/podzone/internal/podzone/media/templates"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

const templatesFolder = "../../../../deployments/mockup-templates"

func TestImportTemplate(t *testing.T) {
	shop := shoptest.New(t, "templates_import")
	folder := mediatest.Shirt(t, templatesFolder, []string{"front", "back"})
	path := filepath.Join(folder, templates.ManifestName)
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	change := func(edit func(*templates.Manifest)) (bool, error) {
		var manifest templates.Manifest
		require.NoError(t, json.Unmarshal(original, &manifest))
		edit(&manifest)
		encoded, err := json.Marshal(manifest)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, encoded, 0o600))
		return shop.Catalog.Import(t.Context(), folder)
	}

	latest := func() design.Template {
		// A new catalog has nothing in memory.
		catalog := templates.Catalog{Pool: shop.Pool}
		all, err := catalog.Latest(t.Context())
		require.NoError(t, err)
		require.Len(t, all, 1)
		return all[0]
	}

	created, err := change(func(*templates.Manifest) {})
	require.NoError(t, err)
	assert.True(t, created)
	first := latest()
	created, err = change(func(*templates.Manifest) {})
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, first.ID, latest().ID)
	created, err = change(func(m *templates.Manifest) { m.Colors[2].Hex = "#aaaaaa" })
	require.NoError(t, err)
	assert.True(t, created)
	second := latest()
	assert.NotEqual(t, first.ID, second.ID)
	old, err := shop.Catalog.Get(t.Context(), first.ID)
	require.NoError(t, err)
	assert.Equal(t, first, old)
	_, err = shop.Catalog.Get(t.Context(), uuid.New())
	require.ErrorIs(t, err, templates.ErrNotFound)

	created, err = change(func(*templates.Manifest) {})
	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, first.ID, latest().ID, "the folder is what it was")

	// Another cell with its own database gets the same ids, and older versions when somebody asks.
	require.NoError(t, shop.Catalog.Publish(t.Context()))
	other := &templates.Catalog{Pool: shoptest.New(t, "templates_other_cell").Pool, Files: shop.Files}
	created, err = other.Import(t.Context(), folder)
	require.NoError(t, err)
	assert.True(t, created)
	all, err := other.Latest(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, first, all[0])
	got, err := other.Get(t.Context(), second.ID)
	require.NoError(t, err)
	assert.Equal(t, second, got)
	_, err = other.Get(t.Context(), uuid.New())
	require.ErrorIs(t, err, templates.ErrNotFound)

	file, _, err := shop.Files.Get(t.Context(), templates.Owner, first.Views[0].Mask)
	require.NoError(t, err)
	mask, err := png.Decode(bytes.NewReader(file))
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{R: 255, G: 255, B: 255}, color.NRGBAModel.Convert(mask.At(5, 5)))
	assert.Equal(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, color.NRGBAModel.Convert(mask.At(1000, 1000)))

	var small bytes.Buffer
	require.NoError(t, png.Encode(&small, image.NewNRGBA(image.Rect(0, 0, 10, 10))))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "small.png"), small.Bytes(), 0o600))
	for name, test := range map[string]struct {
		edit   func(*templates.Manifest)
		reason string
	}{
		"no source":     {func(m *templates.Manifest) { m.Source = " " }, "source is required"},
		"no license":    {func(m *templates.Manifest) { m.License = "" }, "license is required"},
		"key":           {func(m *templates.Manifest) { m.Key = "../x" }, "key takes"},
		"no color":      {func(m *templates.Manifest) { m.Colors = nil }, "color"},
		"color twice":   {func(m *templates.Manifest) { m.Colors[1].Name = "WHITE" }, "name of its own"},
		"wrong color":   {func(m *templates.Manifest) { m.Colors[1].Hex = "black" }, "#1a1a1a"},
		"unknown color": {func(m *templates.Manifest) { m.Views[0].Bases["Purple"] = "a.png" }, "unknown color"},
		"unknown side":  {func(m *templates.Manifest) { m.Views[0].Surfaces[0].Side = "x" }, "unknown side"},
		"unknown kind":  {func(m *templates.Manifest) { m.Views[0].Kind = "x" }, "unknown kind"},
		"side twice":    {func(m *templates.Manifest) { m.Sides[1].Name = "front" }, "name of its own"},
		"view twice":    {func(m *templates.Manifest) { m.Views[1].Name = "front" }, "name of its own"},
		"empty view":    {func(m *templates.Manifest) { m.Views[0].Surfaces = nil }, "shows no side"},
		"main view":     {func(m *templates.Manifest) { m.Sides[1].View = "collar" }, "does not show it"},
		"overlap":       {func(m *templates.Manifest) { m.Sides[1].Overlaps = []string{"x"} }, "overlaps"},
		"corners": {func(m *templates.Manifest) {
			corners := &m.Views[0].Surfaces[0].Corners
			corners[0], corners[1] = corners[1], corners[0]
		}, "corners"},
		"far from photo": {func(m *templates.Manifest) { m.Views[0].Surfaces[0].Corners[2].X = 20001 }, "corners"},
		"print size":     {func(m *templates.Manifest) { m.Sides[0].WidthMM = 5000 }, "million pixels"},
		"missing file":   {func(m *templates.Manifest) { m.Views[0].Base = "none.png" }, "none.png"},
		"outside folder": {func(m *templates.Manifest) { m.Views[0].Base = "../../etc/passwd" }, "escapes"},
		"image size":     {func(m *templates.Manifest) { m.Views[0].Shading = "small.png" }, "2000 x 2000"},
	} {
		_, err := change(test.edit)
		require.ErrorContains(t, err, test.reason, name)
	}
}
