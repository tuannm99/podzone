package domain

import (
	"math"
	"slices"
)

// Everything here is a setting. The uploaded file never changes.

const (
	maxMaskSteps  = 500
	maxStrokes    = 1000
	maxNumbers    = 4000
	maxEffectMM   = 100
	maxGapMM      = 1000
	maxCrop       = 0.99
	maxPercent    = 100
	maxLevel      = 255
	minGamma      = 0.1
	maxGamma      = 10
	maxHue        = 180
	maxUnits      = 10
	opOnly        = "only"
	opAdd         = "add"
	opCut         = "cut"
	maskRectangle = "rectangle"
	maskEllipse   = "ellipse"
	maskLasso     = "lasso"
	maskBrush     = "brush"
	maskWand      = "wand"
)

// Crop has the parts of a picture that are cut from each side. The box of the layer is what is left.
type Crop struct {
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
}

// MaskStep changes which part of a layer is seen. Steps are done in order. Positions are parts of
// the size of the layer before it is cropped, so 0.5 is its middle.
type MaskStep struct {
	Op string `json:"op"`
	// Exactly the settings of its kind are there.
	Kind   string     `json:"kind"`
	Area   *MaskArea  `json:"area,omitzero"`
	Points []float64  `json:"points,omitzero"`
	Brush  *MaskBrush `json:"brush,omitzero"`
	Wand   *Wand      `json:"wand,omitzero"`
}

type MaskArea struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// MaskBrush has a size that is a part of the width of the layer.
type MaskBrush struct {
	Size     float64 `json:"size"`
	Hardness float64 `json:"hardness"`
}

// Wand takes what has the color of a point.
type Wand struct {
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Tolerance  float64 `json:"tolerance"`
	Everywhere bool    `json:"everywhere"`
}

// Adjust changes colors.
type Adjust struct {
	Brightness float64  `json:"brightness"`
	Contrast   float64  `json:"contrast"`
	Saturation float64  `json:"saturation"`
	Hue        float64  `json:"hue"`
	Black      float64  `json:"black"`
	White      float64  `json:"white"`
	Gamma      float64  `json:"gamma"`
	Invert     bool     `json:"invert"`
	Overlay    *Overlay `json:"overlay"`
}

type Overlay struct {
	Color  string  `json:"color"`
	Amount float64 `json:"amount"`
}

// Effects have lengths in millimeters.
type Effects struct {
	Blur    float64 `json:"blur"`
	Outline *Line   `json:"outline"`
	Shadow  *Shadow `json:"shadow"`
	Glow    *Glow   `json:"glow"`
}

type Shadow struct {
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Blur    float64 `json:"blur"`
	Color   string  `json:"color"`
	Opacity float64 `json:"opacity"`
}

type Glow struct {
	Size    float64 `json:"size"`
	Color   string  `json:"color"`
	Opacity float64 `json:"opacity"`
}

// Pattern repeats a layer over the whole print area.
type Pattern struct {
	GapX float64 `json:"gapX"`
	GapY float64 `json:"gapY"`
	// Shift moves every other row by this part of a step.
	Shift float64 `json:"shift"`
}

// Paint has strokes in millimeters from the top left corner. Width and Height are the size of the
// layer when it was made.
type Paint struct {
	Width   float64  `json:"width"`
	Height  float64  `json:"height"`
	Strokes []Stroke `json:"strokes"`
}

type Stroke struct {
	Points   []float64 `json:"points"`
	Size     float64   `json:"size"`
	Hardness float64   `json:"hardness"`
	Opacity  float64   `json:"opacity"`
	Color    string    `json:"color"`
	Erase    bool      `json:"erase"`
}

// changed is whether the server cannot print the layer from the original file.
func (l Layer) changed() bool {
	return l.Clip || l.Crop != nil || l.Mask != nil || l.Adjust != nil || l.Effects != nil || l.Pattern != nil
}

