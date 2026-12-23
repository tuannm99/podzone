package domain

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxTextLength   = 500
	maxLetterSpace  = 2
	minLetterSpace  = -0.2
	minLineHeight   = 0.5
	maxLineHeight   = 3
	maxArc          = 350
	maxTextOutline  = 0.5
	maxStops        = 5
	minPoints       = 3
	maxPoints       = 24
	minInnerRadius  = 0.05
	maxInnerRadius  = 0.95
	shapeRectangle  = "rectangle"
	shapeEllipse    = "ellipse"
	shapeLine       = "line"
	shapePolygon    = "polygon"
	shapeStar       = "star"
	shapePath       = "path"
	numbersPerNode  = 6
	maxNodes        = 200
	fillSolid       = "solid"
	fillLinear      = "linear"
	fillRadial      = "radial"
	textAlignCenter = "center"
)

// Font has the weights that the editor has files for.
type Font struct {
	Weights []int
	Italic  bool
}

// Fonts are the same as in core/fonts.json of the editor.
var Fonts = map[string]Font{
	"anton":            {[]int{400}, false},
	"baloo-2":          {[]int{400, 800}, false},
	"bangers":          {[]int{400}, false},
	"be-vietnam-pro":   {[]int{400, 700, 900}, true},
	"bungee":           {[]int{400}, false},
	"charm":            {[]int{400, 700}, false},
	"dancing-script":   {[]int{400, 700}, false},
	"jetbrains-mono":   {[]int{400, 700}, true},
	"lobster":          {[]int{400}, false},
	"lora":             {[]int{400, 700}, true},
	"montserrat":       {[]int{400, 700, 900}, true},
	"oswald":           {[]int{400, 700}, false},
	"pacifico":         {[]int{400}, false},
	"patrick-hand":     {[]int{400}, false},
	"playfair-display": {[]int{400, 700, 900}, true},
	"roboto-slab":      {[]int{400, 700}, false},
}

var colorPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Fill is one color, or a gradient across the layer.
type Fill struct {
	Kind  string `json:"kind"`
	Color string `json:"color,omitzero"`
	// Angle is there for every gradient, also when it is 0.
	Angle *float64 `json:"angle,omitzero"`
	Stops []Stop   `json:"stops,omitzero"`
}

type Stop struct {
	At    float64 `json:"at"`
	Color string  `json:"color"`
}

// Line is a border or an outline.
type Line struct {
	Width float64 `json:"width"`
	Color string  `json:"color"`
}

// Text fills the box of its layer. Lengths are parts of the size of the font.
type Text struct {
	Content       string  `json:"content"`
	Font          string  `json:"font"`
	Weight        int     `json:"weight"`
	Italic        bool    `json:"italic"`
	Align         string  `json:"align"`
	LetterSpacing float64 `json:"letterSpacing"`
	LineHeight    float64 `json:"lineHeight"`
	// Arc is how many degrees of a circle the text covers. It opens downwards when it is positive.
	Arc     float64 `json:"arc"`
	Fill    Fill    `json:"fill"`
	Outline *Line   `json:"outline"`
}

// Shape fills the box of its layer. Lengths are millimeters.
type Shape struct {
	Kind string `json:"kind"`
	// Corner is the radius of the corners of a rectangle.
	Corner float64 `json:"corner"`
	// Points are the corners of a polygon or the tips of a star.
	Points int `json:"points"`
	// Inner is the inner radius of a star as a part of the outer one.
	Inner  float64 `json:"inner"`
	Fill   *Fill   `json:"fill"`
	Border *Line   `json:"border"`
	// Path is only for the kind of that name.
	Path *Path `json:"path,omitzero"`
}

// Path is a line of the pen. Each node has six numbers that are parts of the box: its position,
// and the ends of the handles before and after it.
type Path struct {
	Closed bool      `json:"closed"`
	Nodes  []float64 `json:"nodes"`
}

func (p *Path) valid() bool {
	return validPoints(p.Nodes, numbersPerNode, maxUnits) && len(p.Nodes)%numbersPerNode == 0 &&
		len(p.Nodes) <= maxNodes*numbersPerNode
}

func between(value float64, low float64, high float64) bool { return value >= low && value <= high }

func (f Fill) valid() bool {
	if f.Kind == fillSolid {
		return colorPattern.MatchString(f.Color) && f.Stops == nil && f.Angle == nil
	}
	if (f.Kind != fillLinear && f.Kind != fillRadial) || f.Color != "" ||
		f.Angle == nil || math.Abs(*f.Angle) > 360 ||
		len(f.Stops) < 2 || len(f.Stops) > maxStops {
		return false
	}
	return !slices.ContainsFunc(f.Stops, func(stop Stop) bool {
		return !between(stop.At, 0, 1) || !colorPattern.MatchString(stop.Color)
	})
}

func (l *Line) valid(maxWidth float64) bool {
	return l == nil || (l.Width > 0 && l.Width <= maxWidth && colorPattern.MatchString(l.Color))
}

func (t Text) check(name string) error {
	if strings.TrimSpace(t.Content) == "" || utf8.RuneCountInString(t.Content) > maxTextLength {
		return invalidf("text %q must have between 1 and %d characters", name, maxTextLength)
	}
	font, known := Fonts[t.Font]
	if !known || !slices.Contains(font.Weights, t.Weight) || (t.Italic && !font.Italic) {
		return invalidf("text %q has an unknown font", name)
	}
	if !slices.Contains([]string{"left", textAlignCenter, "right"}, t.Align) ||
		!between(t.LetterSpacing, minLetterSpace, maxLetterSpace) ||
		!between(t.LineHeight, minLineHeight, maxLineHeight) ||
		!between(t.Arc, -maxArc, maxArc) || !t.Fill.valid() || !t.Outline.valid(maxTextOutline) {
		return invalidf("the settings of text %q are not valid", name)
	}
	return nil
}

func (s Shape) check(name string) error {
	kinds := []string{shapeRectangle, shapeEllipse, shapeLine, shapePolygon, shapeStar, shapePath}
	if !slices.Contains(kinds, s.Kind) {
		return invalidf("shape %q has an unknown kind", name)
	}
	if !between(s.Corner, 0, maxMillimeters) || s.Points < minPoints || s.Points > maxPoints ||
		!between(s.Inner, minInnerRadius, maxInnerRadius) ||
		(s.Path != nil) != (s.Kind == shapePath) || (s.Path != nil && !s.Path.valid()) ||
		(s.Fill != nil && !s.Fill.valid()) || !s.Border.valid(maxMillimeters) {
		return invalidf("the settings of shape %q are not valid", name)
	}
	return nil
}
