package render

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/vector"
)

// SampleSide is one side of a product that this project draws itself. It is for
// development and tests; merchants need photos.
type SampleSide struct {
	Base         *image.RGBA
	DarkBase     *image.RGBA
	Mask         *image.Gray
	Shading      *image.Gray
	Displacement *image.RGBA
}

// Everything is drawn in a square with sides of 1.
type (
	outline func(path *vector.Rasterizer, s float32)
	// surface gives the light at a point, and how far the design moves there, in steps of
	// the displacement layer: 127 is all of it.
	surface func(x, y float64) (light, shiftX, shiftY float64)

	// part is darker than the rest of the product, such as a collar or a pocket.
	part struct {
		shape  outline
		darker float64
	}

	// drawing is one side of a product.
	drawing struct {
		shape outline
		parts []part
		look  surface
		// wall is behind the product. The zero value is a light gray.
		wall color.RGBA
	}
)

var (
	sampleBackground = color.RGBA{R: 0xf3, G: 0xf4, B: 0xf6, A: 0xff}
	sampleDark       = [3]float64{30, 30, 33}
	// Center, direction in radians, width, length and depth of each fold.
	sampleFolds = [][6]float64{
		{0.33, 0.62, 1.25, 0.020, 0.16, 1.0},
		{0.66, 0.68, 1.95, 0.024, 0.18, 0.9},
		{0.45, 0.84, 1.45, 0.018, 0.12, 0.8},
		{0.58, 0.44, 0.55, 0.026, 0.13, 0.5},
		{0.38, 0.38, 2.65, 0.024, 0.12, 0.6},
		{0.19, 0.31, 0.95, 0.014, 0.08, 0.9},
		{0.81, 0.31, 2.20, 0.014, 0.08, 0.9},
	}
)

func (d drawing) draw(size int) SampleSide {
	bounds := image.Rect(0, 0, size, size)
	out := SampleSide{
		Base:         image.NewRGBA(bounds),
		DarkBase:     image.NewRGBA(bounds),
		Mask:         image.NewGray(bounds),
		Shading:      image.NewGray(bounds),
		Displacement: image.NewRGBA(bounds),
	}
	shape := fillShape(size, d.shape)
	parts := make([]*image.Alpha, 0, len(d.parts))
	for _, part := range d.parts {
		parts = append(parts, fillShape(size, part.shape))
	}
	wall := d.wall
	if wall.A == 0 {
		wall = sampleBackground
	}
	background := [3]float64{float64(wall.R), float64(wall.G), float64(wall.B)}
	inRows(size, func(from, to int) {
		for y := from; y < to; y++ {
			for x := range size {
				light, shiftX, shiftY := d.look(
					(float64(x)+0.5)/float64(size), (float64(y)+0.5)/float64(size),
				)
				light = min(1, max(0.6, light))
				covered := float64(shape.AlphaAt(x, y).A) / 255

				out.Mask.SetGray(x, y, color.Gray{Y: toByte(covered * 255)})
				out.Shading.SetGray(x, y, color.Gray{Y: toByte(light * 255)})
				out.Displacement.SetRGBA(x, y, color.RGBA{
					R: toByte(128 + shiftX), G: toByte(128 + shiftY), B: 128, A: 255,
				})
				fabric := light
				for index, part := range d.parts {
					fabric *= 1 - part.darker*float64(parts[index].AlphaAt(x, y).A)/255
				}
				var white, dark [3]uint8
				for channel, behind := range background {
					white[channel] = toByte(behind*(1-covered) + 252*fabric*covered)
					glow := sampleDark[channel] + 150*(fabric-0.85)
					dark[channel] = toByte(behind*(1-covered) + max(8, glow)*covered)
				}
				out.Base.SetRGBA(x, y, color.RGBA{R: white[0], G: white[1], B: white[2], A: 255})
				out.DarkBase.SetRGBA(x, y, color.RGBA{R: dark[0], G: dark[1], B: dark[2], A: 255})
			}
		}
	})
	return out
}

// cloth has folds, and gets darker to the sides.
func cloth(x, y float64) (light, shiftX, shiftY float64) {
	slopeX, slopeY := foldSlope(x, y)
	light = 0.95 - 0.055*slopeX - 0.035*slopeY - 0.10*math.Pow(math.Abs(x-0.5)*2, 3)
	return light, 100 * math.Tanh(slopeX), 100 * math.Tanh(slopeY)
}

// foldSlope is the slope of the fabric, about -1 to 1.
func foldSlope(x, y float64) (float64, float64) {
	var slopeX, slopeY float64
	for _, fold := range sampleFolds {
		sin, cos := math.Sincos(fold[2])
		along := (x-fold[0])*cos + (y-fold[1])*sin
		across := -(x-fold[0])*sin + (y-fold[1])*cos
		height := fold[5] * math.Exp(-across*across/(2*fold[3]*fold[3])-along*along/(2*fold[4]*fold[4]))
		slope := -across / fold[3] * height
		slopeX += -sin * slope
		slopeY += cos * slope
	}
	return slopeX, slopeY
}

func fillShape(size int, path outline) *image.Alpha {
	rasterizer := vector.NewRasterizer(size, size)
	path(rasterizer, float32(size))
	out := image.NewAlpha(image.Rect(0, 0, size, size))
	rasterizer.Draw(out, out.Rect, image.Opaque, image.Point{})
	return out
}

func shirtPath(neckDepth float64) outline {
	neck := float32(neckDepth)
	return func(path *vector.Rasterizer, s float32) {
		path.MoveTo(0.40*s, 0.095*s)
		path.CubeTo(0.42*s, neck*s, 0.58*s, neck*s, 0.60*s, 0.095*s)
		path.CubeTo(0.66*s, 0.115*s, 0.72*s, 0.13*s, 0.76*s, 0.16*s)
		path.CubeTo(0.82*s, 0.21*s, 0.88*s, 0.30*s, 0.925*s, 0.395*s)
		path.LineTo(0.80*s, 0.465*s)
		path.CubeTo(0.785*s, 0.43*s, 0.77*s, 0.40*s, 0.75*s, 0.375*s)
		path.CubeTo(0.755*s, 0.55*s, 0.755*s, 0.75*s, 0.765*s, 0.925*s)
		path.CubeTo(0.60*s, 0.945*s, 0.40*s, 0.945*s, 0.235*s, 0.925*s)
		path.CubeTo(0.245*s, 0.75*s, 0.245*s, 0.55*s, 0.25*s, 0.375*s)
		path.CubeTo(0.23*s, 0.40*s, 0.215*s, 0.43*s, 0.20*s, 0.465*s)
		path.LineTo(0.075*s, 0.395*s)
		path.CubeTo(0.12*s, 0.30*s, 0.18*s, 0.21*s, 0.24*s, 0.16*s)
		path.CubeTo(0.28*s, 0.13*s, 0.34*s, 0.115*s, 0.40*s, 0.095*s)
		path.ClosePath()
	}
}

func neckRing(neckDepth float64) outline {
	inner, outer := float32(neckDepth), float32(neckDepth)+0.035
	return func(path *vector.Rasterizer, s float32) {
		path.MoveTo(0.40*s, 0.095*s)
		path.CubeTo(0.42*s, inner*s, 0.58*s, inner*s, 0.60*s, 0.095*s)
		path.LineTo(0.622*s, 0.102*s)
		path.CubeTo(0.60*s, outer*s, 0.40*s, outer*s, 0.378*s, 0.102*s)
		path.ClosePath()
	}
}
