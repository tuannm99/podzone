//go:build !race

package application_test

// The race detector needs more than ten minutes for the 400 photos of the templates, so this test
// runs without it. CI has a step of its own for it.

import (
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/mockup/application"
	"github.com/tuannm99/podzone/internal/mockup/domain"
)

func TestEveryTemplateCanBeImported(t *testing.T) {
	f := setup(t)
	manifests, err := filepath.Glob(filepath.Join(templatesFolder, "*", application.ManifestName))
	require.NoError(t, err)
	assert.Len(t, manifests, 6)
	for _, manifest := range manifests {
		folder := filepath.Dir(manifest)
		t.Run(filepath.Base(folder), func(t *testing.T) {
			t.Parallel()
			template, created, err := f.importer.Import(t.Context(), folder)
			require.NoError(t, err, folder)
			assert.True(t, created, folder)
			assert.NotEmpty(t, template.Colors)
			assert.GreaterOrEqual(t, len(template.Views), 4, folder)
			for _, view := range template.Views {
				for _, surface := range view.Surfaces {
					side, ok := template.Side(surface.Side)
					require.True(t, ok)
					squeeze, whole := f.checkSurface(t, side, surface)
					name := template.Key + " " + view.Name + " " + side.Name
					if !whole || side.Name == "around" {
						continue
					}
					switch {
					case view.Name == "front" || view.Name == "back":
						if side.Name == view.Name {
							assert.InDelta(t, 1, squeeze, 0.05, name)
						}
					case view.Kind == domain.ViewScene && (side.Name == "front" || side.Name == "back"):
						// Folds hang down, so they hide a part of the width and never of the height.
						assert.Greater(t, squeeze, 0.95, name)
						assert.Less(t, squeeze, 1.3, name)
					}
				}
			}
		})
	}
}

// checkSurface makes sure that the ink can only be where the template has the product, and near
// the print area. It returns how much higher than wide a square of the design looks in the middle
// of it, and whether the photo shows the whole print area.
func (f *fixture) checkSurface(t *testing.T, side domain.TemplateSide, surface domain.Surface) (float64, bool) {
	t.Helper()
	layer := func(name string) image.Image {
		object, err := f.store.Get(t.Context(), name)
		require.NoError(t, err)
		decoded, err := png.Decode(object)
		require.NoError(t, err)
		return decoded
	}
	mask, displacement := layer(surface.Mask), layer(surface.Displacement)
	corners := surface.PrintCorners
	at := func(u, v float64) (int, int) {
		const margin = 0.03
		u, v = margin+u*(1-2*margin), margin+v*(1-2*margin)
		return int(corners[0].X + u*(corners[1].X-corners[0].X) + v*(corners[3].X-corners[0].X)),
			int(corners[0].Y + u*(corners[1].Y-corners[0].Y) + v*(corners[3].Y-corners[0].Y))
	}
	covered := 0
	for u := 0.0; u <= 1; u += 0.25 {
		for v := 0.0; v <= 1; v += 0.25 {
			if _, _, _, alpha := mask.At(at(u, v)).RGBA(); alpha == 0xffff {
				covered++
			}
		}
	}
	const reach = 100
	x, y := at(0.5, 0.5)
	shift := func(x, y int) (float64, float64) {
		pixel, _ := color.RGBAModel.Convert(displacement.At(x, y)).(color.RGBA)
		return (float64(pixel.R) - 128) / 127 * surface.DisplacementPx,
			(float64(pixel.G) - 128) / 127 * surface.DisplacementPx
	}
	left, _ := shift(x-reach, y)
	right, _ := shift(x+reach, y)
	_, top := shift(x, y-reach)
	_, bottom := shift(x, y+reach)
	across := (2*reach + right - left) * side.PrintWidthMM / (corners[1].X - corners[0].X)
	down := (2*reach + bottom - top) * side.PrintHeightMM / (corners[3].Y - corners[0].Y)
	return across / down, covered == 25
}
