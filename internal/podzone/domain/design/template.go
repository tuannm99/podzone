package design

import (
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"
)

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Template is one version of a blank product. It never changes after its import.
type Template struct {
	ID          uuid.UUID `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	ProductType string    `json:"productType"`
	// Source and License say where the photos come from and why we may use them.
	Source  string          `json:"source"`
	License string          `json:"license"`
	Sides   []TemplateSide  `json:"sides"`
	Views   []TemplateView  `json:"views"`
	Colors  []TemplateColor `json:"colors"`
}

// TemplateSide is one place for a print, such as the front or a sleeve.
type TemplateSide struct {
	Name     string  `json:"name"`
	WidthMM  float64 `json:"widthMm"`
	HeightMM float64 `json:"heightMm"`
	// View is the photo that shows the whole place. The editor uses it, and it is always made.
	View string `json:"view"`
	// Overlaps are places that cannot have a print at the same time.
	Overlaps []string `json:"overlaps,omitempty"`
}

// PrintPixels is the size of the print file.
func (s TemplateSide) PrintPixels() (width, height int) {
	return int(math.Round(s.WidthMM / mmPerInch * PrintDPI)), int(math.Round(s.HeightMM / mmPerInch * PrintDPI))
}

// Kinds of a view.
const (
	ViewAngle  = "angle"
	ViewDetail = "detail"
	ViewScene  = "scene"
)

// TemplateView is one photo. It may show several places, and a part of a place. Its files are
// storage keys.
type TemplateView struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Width and Height of all its files, in pixels.
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Base   string `json:"base"`
	// Mask is the product, which a color tints.
	Mask    string `json:"mask"`
	Shading string `json:"shading"`
	// Bases are photos used, by color, instead of tinting.
	Bases    map[string]string `json:"bases,omitempty"`
	Surfaces []Surface         `json:"surfaces"`
}

// Surface says where a photo shows a place.
type Surface struct {
	Side string `json:"side"`
	// Corners are top left, top right, bottom right and bottom left, in pixels. They are
	// outside the photo when it shows only a part.
	Corners [4]Point `json:"corners"`
	// Mask is the part that takes ink.
	Mask string `json:"mask"`
	// Displacement is the map that bends the design.
	Displacement string `json:"displacement"`
	// DisplacementPx is how far a full-strength value of the map moves the design.
	DisplacementPx float64 `json:"displacementPx"`
}

// TemplateColor is a color that the product comes in.
type TemplateColor struct {
	Name string `json:"name"`
	// Hex tints the base photo, such as #1a1a1a.
	Hex string `json:"hex"`
}

func (t Template) Side(name string) (TemplateSide, bool) {
	index := slices.IndexFunc(t.Sides, func(side TemplateSide) bool { return side.Name == name })
	if index < 0 {
		return TemplateSide{}, false
	}
	return t.Sides[index], true
}

func (t Template) View(name string) (TemplateView, bool) {
	index := slices.IndexFunc(t.Views, func(view TemplateView) bool { return view.Name == name })
	if index < 0 {
		return TemplateView{}, false
	}
	return t.Views[index], true
}

// WithFiles passes each file of the view to change, and puts the result in its place. mask says whether
// only the opacity of the file counts.
func (v TemplateView) WithFiles(change func(file string, mask bool) string) TemplateView {
	v.Base, v.Mask, v.Shading = change(v.Base, false), change(v.Mask, true), change(v.Shading, false)
	bases := make(map[string]string, len(v.Bases))
	for color, file := range v.Bases {
		bases[color] = change(file, false)
	}
	v.Bases, v.Surfaces = bases, slices.Clone(v.Surfaces)
	for index, surface := range v.Surfaces {
		v.Surfaces[index].Mask = change(surface.Mask, true)
		v.Surfaces[index].Displacement = change(surface.Displacement, false)
	}
	return v
}

// Shows tells whether one of the prints is in the photo.
func (v TemplateView) Shows(placements []Placement) bool { return len(v.Shown(placements)) > 0 }

// Shown are the prints that the photo shows, in the order of its surfaces.
func (v TemplateView) Shown(placements []Placement) []Placement {
	var out []Placement
	for _, surface := range v.Surfaces {
		for _, placement := range placements {
			if placement.Side == surface.Side {
				out = append(out, placement)
			}
		}
	}
	return out
}

// ViewsFor returns the photos to make: those that show each print as a whole, and the chosen
// ones. Without a choice it adds the first scene.
func (t Template) ViewsFor(placements []Placement, chosen []string) ([]TemplateView, error) {
	main := t.MainViews(placements)
	for _, name := range chosen {
		view, ok := t.View(name)
		if !ok {
			return nil, invalidf("the product has no view %q", name)
		}
		if !view.Shows(placements) {
			return nil, invalidf("the view %q shows none of the designs", name)
		}
	}
	sceneAdded := false
	var views []TemplateView
	for _, view := range t.Views {
		wanted := slices.Contains(main, view.Name) || slices.Contains(chosen, view.Name)
		if len(chosen) == 0 && !sceneAdded && view.Kind == ViewScene && view.Shows(placements) {
			wanted, sceneAdded = true, true
		}
		if wanted {
			views = append(views, view)
		}
	}
	return views, nil
}

// MainViews are the names of the photos that show each print as a whole.
func (t Template) MainViews(placements []Placement) []string {
	var names []string
	for _, placement := range placements {
		if side, ok := t.Side(placement.Side); ok && !slices.Contains(names, side.View) {
			names = append(names, side.View)
		}
	}
	return names
}

// Color finds a color by name without regard to case.
func (t Template) Color(name string) (TemplateColor, bool) {
	name = strings.TrimSpace(name)
	index := slices.IndexFunc(t.Colors, func(color TemplateColor) bool {
		return strings.EqualFold(color.Name, name)
	})
	if index < 0 {
		return TemplateColor{}, false
	}
	return t.Colors[index], true
}

// ColorNames returns the names as the template writes them, each once, and those that it does not have.
func (t Template) ColorNames(wanted []string) (names []string, unknown []string) {
	for _, name := range wanted {
		color, ok := t.Color(name)
		if !ok {
			if !slices.Contains(unknown, name) {
				unknown = append(unknown, name)
			}
			continue
		}
		if !slices.Contains(names, color.Name) {
			names = append(names, color.Name)
		}
	}
	return names, unknown
}
