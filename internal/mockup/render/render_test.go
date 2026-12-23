package render

import (
	"bytes"
	"flag"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/mockup/domain"
)

// go test ./internal/mockup/render -update writes the expected images again. Raise
// domain.RendererVersion with it.
var update = flag.Bool("update", false, "write the expected images")

const testPhotoSize = 400

var testArea = [4]domain.Point{{X: 140, Y: 96}, {X: 260, Y: 96}, {X: 260, Y: 256}, {X: 140, Y: 256}}

func testSide(corners [4]domain.Point) domain.TemplateSide {
	return domain.TemplateSide{
		Name: "front", ImageWidth: testPhotoSize, ImageHeight: testPhotoSize,
		PrintCorners: corners, PrintWidthMM: 300, PrintHeightMM: 400,
	}
}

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

func plainInput(side domain.TemplateSide, design image.Image, placement domain.Placement) domain.MockupInput {
	fill := func(c color.Color) image.Image {
		out := image.NewRGBA(image.Rect(0, 0, testPhotoSize, testPhotoSize))
		for y := range testPhotoSize {
			for x := range testPhotoSize {
				out.Set(x, y, c)
			}
		}
		return out
	}
	return domain.MockupInput{
		Side: side, Base: fill(color.White), Mask: fill(color.White), Shading: fill(color.White),
		Displacement: fill(color.RGBA{R: 128, G: 128, B: 128, A: 255}),
		Design:       design, Placement: placement,
	}
}

func center(source *image.RGBA, matches func(color.RGBA) bool) (domain.Point, int) {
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
	return domain.Point{X: sumX / float64(count), Y: sumY / float64(count)}, count
}

func isBlue(c color.RGBA) bool { return c.B > 128 && c.R < 128 && c.A > 128 }
func isRed(c color.RGBA) bool  { return c.R > 128 && c.B < 128 && c.G < 128 && c.A > 128 }

