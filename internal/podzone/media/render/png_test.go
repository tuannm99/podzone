package render

import (
	"image"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

func TestDecodeDesign(t *testing.T) {
	t.Parallel()
	palette := image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.Transparent, color.White})
	palette.SetColorIndex(1, 1, 1)
	encoded, err := EncodePNG(palette)
	require.NoError(t, err)
	decoded, err := DecodeDesign(encoded)
	require.NoError(t, err)
	assert.IsType(t, &image.RGBA{}, decoded)
	assert.Equal(t, color.RGBA{R: 255, G: 255, B: 255, A: 255}, decoded.At(1, 1))
	assert.Equal(t, color.RGBA{}, decoded.At(0, 0))

	_, err = DecodeDesign(encoded[:len(encoded)-20])
	var invalid *design.InvalidError
	require.ErrorAs(t, err, &invalid)
}
