package render

import (
	"errors"
	"image"
	"math"
	"runtime"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"

	"github.com/tuannm99/podzone/internal/mockup/domain"
)

const (
	PrintDPI  = 300
	mmPerInch = 25.4

	previewSize = 2000
	// The flat design has more pixels than its place in the photo, to stay sharp.
	flatOversampling = 1.5
)

type Renderer struct{}

var _ domain.Renderer = Renderer{}

func New() Renderer { return Renderer{} }

// PrintSize is the size of the print file in pixels.
func PrintSize(side domain.TemplateSide) image.Point {
	return image.Pt(
		int(math.Round(side.PrintWidthMM/mmPerInch*PrintDPI)),
		int(math.Round(side.PrintHeightMM/mmPerInch*PrintDPI)),
	)
}

// Print draws the design at its place on a transparent print area.
func (Renderer) Print(design image.Image, placement domain.Placement, side domain.TemplateSide) *image.RGBA {
	return placeFlat(design, placement, side, PrintSize(side))
}

// Preview makes a copy that is small enough for a browser.
func Preview(design image.Image) *image.RGBA {
	bounds := design.Bounds()
	scale := min(1, previewSize/float64(max(bounds.Dx(), bounds.Dy())))
	out := image.NewRGBA(image.Rect(
		0, 0,
		max(1, int(math.Round(float64(bounds.Dx())*scale))),
		max(1, int(math.Round(float64(bounds.Dy())*scale))),
	))
	transform(out, f64.Aff3{
		float64(out.Rect.Dx()) / float64(bounds.Dx()), 0, 0,
		0, float64(out.Rect.Dy()) / float64(bounds.Dy()), 0,
	}, design, draw.BiLinear)
	return out
}

func placeFlat(
	design image.Image,
	placement domain.Placement,
	side domain.TemplateSide,
	size image.Point,
) *image.RGBA {
	bounds := design.Bounds()
	width, height := float64(bounds.Dx()), float64(bounds.Dy())
	pixelsPerMMX := float64(size.X) / side.PrintWidthMM
	pixelsPerMMY := float64(size.Y) / side.PrintHeightMM
	mmPerPixel := placement.WidthMM / width
	sin, cos := math.Sincos(placement.RotationDegrees * math.Pi / 180)

	// Center of the design to the origin, scale, turn, move to its place.
	a, b := cos*mmPerPixel, -sin*mmPerPixel
	c, d := sin*mmPerPixel, cos*mmPerPixel
	matrix := f64.Aff3{
		a * pixelsPerMMX, b * pixelsPerMMX,
		(placement.CenterXMM - a*width/2 - b*height/2) * pixelsPerMMX,
		c * pixelsPerMMY, d * pixelsPerMMY,
		(placement.CenterYMM - c*width/2 - d*height/2) * pixelsPerMMY,
	}
	out := image.NewRGBA(image.Rectangle{Max: size})
	transform(out, matrix, design, draw.CatmullRom)
	return out
}

// transform draws the source on several processors. Its matrix takes the top left
// corner of the source as the origin.
func transform(out *image.RGBA, matrix f64.Aff3, source image.Image, kernel draw.Interpolator) {
	bounds := source.Bounds()
	matrix[2] -= matrix[0]*float64(bounds.Min.X) + matrix[1]*float64(bounds.Min.Y)
	matrix[5] -= matrix[3]*float64(bounds.Min.X) + matrix[4]*float64(bounds.Min.Y)
	inRows(out.Rect.Dy(), func(from, to int) {
		band, _ := out.SubImage(image.Rect(0, from, out.Rect.Dx(), to)).(*image.RGBA)
		kernel.Transform(band, matrix, source, bounds, draw.Src, nil)
	})
}

func inRows(rows int, work func(from, to int)) {
	workers := min(runtime.GOMAXPROCS(0), max(rows, 1))
	var group sync.WaitGroup
	for index := range workers {
		group.Go(func() { work(rows*index/workers, rows*(index+1)/workers) })
	}
	group.Wait()
}

// Mockup puts the design on the photo: tint, place, bend, shade, cut.
func (Renderer) Mockup(input domain.MockupInput) (*image.RGBA, error) {
	side := input.Side
	out := cloneRGBA(input.Base)
	size := out.Rect.Size()
	layers := []image.Image{input.Mask, input.Shading, input.Displacement}
	for _, layer := range layers {
		if layer.Bounds().Size() != size {
			return nil, errors.New("the layers of the template have different sizes")
		}
	}
	toArea, err := quadToUnitSquare(side.PrintCorners)
	if err != nil {
		return nil, err
	}
	mask, shading, displacement := toRGBA(input.Mask), toRGBA(input.Shading), toRGBA(input.Displacement)
	flat := placeFlat(input.Design, input.Placement, side, flatSize(side))
	flatWidth, flatHeight := float64(flat.Rect.Dx()), float64(flat.Rect.Dy())

	inRows(size.Y, func(from, to int) {
		for y := from; y < to; y++ {
			for x := range size.X {
				at := out.PixOffset(x, y)
				garment := float64(mask.Pix[at+3]) / 255
				if garment == 0 {
					continue
				}
				pixel := out.Pix[at : at+3 : at+3]
				if input.Tint != nil {
					for channel, tint := range input.Tint {
						value := float64(pixel[channel])
						pixel[channel] = toByte(value * (1 - garment + garment*float64(tint)/255))
					}
				}
				shiftX := (float64(displacement.Pix[at]) - 128) / 127 * side.DisplacementPx
				shiftY := (float64(displacement.Pix[at+1]) - 128) / 127 * side.DisplacementPx
				u, v := toArea.apply(float64(x)+0.5+shiftX, float64(y)+0.5+shiftY)
				ink := sample(flat, u*flatWidth, v*flatHeight)
				if ink[3] == 0 {
					continue
				}
				light := float64(shading.Pix[at]) / 255
				for channel := range pixel {
					behind := float64(pixel[channel]) * (1 - ink[3]/255*garment)
					pixel[channel] = toByte(behind + ink[channel]*light*garment)
				}
			}
		}
	})
	return out, nil
}