func (l Layer) checkPixels() error {
	if l.Crop != nil && (l.Type != layerImage || !l.Crop.valid()) {
		return invalidf("the crop of layer %q is not valid", l.Name)
	}
	if l.Mask != nil && (len(l.Mask) == 0 || len(l.Mask) > maxMaskSteps) {
		return invalidf("the mask of layer %q must have between 1 and %d steps", l.Name, maxMaskSteps)
	}
	for _, step := range l.Mask {
		if !step.valid() || (step.Wand != nil && l.Type != layerImage) {
			return invalidf("the mask of layer %q is not valid", l.Name)
		}
	}
	if l.Adjust != nil && !l.Adjust.valid() {
		return invalidf("the colors of layer %q are not valid", l.Name)
	}
	if l.Effects != nil && !l.Effects.valid() {
		return invalidf("the effects of layer %q are not valid", l.Name)
	}
	if p := l.Pattern; p != nil &&
		(!between(p.GapX, 0, maxGapMM) || !between(p.GapY, 0, maxGapMM) || !between(p.Shift, 0, 1)) {
		return invalidf("the pattern of layer %q is not valid", l.Name)
	}
	return nil
}

func (c Crop) valid() bool {
	return min(c.Left, c.Top, c.Right, c.Bottom) >= 0 && c.Left+c.Right <= maxCrop && c.Top+c.Bottom <= maxCrop
}

// validPoints checks points that are written as x, y, x, y.
func validPoints(points []float64, least int, limit float64) bool {
	return len(points) >= 2*least && len(points) <= maxNumbers && len(points)%2 == 0 &&
		!slices.ContainsFunc(points, func(value float64) bool { return math.Abs(value) > limit })
}

func (s MaskStep) valid() bool {
	if !slices.Contains([]string{opOnly, opAdd, opCut}, s.Op) ||
		(s.Area != nil) != (s.Kind == maskRectangle || s.Kind == maskEllipse) ||
		(s.Points != nil) != (s.Kind == maskLasso || s.Kind == maskBrush) ||
		(s.Brush != nil) != (s.Kind == maskBrush) || (s.Wand != nil) != (s.Kind == maskWand) {
		return false
	}
	switch s.Kind {
	case maskRectangle, maskEllipse:
		a := s.Area
		return max(math.Abs(a.X), math.Abs(a.Y)) <= maxUnits && a.Width > 0 && a.Height > 0 &&
			max(a.Width, a.Height) <= 2*maxUnits
	case maskLasso:
		return validPoints(s.Points, 3, maxUnits)
	case maskBrush:
		return s.Op != opOnly && validPoints(s.Points, 1, maxUnits) && s.Brush.Size > 0 &&
			s.Brush.Size <= maxUnits && between(s.Brush.Hardness, 0, 1)
	case maskWand:
		return between(s.Wand.X, 0, 1) && between(s.Wand.Y, 0, 1) && between(s.Wand.Tolerance, 0, maxPercent)
	default:
		return false
	}
}

func (a Adjust) valid() bool {
	for _, value := range []float64{a.Brightness, a.Contrast, a.Saturation} {
		if math.Abs(value) > maxPercent {
			return false
		}
	}
	return math.Abs(a.Hue) <= maxHue && a.Black >= 0 && a.Black < a.White && a.White <= maxLevel &&
		between(a.Gamma, minGamma, maxGamma) &&
		(a.Overlay == nil || (colorPattern.MatchString(a.Overlay.Color) && between(a.Overlay.Amount, 0, 1)))
}

func (e Effects) valid() bool {
	if !between(e.Blur, 0, maxEffectMM) || !e.Outline.valid(maxEffectMM) {
		return false
	}
	if s := e.Shadow; s != nil && (max(math.Abs(s.X), math.Abs(s.Y)) > maxEffectMM ||
		!between(s.Blur, 0, maxEffectMM) || !between(s.Opacity, 0, 1) || !colorPattern.MatchString(s.Color)) {
		return false
	}
	g := e.Glow
	return g == nil || (g.Size > 0 && g.Size <= maxEffectMM && between(g.Opacity, 0, 1) &&
		colorPattern.MatchString(g.Color))
}

func (p Paint) check(name string) error {
	if p.Width < minLayerMM || p.Height < minLayerMM || max(p.Width, p.Height) > maxMillimeters ||
		len(p.Strokes) == 0 || len(p.Strokes) > maxStrokes {
		return invalidf("layer %q must have between 1 and %d strokes", name, maxStrokes)
	}
	for _, stroke := range p.Strokes {
		if !validPoints(stroke.Points, 1, maxMillimeters) || stroke.Size <= 0 || stroke.Size > maxMillimeters ||
			!between(
				stroke.Hardness,
				0,
				1,
			) || !between(stroke.Opacity, 0, 1) || !colorPattern.MatchString(stroke.Color) {
			return invalidf("a stroke of layer %q is not valid", name)
		}
	}
	return nil
}
