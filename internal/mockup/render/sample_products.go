package render

import (
	"image/color"
	"math"

	"golang.org/x/image/vector"

	"github.com/tuannm99/podzone/internal/mockup/domain"
)

// SampleProduct is a product that this project draws itself, see SampleSide.
type SampleProduct struct {
	Key         string
	Name        string
	ProductType string
	Colors      []SampleColor
	Sides       []SampleProductSide
}

// SampleColor is drawn on the dark base if Dark is set, else the light one is tinted.
type SampleColor struct {
	Name string
	Hex  string
	Dark bool
}

type SampleProductSide struct {
	Name string
	// Area is the print area in a square with sides of 1.
	Area              [4]domain.Point
	WidthMM, HeightMM float64
	// Displacement is how far the design moves at most, in thousandths of the square.
	Displacement float64

	picture drawing
}

// Draw draws the side in a square of size pixels.
func (s SampleProductSide) Draw(size int) SampleSide { return s.picture.draw(size) }

const inch = 25.4

var (
	sampleWhite = SampleColor{Name: "White", Hex: "#ffffff"}
	sampleBlack = SampleColor{Name: "Black", Hex: "#1e1e21", Dark: true}
	sampleGrey  = SampleColor{Name: "Grey", Hex: "#a7a9ac"}
	sampleNavy  = SampleColor{Name: "Navy", Hex: "#27324f"}
	sampleRed   = SampleColor{Name: "Red", Hex: "#b3202c"}
	sampleGreen = SampleColor{Name: "Green", Hex: "#2f6b45"}
)

// SampleProducts are all products that this project draws.
func SampleProducts() []SampleProduct {
	apparel := []SampleColor{sampleWhite, sampleBlack, sampleGrey, sampleNavy, sampleRed, sampleGreen}
	fullPrint := box(0.35, 0.24, 0.65, 0.64)
	shirt := func(name string, neck float64) SampleProductSide {
		return SampleProductSide{
			Name: name, Area: fullPrint, WidthMM: 12 * inch, HeightMM: 16 * inch, Displacement: 3.5,
			picture: drawing{shape: shirtPath(neck), parts: []part{{neckRing(neck), 0.10}}, look: cloth},
		}
	}
	sweatshirt := func(name string, neck float64) SampleProductSide {
		return SampleProductSide{
			Name: name, Area: fullPrint, WidthMM: 12 * inch, HeightMM: 16 * inch, Displacement: 3.5,
			picture: drawing{
				shape: longSleevePath(neck),
				parts: append(cuffs(), part{neckRing(neck), 0.10}),
				look:  cloth,
			},
		}
	}
	mug := func(name string, handleOnRight bool) SampleProductSide {
		return SampleProductSide{
			Name:    name, // As high as the print is long around the mug.
			Area:    box(mugLeft+mugMargin, 0.28, mugRight-mugMargin, 0.28+mugPrint),
			WidthMM: 3 * inch, HeightMM: 3 * inch, Displacement: mugShift,
			picture: drawing{
				shape: mugPath(handleOnRight), parts: []part{{mugOpening, 0.22}}, look: cylinder,
			},
		}
	}
	return []SampleProduct{
		{
			Key: "sample-t-shirt", Name: "T-shirt (drawn)", ProductType: "T-Shirt", Colors: apparel,
			Sides: []SampleProductSide{shirt("front", 0.175), shirt("back", 0.125)},
		},
		{
			Key: "sample-sweatshirt", Name: "Sweatshirt (drawn)", ProductType: "Sweatshirt", Colors: apparel,
			Sides: []SampleProductSide{sweatshirt("front", 0.155), sweatshirt("back", 0.120)},
		},
		{
			Key: "sample-hoodie", Name: "Hoodie (drawn)", ProductType: "Hoodie", Colors: apparel,
			Sides: []SampleProductSide{
				{
					// Above the pocket.
					Name: "front", Area: box(0.35, 0.29, 0.65, 0.59),
					WidthMM: 12 * inch, HeightMM: 12 * inch, Displacement: 3.5,
					picture: drawing{
						shape: hoodiePath,
						parts: append(cuffs(), part{hoodOpening, 0.32}, part{pocket, 0.07}, part{cords, 0.25}),
						look:  cloth,
					},
				},
				{
					Name: "back", Area: box(0.35, 0.32, 0.65, 0.72),
					WidthMM: 12 * inch, HeightMM: 16 * inch, Displacement: 3.5,
					picture: drawing{
						shape: hoodiePath, parts: append(cuffs(), part{hoodBack, 0.08}), look: cloth,
					},
				},
			},
		},
		{
			Key: "sample-tote-bag", Name: "Tote bag (drawn)", ProductType: "Tote bag",
			Colors: []SampleColor{{Name: "Natural", Hex: "#efe6d2"}, sampleWhite, sampleBlack, sampleNavy},
			Sides: []SampleProductSide{{
				Name: "front", Area: box(0.325, 0.445, 0.675, 0.865),
				WidthMM: 10 * inch, HeightMM: 12 * inch, Displacement: 2.5,
				picture: drawing{shape: totePath, parts: []part{{toteHem, 0.06}}, look: cloth},
			}},
		},
		{
			Key: "sample-mug", Name: "Mug 11 oz (drawn)", ProductType: "Mug",
			Colors: []SampleColor{sampleWhite, sampleBlack, sampleNavy, sampleRed},
			Sides:  []SampleProductSide{mug("left", false), mug("right", true)},
		},
		{
			Key: "sample-poster", Name: "Poster 12 x 18 in (drawn)", ProductType: "Poster",
			Colors: []SampleColor{sampleWhite},
			Sides: []SampleProductSide{{
				Name: "front", Area: box(0.22, 0.08, 0.78, 0.92),
				WidthMM: 12 * inch, HeightMM: 18 * inch,
				picture: drawing{
					shape: polygon(0.22, 0.08, 0.78, 0.08, 0.78, 0.92, 0.22, 0.92), look: paper,
					wall: color.RGBA{R: 0xc4, G: 0xc9, B: 0xd0, A: 0xff},
				},
			}},
		},
	}
}