func flatSize(side domain.TemplateSide) image.Point {
	corners := side.PrintCorners
	width := max(distance(corners[0], corners[1]), distance(corners[3], corners[2]))
	height := max(distance(corners[0], corners[3]), distance(corners[1], corners[2]))
	return image.Pt(int(math.Ceil(width*flatOversampling)), int(math.Ceil(height*flatOversampling)))
}

// PreviewIsEnough tells whether a mockup may use the preview instead of the design.
func PreviewIsEnough(design domain.DesignImage, placement domain.Placement, side domain.TemplateSide) bool {
	needed := placement.WidthMM / side.PrintWidthMM * float64(flatSize(side).X)
	return design.PreviewWidth == design.Width || float64(design.PreviewWidth) >= needed
}

// sample reads between pixels. Outside the image is transparent, so edges are soft.
func sample(source *image.RGBA, x, y float64) [4]float64 {
	x, y = x-0.5, y-0.5
	width, height := source.Rect.Dx(), source.Rect.Dy()
	if !(x > -1 && y > -1 && x < float64(width) && y < float64(height)) {
		return [4]float64{}
	}
	left, top := int(math.Floor(x)), int(math.Floor(y))
	partX, partY := x-float64(left), y-float64(top)
	var out [4]float64
	for _, corner := range [4]struct {
		x, y   int
		weight float64
	}{
		{left, top, (1 - partX) * (1 - partY)},
		{left + 1, top, partX * (1 - partY)},
		{left, top + 1, (1 - partX) * partY},
		{left + 1, top + 1, partX * partY},
	} {
		if corner.x < 0 || corner.y < 0 || corner.x >= width || corner.y >= height {
			continue
		}
		at := source.PixOffset(corner.x, corner.y)
		for channel := range out {
			out[channel] += float64(source.Pix[at+channel]) * corner.weight
		}
	}
	return out
}

// projection is a 3 by 3 matrix, row by row.
type projection [9]float64

func (p projection) apply(x, y float64) (float64, float64) {
	w := p[6]*x + p[7]*y + p[8]
	return (p[0]*x + p[1]*y + p[2]) / w, (p[3]*x + p[4]*y + p[5]) / w
}

// quadToUnitSquare maps the corners to (0,0), (1,0), (1,1) and (0,1).
func quadToUnitSquare(corners [4]domain.Point) (projection, error) {
	p0, p1, p2, p3 := corners[0], corners[1], corners[2], corners[3]
	sumX, sumY := p0.X-p1.X+p2.X-p3.X, p0.Y-p1.Y+p2.Y-p3.Y
	dx1, dy1 := p1.X-p2.X, p1.Y-p2.Y
	dx2, dy2 := p3.X-p2.X, p3.Y-p2.Y
	area := dx1*dy2 - dx2*dy1
	if math.Abs(area) < 1e-9 {
		return projection{}, errors.New("the print area has no surface")
	}
	g := (sumX*dy2 - dx2*sumY) / area
	h := (dx1*sumY - sumX*dy1) / area
	m := projection{
		p1.X - p0.X + g*p1.X, p3.X - p0.X + h*p3.X, p0.X,
		p1.Y - p0.Y + g*p1.Y, p3.Y - p0.Y + h*p3.Y, p0.Y,
		g, h, 1,
	}
	// The inverse, up to a factor that apply divides out.
	inverse := projection{
		m[4]*m[8] - m[5]*m[7], m[2]*m[7] - m[1]*m[8], m[1]*m[5] - m[2]*m[4],
		m[5]*m[6] - m[3]*m[8], m[0]*m[8] - m[2]*m[6], m[2]*m[3] - m[0]*m[5],
		m[3]*m[7] - m[4]*m[6], m[1]*m[6] - m[0]*m[7], m[0]*m[4] - m[1]*m[3],
	}
	return inverse, nil
}

func cloneRGBA(source image.Image) *image.RGBA {
	bounds := source.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(out, out.Rect, source, bounds.Min, draw.Src)
	return out
}

func distance(a, b domain.Point) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

func toByte(value float64) uint8 { return uint8(min(255, max(0, value+0.5))) }
