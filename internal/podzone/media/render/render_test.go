package render

import (
	"bytes"
	"encoding/json"
	"flag"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/draw"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

// go test ./internal/podzone/media/render -update writes the expected images again. Raise
// rendererVersion in package design with it.
var update = flag.Bool("update", false, "write the expected images")

const testPhotoSize = 400

var testArea = [4]design.Point{{X: 140, Y: 96}, {X: 260, Y: 96}, {X: 260, Y: 256}, {X: 140, Y: 256}}

var testSide = design.TemplateSide{Name: "front", WidthMM: 300, HeightMM: 400}

// markedDesign is red with one blue quarter at the top left, so that a turn shows.
func markedDesign(width, height int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			pixel := color.NRGBA{R: 255, A: 255}
			if x < width/2 && y < height/2 {
				pixel = color.NRGBA{B: 255, A: 255}
			}
			out.SetNRGBA(x, y, pixel)
		}
	}
	return out
}

func filled(c color.Color) image.Image {
	out := image.NewRGBA(image.Rect(0, 0, testPhotoSize, testPhotoSize))
	draw.Draw(out, out.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	return out
}

func whole(art image.Image) Art { return Art{Image: art, Size: art.Bounds().Size()} }

func plainPrint(corners [4]design.Point, art image.Image, placement design.Placement) PrintInput {
	return PrintInput{
		Side: testSide, Surface: design.Surface{Side: "front", Corners: corners}, Mask: filled(color.White),
		Displacement: filled(color.RGBA{R: 128, G: 128, B: 128, A: 255}),
		Picture:      whole(art), Placement: placement,
	}
}

func plainInput(prints ...PrintInput) Input {
	return Input{
		Base: filled(color.White), Mask: filled(color.White), Shading: filled(color.White), Prints: prints,
	}
}

func center(source *image.RGBA, matches func(color.RGBA) bool) (design.Point, int) {
	var sumX, sumY float64
	count := 0
	for y := range source.Rect.Dy() {
		for x := range source.Rect.Dx() {
			if matches(source.RGBAAt(x, y)) {
				sumX += float64(x) + 0.5
				sumY += float64(y) + 0.5
				count++
			}
		}
	}
	return design.Point{X: sumX / float64(count), Y: sumY / float64(count)}, count
}

func isBlue(c color.RGBA) bool { return c.B > 128 && c.R < 128 && c.A > 128 }
func isRed(c color.RGBA) bool  { return c.R > 128 && c.B < 128 && c.G < 128 && c.A > 128 }

// Acceptance criterion 2 of PZEP-0026.
func TestMockupAndPrintFileShowTheSamePlacement(t *testing.T) {
	t.Parallel()
	inPerspective := [4]design.Point{{X: 120, Y: 90}, {X: 270, Y: 110}, {X: 250, Y: 290}, {X: 135, Y: 270}}
	for name, corners := range map[string][4]design.Point{"flat": testArea, "in perspective": inPerspective} {
		for _, placement := range []design.Placement{
			{CenterXMM: 150, CenterYMM: 200, WidthMM: 200},
			{CenterXMM: 90, CenterYMM: 130, WidthMM: 120, RotationDegrees: 30},
			{CenterXMM: 210, CenterYMM: 300, WidthMM: 100, RotationDegrees: -90},
		} {
			art := markedDesign(800, 400)
			printed := Print(whole(art), placement, testSide)
			mockup, err := Mockup(plainInput(plainPrint(corners, art, placement)))
			require.NoError(t, err)

			// Where the middle of the blue quarter belongs, in millimeters.
			sin, cos := math.Sincos(placement.RotationDegrees * math.Pi / 180)
			offsetX, offsetY := -placement.WidthMM/4, -placement.WidthMM/8
			want := design.Point{
				X: placement.CenterXMM + offsetX*cos - offsetY*sin,
				Y: placement.CenterYMM + offsetX*sin + offsetY*cos,
			}
			blue, count := center(printed, isBlue)
			require.Positive(t, count)
			assert.InDelta(t, want.X, blue.X/design.PrintDPI*mmPerInch, 0.3, name)
			assert.InDelta(t, want.Y, blue.Y/design.PrintDPI*mmPerInch, 0.3, name)

			// In perspective the middle of a shape moves, so compare the pixels.
			toArea, err := quadToUnitSquare(corners)
			require.NoError(t, err)
			wrong := 0
			for y := range testPhotoSize {
				for x := range testPhotoSize {
					u, v := toArea.apply(float64(x)+0.5, float64(y)+0.5)
					if u < 0 || v < 0 || u >= 1 || v >= 1 {
						assert.Equal(t, color.RGBA{R: 255, G: 255, B: 255, A: 255}, withoutEdge(mockup, x, y, u, v))
						continue
					}
					ink := printed.RGBAAt(int(u*float64(printed.Rect.Dx())), int(v*float64(printed.Rect.Dy())))
					shown := mockup.RGBAAt(x, y)
					if isBlue(ink) != isBlue(shown) || isRed(ink) != isRed(shown) {
						wrong++
					}
				}
			}
			// Only pixels on an edge may differ: less than 1% of the area's width around it.
			_, blueCount := center(mockup, isBlue)
			_, redCount := center(mockup, isRed)
			edge := 6 * math.Sqrt(float64(blueCount+redCount))
			assert.Less(t, float64(wrong), edge, "%s %+v", name, placement)
		}
	}
}

// withoutEdge is white for the soft edge just outside the print area.
func withoutEdge(source *image.RGBA, x, y int, u, v float64) color.RGBA {
	const soft = 0.02
	if u > -soft && v > -soft && u < 1+soft && v < 1+soft {
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
	return source.RGBAAt(x, y)
}

// Acceptance criterion 3.
func TestPrintFile(t *testing.T) {
	t.Parallel()
	side := testSide
	side.WidthMM, side.HeightMM = 254, 127
	// The design hangs over the right edge and is cut there.
	placement := design.Placement{CenterXMM: 254, CenterYMM: 63.5, WidthMM: 50.8}
	encoded, err := EncodePrintFile(Print(whole(markedDesign(600, 600)), placement, side))
	require.NoError(t, err)

	decoded, err := png.Decode(bytes.NewReader(encoded))
	require.NoError(t, err)
	assert.Equal(t, image.Rect(0, 0, 3000, 1500), decoded.Bounds())
	alphaAt := func(x, y int) uint32 { _, _, _, a := decoded.At(x, y).RGBA(); return a }
	assert.Zero(t, alphaAt(0, 0))
	assert.Zero(t, alphaAt(2690, 750))
	assert.Equal(t, uint32(0xffff), alphaAt(2710, 750))
	assert.Equal(t, uint32(0xffff), alphaAt(2999, 750))
	assert.Zero(t, alphaAt(2999, 440))

	density := bytes.Index(encoded, []byte("pHYs"))
	require.Positive(t, density)
	// 11811 pixels for each meter are 300 for each inch.
	assert.Equal(t, []byte{0, 0, 0x2e, 0x23, 0, 0, 0x2e, 0x23, 1}, encoded[density+4:density+13])
	assert.True(t, bytes.Contains(encoded, []byte("sRGB")))
}

func TestMockupLayers(t *testing.T) {
	t.Parallel()
	art := markedDesign(300, 400)
	full := design.Placement{CenterXMM: 150, CenterYMM: 200, WidthMM: 300}
	inside := image.Pt(220, 220)

	input := plainInput(plainPrint(testArea, art, full))
	input.Tint = &[3]uint8{0, 128, 0}
	mask := image.NewNRGBA(image.Rect(0, 0, testPhotoSize, testPhotoSize))
	for y := range testPhotoSize {
		for x := 100; x < 240; x++ {
			mask.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	input.Mask, input.Prints[0].Mask = mask, mask
	shading := image.NewGray(image.Rect(0, 0, testPhotoSize, testPhotoSize))
	for index := range shading.Pix {
		shading.Pix[index] = 102
	}
	input.Shading = shading
	out, err := Mockup(input)
	require.NoError(t, err)
	assert.Equal(t, color.RGBA{R: 255, G: 255, B: 255, A: 255}, out.RGBAAt(50, 50), "background keeps its color")
	assert.Equal(t, color.RGBA{G: 128, A: 255}, out.RGBAAt(120, 300), "garment is tinted")
	assert.Equal(t, color.RGBA{R: 102, A: 255}, out.RGBAAt(inside.X, inside.Y), "design is shaded")
	assert.Equal(t, color.RGBA{R: 255, G: 255, B: 255, A: 255}, out.RGBAAt(250, 220), "design is cut at the mask")

	// The map says 10 pixels to the right, so the design appears 10 pixels to the left.
	input = plainInput(plainPrint(testArea, art, full))
	input.Prints[0].Surface.DisplacementPx = 10
	shifted := image.NewRGBA(image.Rect(0, 0, testPhotoSize, testPhotoSize))
	for y := range testPhotoSize {
		for x := range testPhotoSize {
			shifted.SetRGBA(x, y, color.RGBA{R: 255, G: 128, A: 255})
		}
	}
	input.Prints[0].Displacement = shifted
	out, err = Mockup(input)
	require.NoError(t, err)
	assert.True(t, isBlue(out.RGBAAt(132, 120)))
	assert.False(t, isRed(out.RGBAAt(252, 220)))

	input.Shading = image.NewGray(image.Rect(0, 0, 10, 10))
	_, err = Mockup(input)
	require.Error(t, err)
}

// Acceptance criterion 1 of slice 2 of PZEP-0028.
func TestAPhotoShowsTwoPrints(t *testing.T) {
	t.Parallel()
	sleeve := [4]design.Point{{X: 300, Y: 100}, {X: 360, Y: 100}, {X: 360, Y: 180}, {X: 300, Y: 180}}
	full := design.Placement{CenterXMM: 150, CenterYMM: 200, WidthMM: 300}
	half := image.NewNRGBA(image.Rect(0, 0, testPhotoSize, testPhotoSize))
	draw.Draw(half, image.Rect(0, 0, 330, testPhotoSize), image.Opaque, image.Point{}, draw.Src)
	second := plainPrint(sleeve, markedDesign(300, 400), full)
	second.Mask = half
	input := plainInput(plainPrint(testArea, markedDesign(300, 400), full), second)
	input.Tint = &[3]uint8{0, 128, 0}
	out, err := Mockup(input)
	require.NoError(t, err)
	assert.True(t, isBlue(out.RGBAAt(150, 120)))
	assert.True(t, isBlue(out.RGBAAt(310, 110)))
	assert.True(t, isRed(out.RGBAAt(310, 170)))
	assert.Equal(t, color.RGBA{G: 128, A: 255}, out.RGBAAt(280, 140), "one tint between them")
	assert.Equal(t, color.RGBA{G: 128, A: 255}, out.RGBAAt(345, 140), "each print has a mask of its own")
}

// A close-up draws only what it shows, and that must be what the whole design has there.
func TestACloseUpIsAPartOfTheDesign(t *testing.T) {
	t.Parallel()
	const zoom = 6
	art := markedDesign(900, 1200)
	placement := design.Placement{CenterXMM: 140, CenterYMM: 190, WidthMM: 260, RotationDegrees: 20}
	corners := testArea
	for index := range corners {
		corners[index].X = 200 + (corners[index].X-200)*zoom
		corners[index].Y = 200 + (corners[index].Y-200)*zoom
	}
	shown := plainPrint(corners, art, placement)
	closeUp, err := Mockup(plainInput(shown))
	require.NoError(t, err)

	printed := Print(whole(art), placement, testSide)
	different := 0
	for y := range testPhotoSize {
		for x := range testPhotoSize {
			u := (float64(x) + 0.5 - corners[0].X) / (corners[1].X - corners[0].X)
			v := (float64(y) + 0.5 - corners[0].Y) / (corners[3].Y - corners[0].Y)
			ink := printed.RGBAAt(int(u*float64(printed.Rect.Dx())), int(v*float64(printed.Rect.Dy())))
			got := closeUp.RGBAAt(x, y)
			if isBlue(ink) != isBlue(got) || isRed(ink) != isRed(got) {
				different++
			}
		}
	}
	assert.Less(t, different, 4*testPhotoSize, "only edges differ")
	whole := flatSize(shown.Surface)
	assert.Equal(t, image.Pt(120*zoom*3/2, 160*zoom*3/2), whole)

	shown.Surface.Corners[0].X -= 1e5
	shown.Surface.Corners[3].X -= 1e5
	shown.Mask = image.NewNRGBA(image.Rect(0, 0, testPhotoSize, testPhotoSize))
	_, err = Mockup(plainInput(shown))
	require.NoError(t, err, "a print that does not show")
}

// The layers of the T-shirt, in the size that merchants get.
func shirtInput(t *testing.T) Input {
	t.Helper()
	const folder = "../../../../deployments/mockup-templates/t-shirt/"
	layer := func(name string) image.Image {
		data, err := os.ReadFile(folder + name)
		require.NoError(t, err)
		decoded, _, err := image.Decode(bytes.NewReader(data))
		require.NoError(t, err)
		return decoded
	}
	alpha := func(name string) image.Image {
		gray := layer(name)
		mask := image.NewNRGBA(gray.Bounds())
		for y := range mask.Rect.Dy() {
			for x := range mask.Rect.Dx() {
				value, _, _, _ := gray.At(x, y).RGBA()
				mask.SetNRGBA(x, y, color.NRGBA{A: uint8(value >> 8)})
			}
		}
		return mask
	}
	var manifest struct {
		Views []struct {
			Name     string `json:"name"`
			Surfaces []struct {
				Side           string          `json:"side"`
				Corners        [4]design.Point `json:"corners"`
				DisplacementPx float64         `json:"displacementPx"`
			} `json:"surfaces"`
		} `json:"views"`
	}
	data, err := os.ReadFile(folder + "manifest.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &manifest))
	front := manifest.Views[0].Surfaces[0]
	require.Equal(t, "front", front.Side)

	return Input{
		Base: layer("front-base.jpg"), Mask: alpha("front-mask.png"), Shading: layer("front-shading.jpg"),
		Prints: []PrintInput{{
			Side:    design.TemplateSide{Name: "front", WidthMM: 304.8, HeightMM: 406.4},
			Surface: design.Surface{Corners: front.Corners, DisplacementPx: front.DisplacementPx},
			Mask:    alpha("front-front-area.png"), Displacement: layer("front-front-displacement.png"),
		}},
	}
}

func TestMockupOfTheShirtLooksAsExpected(t *testing.T) {
	t.Parallel()
	input := shirtInput(t)
	input.Tint = &[3]uint8{0xb3, 0x20, 0x2c}
	input.Prints[0].Picture = whole(markedDesign(1200, 1200))
	input.Prints[0].Placement = design.Placement{CenterXMM: 152, CenterYMM: 175, WidthMM: 220, RotationDegrees: 12}
	full, err := Mockup(input)
	require.NoError(t, err)
	out := image.NewRGBA(image.Rect(0, 0, testPhotoSize, testPhotoSize))
	draw.BiLinear.Scale(out, out.Rect, full, full.Rect, draw.Src, nil)

	const path = "testdata/red-shirt.png"
	if *update {
		encoded, err := EncodePNG(out)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, encoded, 0o600))
	}
	expected, err := os.ReadFile(path)
	require.NoError(t, err)
	want, err := png.Decode(bytes.NewReader(expected))
	require.NoError(t, err)
	different := 0
	stored := toRGBA(want)
	for index, value := range out.Pix {
		if math.Abs(float64(value)-float64(stored.Pix[index])) > 8 {
			different++
		}
	}
	assert.Less(t, different, len(out.Pix)/1000)
}

func TestThePixelsThatAreNeeded(t *testing.T) {
	t.Parallel()
	surface := design.Surface{Corners: testArea}
	placement := design.Placement{WidthMM: 300}
	assert.InDelta(t, 3543, PrintWidth(placement, testSide), 1)
	assert.Less(t, MockupWidth(placement, testSide, surface), 2000.0)
	surface.Corners = [4]design.Point{{}, {X: 2000}, {X: 2000, Y: 2000}, {Y: 2000}}
	assert.Greater(t, MockupWidth(placement, testSide, surface), 2000.0)
}

// A part of a picture prints like all of it.
func TestAPartIsEnough(t *testing.T) {
	t.Parallel()
	art := markedDesign(3000, 2000)
	for at := range art.Pix {
		if at%4 == 1 {
			art.Pix[at] = byte(at / 37)
		}
	}
	side := testSide
	side.WidthMM, side.HeightMM = 60, 80
	for _, placement := range []design.Placement{
		{CenterXMM: 30, CenterYMM: 40, WidthMM: 150},
		{CenterXMM: 70, CenterYMM: 10, WidthMM: 150, RotationDegrees: 25},
		{CenterXMM: 0, CenterYMM: 90, WidthMM: 400, RotationDegrees: -100},
		{CenterXMM: 30, CenterYMM: 40, WidthMM: 20, RotationDegrees: 45},
	} {
		part := PartOf(art.Rect.Size(), placement, side)
		if placement.WidthMM == 20 {
			assert.Equal(t, art.Rect, part)
		} else {
			assert.Less(t, part.Dx()*part.Dy(), 3000*2000*3/4)
		}
		cut := image.NewRGBA(part)
		draw.Draw(cut, part, art, part.Min, draw.Src)
		all := image.NewRGBA(art.Rect)
		draw.Draw(all, all.Rect, art, image.Point{}, draw.Src)
		want := Print(whole(all), placement, side)
		got := Print(Art{Image: cut, Size: art.Rect.Size()}, placement, side)
		assert.True(t, bytes.Equal(want.Pix, got.Pix), "%+v", placement)
	}
	// Nothing of it is on the side.
	assert.True(t, PartOf(art.Rect.Size(), design.Placement{CenterXMM: 900, WidthMM: 20}, side).Empty())
}
