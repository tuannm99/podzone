package render

import (
	"errors"
	"image"
	"math"
	"runtime"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

const (
	mmPerInch = 25.4

	// The flat design has more pixels than its place in the photo, to stay sharp.
	flatOversampling = 1.5
)

// Input is a photo of the product and what goes on it. Its images have the same size.
type Input struct {
	Base image.Image
	// Tint is nil when the base photo already has the color.
	Tint    *[3]uint8
	Mask    image.Image
	Shading image.Image
	Prints  []PrintInput
}

// PrintInput is one picture on one place of the photo.
type PrintInput struct {
	Side         design.TemplateSide
	Surface      design.Surface
	Mask         image.Image
	Displacement image.Image
	Picture      Art
	Placement    design.Placement
}

// Art is a picture, or the part of it that is needed. The bounds of the image are those of the part.
type Art struct {
	Image image.Image
	// Size is that of the whole picture.
	Size image.Point
}

// PartOf is what a print shows of a picture with the given size.
func PartOf(size image.Point, placement design.Placement, side design.TemplateSide) image.Rectangle {
	// Millimeters of the side from the center of the picture, turned back, in pixels of the picture.
	perMM := float64(size.X) / placement.WidthMM
	sin, cos := math.Sincos(placement.RotationDegrees * math.Pi / 180)
	left, top, right, bottom := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	width, height := side.WidthMM, side.HeightMM
	for _, corner := range [4]design.Point{{}, {X: width}, {Y: height}, {X: width, Y: height}} {
		x, y := corner.X-placement.CenterXMM, corner.Y-placement.CenterYMM
		atX := (cos*x+sin*y)*perMM + float64(size.X)/2
		atY := (cos*y-sin*x)*perMM + float64(size.Y)/2
		left, right = min(left, atX), max(right, atX)
		top, bottom = min(top, atY), max(bottom, atY)
	}
	// The scaler looks at pixels around, up to a millimeter of the print.
	around := math.Ceil(perMM) + 2
	bounded := func(value float64, most int) int { return int(min(max(value, 0), float64(most))) }
	return image.Rect(
		bounded(math.Floor(left-around), size.X), bounded(math.Floor(top-around), size.Y),
		bounded(math.Ceil(right+around), size.X), bounded(math.Ceil(bottom+around), size.Y),
	)
}

// Print draws the design at its place on a transparent print area.
func Print(art Art, placement design.Placement, side design.TemplateSide) *image.RGBA {
	width, height := side.PrintPixels()
	size := image.Pt(width, height)
	return placeFlat(art, placement, side, size, image.Rectangle{Max: size})
}

// placeFlat draws a part of the print area, which has the given size as a whole. The origin of
// the result is the corner of the part.
func placeFlat(
	art Art,
	placement design.Placement,
	side design.TemplateSide,
	size image.Point,
	part image.Rectangle,
) *image.RGBA {
	width, height := float64(art.Size.X), float64(art.Size.Y)
	pixelsPerMMX := float64(size.X) / side.WidthMM
	pixelsPerMMY := float64(size.Y) / side.HeightMM
	mmPerPixel := placement.WidthMM / width
	sin, cos := math.Sincos(placement.RotationDegrees * math.Pi / 180)

	// Center of the design to the origin, scale, turn, move to its place.
	a, b := cos*mmPerPixel, -sin*mmPerPixel
	c, d := sin*mmPerPixel, cos*mmPerPixel
	matrix := f64.Aff3{
		a * pixelsPerMMX, b * pixelsPerMMX,
		(placement.CenterXMM-a*width/2-b*height/2)*pixelsPerMMX - float64(part.Min.X),
		c * pixelsPerMMY, d * pixelsPerMMY,
		(placement.CenterYMM-c*width/2-d*height/2)*pixelsPerMMY - float64(part.Min.Y),
	}
	out := image.NewRGBA(image.Rectangle{Max: part.Size()})
	transform(out, matrix, art.Image, draw.CatmullRom)
	return out
}

// transform draws the source on several processors.
func transform(out *image.RGBA, matrix f64.Aff3, source image.Image, kernel draw.Interpolator) {
	bounds := source.Bounds()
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

// Mockup tints the product and puts the designs on it.
func Mockup(input Input) (*image.RGBA, error) {
	out := cloneRGBA(input.Base)
	size := out.Rect.Size()
	layers := []image.Image{input.Mask, input.Shading}
	for _, print := range input.Prints {
		layers = append(layers, print.Mask, print.Displacement)
	}
	for _, layer := range layers {
		if layer.Bounds().Size() != size {
			return nil, errors.New("the layers of the template have different sizes")
		}
	}
	if input.Tint != nil {
		tint(out, toRGBA(input.Mask), *input.Tint)
	}
	shading := toRGBA(input.Shading)
	for _, print := range input.Prints {
		if err := ink(out, shading, print); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func tint(out *image.RGBA, mask *image.RGBA, color [3]uint8) {
	eachPixel(out.Rect.Size(), func(x, y int) {
		at := out.PixOffset(x, y)
		garment := float64(mask.Pix[at+3]) / 255
		if garment == 0 {
			return
		}
		for channel, tint := range color {
			value := float64(out.Pix[at+channel])
			out.Pix[at+channel] = toByte(value * (1 - garment + garment*float64(tint)/255))
		}
	})
}

// ink puts one design on the photo: place, bend, shade, cut.
func ink(out *image.RGBA, shading *image.RGBA, print PrintInput) error {
	surface := print.Surface
	toArea, err := quadToUnitSquare(surface.Corners)
	if err != nil {
		return err
	}
	mask, displacement := toRGBA(print.Mask), toRGBA(print.Displacement)
	whole := flatSize(surface)
	// place finds the point of the flat design that a pixel shows.
	place := func(x, y int) (float64, float64) {
		at := displacement.PixOffset(x, y)
		shiftX := (float64(displacement.Pix[at]) - 128) / 127 * surface.DisplacementPx
		shiftY := (float64(displacement.Pix[at+1]) - 128) / 127 * surface.DisplacementPx
		u, v := toArea.apply(float64(x)+0.5+shiftX, float64(y)+0.5+shiftY)
		return u * float64(whole.X), v * float64(whole.Y)
	}
	part := image.Rectangle{Max: whole}
	if !inside(surface.Corners, out.Rect.Size()) {
		// A close-up enlarges the print area far beyond the photo.
		part = part.Intersect(visiblePart(mask, place))
	}
	if part.Empty() {
		return nil
	}
	flat := placeFlat(print.Picture, print.Placement, print.Side, whole, part)
	left, top := float64(part.Min.X), float64(part.Min.Y)

	eachPixel(out.Rect.Size(), func(x, y int) {
		at := out.PixOffset(x, y)
		garment := float64(mask.Pix[at+3]) / 255
		if garment == 0 {
			return
		}
		flatX, flatY := place(x, y)
		ink := sample(flat, flatX-left, flatY-top)
		if ink[3] == 0 {
			return
		}
		pixel := out.Pix[at : at+3 : at+3]
		light := float64(shading.Pix[at]) / 255
		for channel := range pixel {
			behind := float64(pixel[channel]) * (1 - ink[3]/255*garment)
			pixel[channel] = toByte(behind + ink[channel]*light*garment)
		}
	})
	return nil
}

func inside(corners [4]design.Point, size image.Point) bool {
	for _, corner := range corners {
		if corner.X < 0 || corner.Y < 0 || corner.X > float64(size.X) || corner.Y > float64(size.Y) {
			return false
		}
	}
	return true
}

// visiblePart is the box around all points that the mask lets through.
func visiblePart(mask *image.RGBA, place func(x, y int) (float64, float64)) image.Rectangle {
	var (
		mutex sync.Mutex
		part  image.Rectangle
	)
	inRows(mask.Rect.Dy(), func(from, to int) {
		var band image.Rectangle
		for y := from; y < to; y++ {
			for x := range mask.Rect.Dx() {
				if mask.Pix[mask.PixOffset(x, y)+3] == 0 {
					continue
				}
				flatX, flatY := place(x, y)
				at := image.Pt(int(math.Floor(flatX)), int(math.Floor(flatY)))
				// One more on each side, because sample reads between pixels.
				band = band.Union(image.Rectangle{Min: at.Sub(image.Pt(1, 1)), Max: at.Add(image.Pt(2, 2))})
			}
		}
		mutex.Lock()
		defer mutex.Unlock()
		part = part.Union(band)
	})
	return part
}

func eachPixel(size image.Point, work func(x, y int)) {
	inRows(size.Y, func(from, to int) {
		for y := from; y < to; y++ {
			for x := range size.X {
				work(x, y)
			}
		}
	})
}

func flatSize(surface design.Surface) image.Point {
	corners := surface.Corners
	width := max(distance(corners[0], corners[1]), distance(corners[3], corners[2]))
	height := max(distance(corners[0], corners[3]), distance(corners[1], corners[2]))
	return image.Pt(int(math.Ceil(width*flatOversampling)), int(math.Ceil(height*flatOversampling)))
}

// MockupWidth is how many pixels across a photo needs of the whole picture.
func MockupWidth(placement design.Placement, side design.TemplateSide, surface design.Surface) float64 {
	return placement.WidthMM / side.WidthMM * float64(flatSize(surface).X)
}

// PrintWidth is how many pixels across a print needs of the whole picture.
func PrintWidth(placement design.Placement, side design.TemplateSide) float64 {
	width, _ := side.PrintPixels()
	return placement.WidthMM / side.WidthMM * float64(width)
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
func quadToUnitSquare(corners [4]design.Point) (projection, error) {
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

func distance(a, b design.Point) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

func toByte(value float64) uint8 { return uint8(min(255, max(0, value+0.5))) }
