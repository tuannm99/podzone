package mediatest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/catalog"
	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

// Shirt is a copy of the T-shirt in folder that a test may change. It has only the given places for a
// print, their photos and the given other views, since the race detector is slow with photos.
func Shirt(t *testing.T, folder string, sides []string, views ...string) string {
	t.Helper()
	shirt := t.TempDir()
	require.NoError(t, os.CopyFS(shirt, os.DirFS(filepath.Join(folder, "t-shirt"))))
	Change(t, shirt, func(manifest *catalog.Manifest) {
		manifest.Sides = slices.DeleteFunc(manifest.Sides, func(side design.TemplateSide) bool {
			if slices.Contains(sides, side.Name) {
				views = append(views, side.View)
				return false
			}
			return true
		})
		manifest.Views = slices.DeleteFunc(manifest.Views, func(view design.TemplateView) bool {
			return !slices.Contains(views, view.Name)
		})
		for index := range manifest.Views {
			view := &manifest.Views[index]
			view.Surfaces = slices.DeleteFunc(view.Surfaces, func(surface design.Surface) bool {
				return !slices.Contains(sides, surface.Side)
			})
		}
	})
	return shirt
}

// Change edits the manifest of a template folder.
func Change(t *testing.T, folder string, edit func(*catalog.Manifest)) {
	t.Helper()
	path := filepath.Join(folder, catalog.ManifestName)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var manifest catalog.Manifest
	require.NoError(t, json.Unmarshal(data, &manifest))
	edit(&manifest)
	data, err = json.Marshal(manifest)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
}