func box(left, top, right, bottom float64) [4]domain.Point {
	return [4]domain.Point{{X: left, Y: top}, {X: right, Y: top}, {X: right, Y: bottom}, {X: left, Y: bottom}}
}

// polygon takes x and y in turns.
func polygon(points ...float32) outline {
	return func(path *vector.Rasterizer, s float32) {
		path.MoveTo(points[0]*s, points[1]*s)
		for index := 2; index < len(points); index += 2 {
			path.LineTo(points[index]*s, points[index+1]*s)
		}
		path.ClosePath()
	}
}

func longSleevePath(neckDepth float64) outline {
	neck := float32(neckDepth)
	return func(path *vector.Rasterizer, s float32) {
		path.MoveTo(0.40*s, 0.095*s)
		path.CubeTo(0.42*s, neck*s, 0.58*s, neck*s, 0.60*s, 0.095*s)
		bodyWithSleeves(path, s)
		path.CubeTo(0.28*s, 0.13*s, 0.34*s, 0.115*s, 0.40*s, 0.095*s)
		path.ClosePath()
	}
}

// bodyWithSleeves goes from the right of the neck around to the left shoulder.
func bodyWithSleeves(path *vector.Rasterizer, s float32) {
	path.CubeTo(0.66*s, 0.115*s, 0.72*s, 0.13*s, 0.76*s, 0.16*s)
	path.CubeTo(0.85*s, 0.22*s, 0.90*s, 0.55*s, 0.935*s, 0.86*s)
	path.LineTo(0.845*s, 0.88*s)
	path.CubeTo(0.82*s, 0.70*s, 0.79*s, 0.52*s, 0.75*s, 0.40*s)
	path.CubeTo(0.755*s, 0.55*s, 0.755*s, 0.75*s, 0.76*s, 0.925*s)
	path.CubeTo(0.60*s, 0.94*s, 0.40*s, 0.94*s, 0.24*s, 0.925*s)
	path.CubeTo(0.245*s, 0.75*s, 0.245*s, 0.55*s, 0.25*s, 0.40*s)
	path.CubeTo(0.21*s, 0.52*s, 0.18*s, 0.70*s, 0.155*s, 0.88*s)
	path.LineTo(0.065*s, 0.86*s)
	path.CubeTo(0.10*s, 0.55*s, 0.15*s, 0.22*s, 0.24*s, 0.16*s)
}

// cuffs are the ends of the sleeves and of the body.
func cuffs() []part {
	return []part{
		{polygon(0.929, 0.81, 0.935, 0.86, 0.845, 0.88, 0.838, 0.83), 0.08},
		{polygon(0.071, 0.81, 0.162, 0.83, 0.155, 0.88, 0.065, 0.86), 0.08},
		{polygon(0.242, 0.88, 0.758, 0.88, 0.76, 0.94, 0.24, 0.94), 0.07},
	}
}

func hoodiePath(path *vector.Rasterizer, s float32) {
	path.MoveTo(0.36*s, 0.125*s)
	path.CubeTo(0.37*s, 0.03*s, 0.63*s, 0.03*s, 0.64*s, 0.125*s)
	bodyWithSleeves(path, s)
	path.CubeTo(0.28*s, 0.14*s, 0.33*s, 0.13*s, 0.36*s, 0.125*s)
	path.ClosePath()
}

