package design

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
	maskSubject   = "subject"
	maxRetouches  = 500
	retouchClone  = "clone"
	retouchHeal   = "heal"
	warpNumbers   = 32
	minWarp       = -1
	maxWarp       = 2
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

// Retouch paints a part of a picture with another part of it. A healed part keeps the light and
// color around it. Positions are like those of a mask.
type Retouch struct {
	Kind   string    `json:"kind"`
	Points []float64 `json:"points"`
	Brush  MaskBrush `json:"brush"`
	// ShiftX and ShiftY go from a point to the one that is copied.
	ShiftX float64 `json:"shiftX"`
	ShiftY float64 `json:"shiftY"`
}

// Warp has the 4 x 4 control points of a Bezier surface as x, y, x, y, row by row. They are parts
// of the box of the layer.
type Warp []float64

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
	return l.Clip || l.Crop != nil || l.Mask != nil || l.Adjust != nil || l.Effects != nil || l.Pattern != nil ||
		l.Retouch != nil || l.Warp != nil
}

func (l Layer) checkPixels() error {
	if l.Crop != nil && (l.Type != layerImage || !l.Crop.valid()) {
		return invalidf("the crop of layer %q is not valid", l.Name)
	}
	if l.Mask != nil && (len(l.Mask) == 0 || len(l.Mask) > maxMaskSteps) {
		return invalidf("the mask of layer %q must have between 1 and %d steps", l.Name, maxMaskSteps)
	}
	for _, step := range l.Mask {
		if !step.valid() || ((step.Kind == maskWand || step.Kind == maskSubject) && l.Type != layerImage) {
			return invalidf("the mask of layer %q is not valid", l.Name)
		}
	}
	if l.Retouch != nil && (l.Type != layerImage || len(l.Retouch) == 0 || len(l.Retouch) > maxRetouches ||
		slices.ContainsFunc(l.Retouch, func(step Retouch) bool { return !step.valid() })) {
		return invalidf("the retouching of layer %q is not valid", l.Name)
	}
	if l.Warp != nil && !l.Warp.valid() {
		return invalidf("the warp of layer %q is not valid", l.Name)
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
		(s.Area != nil) != slices.Contains([]string{maskRectangle, maskEllipse, maskSubject}, s.Kind) ||
		(s.Points != nil) != (s.Kind == maskLasso || s.Kind == maskBrush) ||
		(s.Brush != nil) != (s.Kind == maskBrush) || (s.Wand != nil) != (s.Kind == maskWand) {
		return false
	}
	switch s.Kind {
	case maskRectangle, maskEllipse, maskSubject:
		a := s.Area
		return max(math.Abs(a.X), math.Abs(a.Y)) <= maxUnits && a.Width > 0 && a.Height > 0 &&
			max(a.Width, a.Height) <= 2*maxUnits
	case maskLasso:
		return validPoints(s.Points, 3, maxUnits)
	case maskBrush:
		return s.Op != opOnly && validPoints(s.Points, 1, maxUnits) && s.Brush.valid()
	case maskWand:
		return between(s.Wand.X, 0, 1) && between(s.Wand.Y, 0, 1) && between(s.Wand.Tolerance, 0, maxPercent)
	default:
		return false
	}
}

func (b MaskBrush) valid() bool {
	return b.Size > 0 && b.Size <= maxUnits && between(b.Hardness, 0, 1)
}

func (r Retouch) valid() bool {
	return (r.Kind == retouchClone || r.Kind == retouchHeal) && validPoints(r.Points, 1, maxUnits) &&
		r.Brush.valid() && max(math.Abs(r.ShiftX), math.Abs(r.ShiftY)) <= maxUnits
}

func (w Warp) valid() bool {
	return len(w) == warpNumbers &&
		!slices.ContainsFunc(w, func(value float64) bool { return !between(value, minWarp, maxWarp) })
}

// stretch is how much wider and higher than its box a warped layer can become. The surface never
// leaves its control points.
func (w Warp) stretch() (float64, float64) {
	if w == nil {
		return 1, 1
	}
	var lengths [2]float64
	for axis := range lengths {
		low, high := math.Inf(1), math.Inf(-1)
		for at := axis; at < len(w); at += 2 {
			low, high = min(low, w[at]), max(high, w[at])
		}
		lengths[axis] = max(1, high-low)
	}
	return lengths[0], lengths[1]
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