// Acceptance criterion 2 of PZEP-0026.
func TestMockupAndPrintFileShowTheSamePlacement(t *testing.T) {
	t.Parallel()
	inPerspective := [4]domain.Point{{X: 120, Y: 90}, {X: 270, Y: 110}, {X: 250, Y: 290}, {X: 135, Y: 270}}
	for name, corners := range map[string][4]domain.Point{"flat": testArea, "in perspective": inPerspective} {
		for _, placement := range []domain.Placement{
			{CenterXMM: 150, CenterYMM: 200, WidthMM: 200},
			{CenterXMM: 90, CenterYMM: 130, WidthMM: 120, RotationDegrees: 30},
			{CenterXMM: 210, CenterYMM: 300, WidthMM: 100, RotationDegrees: -90},
		} {
			side := testSide(corners)
			design := markedDesign(800, 400)
			printed := New().Print(design, placement, side)
			mockup, err := New().Mockup(plainInput(side, design, placement))
			require.NoError(t, err)

			// Where the middle of the blue quarter belongs, in millimeters.
			sin, cos := math.Sincos(placement.RotationDegrees * math.Pi / 180)
			offsetX, offsetY := -placement.WidthMM/4, -placement.WidthMM/8
			want := domain.Point{
				X: placement.CenterXMM + offsetX*cos - offsetY*sin,
				Y: placement.CenterYMM + offsetX*sin + offsetY*cos,
			}
			blue, count := center(printed, isBlue)
			require.Positive(t, count)
			assert.InDelta(t, want.X, blue.X/PrintDPI*mmPerInch, 0.3, name)
			assert.InDelta(t, want.Y, blue.Y/PrintDPI*mmPerInch, 0.3, name)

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
	side := testSide(testArea)
	side.PrintWidthMM, side.PrintHeightMM = 254, 127
	// The design hangs over the right edge and is cut there.
	placement := domain.Placement{CenterXMM: 254, CenterYMM: 63.5, WidthMM: 50.8}
	encoded, err := EncodePrintFile(New().Print(markedDesign(600, 600), placement, side))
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
	_, err = InspectPNG(encoded)
	require.NoError(t, err)
}

func TestMockupLayers(t *testing.T) {
	t.Parallel()
	side := testSide(testArea)
	design := markedDesign(300, 400)
	full := domain.Placement{CenterXMM: 150, CenterYMM: 200, WidthMM: 300}
	inside := image.Pt(220, 220)

	input := plainInput(side, design, full)
	input.Tint = &[3]uint8{0, 128, 0}
	mask := image.NewNRGBA(image.Rect(0, 0, testPhotoSize, testPhotoSize))
	for y := range testPhotoSize {
		for x := 100; x < 240; x++ {
			mask.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	input.Mask = mask
	shading := image.NewGray(image.Rect(0, 0, testPhotoSize, testPhotoSize))
	for index := range shading.Pix {
		shading.Pix[index] = 102
	}
	input.Shading = shading
	out, err := New().Mockup(input)
	require.NoError(t, err)
	assert.Equal(t, color.RGBA{R: 255, G: 255, B: 255, A: 255}, out.RGBAAt(50, 50), "background keeps its color")
	assert.Equal(t, color.RGBA{G: 128, A: 255}, out.RGBAAt(120, 300), "garment is tinted")
	assert.Equal(t, color.RGBA{R: 102, A: 255}, out.RGBAAt(inside.X, inside.Y), "design is shaded")
	assert.Equal(t, color.RGBA{R: 255, G: 255, B: 255, A: 255}, out.RGBAAt(250, 220), "design is cut at the mask")

	// The map says 10 pixels to the right, so the design appears 10 pixels to the left.
	input = plainInput(side, design, full)
	side.DisplacementPx = 10
	input.Side = side
	shifted := image.NewRGBA(image.Rect(0, 0, testPhotoSize, testPhotoSize))
	for y := range testPhotoSize {
		for x := range testPhotoSize {
			shifted.SetRGBA(x, y, color.RGBA{R: 255, G: 128, A: 255})
		}
	}
	input.Displacement = shifted
	out, err = New().Mockup(input)
	require.NoError(t, err)
	assert.True(t, isBlue(out.RGBAAt(132, 120)))
	assert.False(t, isRed(out.RGBAAt(252, 220)))

	input.Shading = image.NewGray(image.Rect(0, 0, 10, 10))
	_, err = New().Mockup(input)
	require.Error(t, err)
}

func TestMockupOfTheDrawnShirtLooksAsExpected(t *testing.T) {
	t.Parallel()
	drawn := SampleProducts()[0].Sides[0].Draw(testPhotoSize)
	mask := image.NewNRGBA(drawn.Mask.Rect)
	for index, value := range drawn.Mask.Pix {
		mask.Pix[index*4+3] = value
	}
	side := testSide(testArea)
	side.DisplacementPx = 3
	out, err := New().Mockup(domain.MockupInput{
		Side: side, Base: drawn.Base, Tint: &[3]uint8{0xb3, 0x20, 0x2c}, Mask: mask, Shading: drawn.Shading,
		Displacement: drawn.Displacement, Design: markedDesign(400, 400),
		Placement: domain.Placement{CenterXMM: 150, CenterYMM: 170, WidthMM: 220, RotationDegrees: 12},
	})
	require.NoError(t, err)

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

func TestPreview(t *testing.T) {
	t.Parallel()
	small := Preview(markedDesign(30, 20))
	assert.Equal(t, image.Pt(30, 20), small.Rect.Size())
	assert.Equal(t, color.RGBA{B: 255, A: 255}, small.RGBAAt(0, 0))
	assert.Equal(t, image.Pt(2000, 1), Preview(markedDesign(4000, 1)).Rect.Size())

	side := testSide(testArea)
	image := domain.DesignImage{Width: 5000, PreviewWidth: 2000}
	assert.True(t, PreviewIsEnough(image, domain.Placement{WidthMM: 300}, side))
	side.PrintCorners = [4]domain.Point{{}, {X: 2000}, {X: 2000, Y: 2000}, {Y: 2000}}
	assert.False(t, PreviewIsEnough(image, domain.Placement{WidthMM: 300}, side))
}

func TestSampleProducts(t *testing.T) {
	t.Parallel()
	keys := map[string]bool{}
	for _, product := range SampleProducts() {
		assert.False(t, keys[product.Key], product.Key)
		keys[product.Key] = true
		for _, side := range product.Sides {
			name := product.Key + " " + side.Name
			drawn := side.Draw(testPhotoSize)
			left, top := side.Area[0].X, side.Area[0].Y
			right, bottom := side.Area[2].X, side.Area[2].Y

			// The print area is on the product.
			for _, x := range []float64{left + 0.01, (left + right) / 2, right - 0.01} {
				for _, y := range []float64{top + 0.01, (top + bottom) / 2, bottom - 0.01} {
					at := drawn.Mask.GrayAt(int(x*testPhotoSize), int(y*testPhotoSize))
					assert.Equal(t, uint8(255), at.Y, "%s at %.2f %.2f", name, x, y)
				}
			}
			// A square of the design is a square on the product.
			width := right - left
			if product.ProductType == "Mug" {
				width = mugPrint
			}
			assert.InDelta(t, side.WidthMM/side.HeightMM, width/(bottom-top), 0.005, name)
		}
	}
	assert.Len(t, keys, 6)
}

// The middle of the mug shows a design as large as the print says, not wider or narrower.
func TestDesignWrapsAroundTheDrawnMug(t *testing.T) {
	t.Parallel()
	const step = 0.001
	shiftAt := func(x float64) float64 {
		_, shift, _ := cylinder(x, 0.5)
		return x + shift/127*mugShift/1000
	}
	assert.InDelta(t, 0.5, shiftAt(0.5), 1e-9)
	assert.InDelta(t, mugLeft+mugMargin, shiftAt(mugLeft+mugMargin), 1e-9)
	assert.InDelta(t, mugRight-mugMargin, shiftAt(mugRight-mugMargin), 1e-9)
	middle := (shiftAt(0.5+step) - shiftAt(0.5-step)) / (2 * step)
	assert.InDelta(t, 2*mugHalfArea/mugPrint, middle, 0.001)
}