func hoodOpening(path *vector.Rasterizer, s float32) {
	path.MoveTo(0.41*s, 0.125*s)
	path.CubeTo(0.42*s, 0.065*s, 0.58*s, 0.065*s, 0.59*s, 0.125*s)
	path.CubeTo(0.575*s, 0.175*s, 0.53*s, 0.205*s, 0.50*s, 0.215*s)
	path.CubeTo(0.47*s, 0.205*s, 0.425*s, 0.175*s, 0.41*s, 0.125*s)
	path.ClosePath()
}

func hoodBack(path *vector.Rasterizer, s float32) {
	path.MoveTo(0.36*s, 0.125*s)
	path.CubeTo(0.37*s, 0.03*s, 0.63*s, 0.03*s, 0.64*s, 0.125*s)
	path.CubeTo(0.62*s, 0.27*s, 0.38*s, 0.27*s, 0.36*s, 0.125*s)
	path.ClosePath()
}

func pocket(path *vector.Rasterizer, s float32) {
	polygon(0.39, 0.64, 0.61, 0.64, 0.68, 0.76, 0.68, 0.86, 0.32, 0.86, 0.32, 0.76)(path, s)
}

func cords(path *vector.Rasterizer, s float32) {
	polygon(0.462, 0.195, 0.468, 0.198, 0.464, 0.275, 0.457, 0.275)(path, s)
	polygon(0.538, 0.195, 0.543, 0.275, 0.536, 0.275, 0.532, 0.198)(path, s)
}

func totePath(path *vector.Rasterizer, s float32) {
	polygon(0.24, 0.37, 0.76, 0.37, 0.775, 0.94, 0.225, 0.94)(path, s)
	// The handle: an arch, and the hole in it in the other direction.
	path.MoveTo(0.34*s, 0.37*s)
	path.CubeTo(0.36*s, -0.04*s, 0.64*s, -0.04*s, 0.66*s, 0.37*s)
	path.LineTo(0.62*s, 0.37*s)
	path.CubeTo(0.605*s, 0.02*s, 0.395*s, 0.02*s, 0.38*s, 0.37*s)
	path.ClosePath()
}

func toteHem(path *vector.Rasterizer, s float32) {
	polygon(0.24, 0.37, 0.76, 0.37, 0.761, 0.405, 0.239, 0.405)(path, s)
}

// The mug is a cylinder seen from the side.
const (
	mugLeft, mugRight = 0.26, 0.74
	mugMargin         = 0.045
	mugShift          = 25
	mugRadius         = (mugRight - mugLeft) / 2
	mugHalfArea       = mugRadius - mugMargin
)

// mugReach is the angle from the middle of the print to its edge, and mugPrint the length
// of the print around the mug.
var (
	mugReach = math.Asin(mugHalfArea / mugRadius)
	mugPrint = 2 * mugRadius * mugReach
)

func mugPath(handleOnRight bool) outline {
	return func(path *vector.Rasterizer, s float32) {
		path.MoveTo(mugLeft*s, 0.23*s)
		path.CubeTo(mugLeft*s, 0.185*s, mugRight*s, 0.185*s, mugRight*s, 0.23*s)
		path.LineTo(mugRight*s, 0.78*s)
		path.CubeTo(mugRight*s, 0.835*s, mugLeft*s, 0.835*s, mugLeft*s, 0.78*s)
		path.ClosePath()
		x := func(value float32) float32 {
			if handleOnRight {
				return value * s
			}
			return (1 - value) * s
		}
		path.MoveTo(x(0.74), 0.33*s)
		path.CubeTo(x(0.95), 0.30*s, x(0.95), 0.70*s, x(0.74), 0.67*s)
		path.LineTo(x(0.74), 0.61*s)
		path.CubeTo(x(0.875), 0.63*s, x(0.875), 0.37*s, x(0.74), 0.39*s)
		path.ClosePath()
	}
}

func mugOpening(path *vector.Rasterizer, s float32) {
	const left, right = mugLeft + 0.018, mugRight - 0.018
	path.MoveTo(left*s, 0.229*s)
	path.CubeTo(left*s, 0.197*s, right*s, 0.197*s, right*s, 0.229*s)
	path.CubeTo(right*s, 0.262*s, left*s, 0.262*s, left*s, 0.229*s)
	path.ClosePath()
}

// cylinder moves the design so that it wraps around the mug: a point near the edge
// shows more of it than one in the middle.
func cylinder(x, _ float64) (light, shiftX, shiftY float64) {
	across := (x - 0.5) / mugRadius
	if math.Abs(across) < 1 {
		wrapped := math.Asin(across) / mugReach * mugHalfArea
		shiftX = max(-127, min(127, (wrapped-(x-0.5))*1000/mugShift*127))
	}
	light = 0.99 - 0.24*math.Pow(min(1, math.Abs(across+0.12)), 3)
	return light, shiftX, 0
}

func paper(x, y float64) (light, shiftX, shiftY float64) {
	return 0.995 - 0.03*x - 0.02*y, 0, 0
}
