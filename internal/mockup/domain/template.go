package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Template is one version of a blank product. It never changes after its import.
type Template struct {
	ID          string
	Key         string
	Version     int
	ContentHash string
	Name        string
	ProductType string
	// Source and License say where the photos come from and why we may use them.
	Source    string
	License   string
	Sides     []TemplateSide
	Views     []TemplateView
	Colors    []TemplateColor
	CreatedAt time.Time
}

// TemplateSide is one place for a print, such as the front or a sleeve.
type TemplateSide struct {
	Name          string
	PrintWidthMM  float64
	PrintHeightMM float64
	// View is the photo that shows the whole place. The editor uses it, and it is always made.
	View string
	// Overlaps are places that cannot have a print at the same time.
	Overlaps []string `json:",omitempty"`
}

const (
	ViewAngle  = "angle"
	ViewDetail = "detail"
	ViewScene  = "scene"
)

// TemplateView is one photo. It may show several places, and a part of a place.
type TemplateView struct {
	Name        string
	Kind        string
	ImageWidth  int
	ImageHeight int
	Layers      Layers
	// Bases are storage keys of photos used, by color, instead of tinting.
	Bases    map[string]string
	Surfaces []Surface
}

// Surface says where a photo shows a place.
type Surface struct {
	Side string
	// PrintCorners are top left, top right, bottom right and bottom left, in pixels. They are
	// outside the photo when it shows only a part.
	PrintCorners [4]Point
	// Mask is the storage key of the part that takes ink.
	Mask string
	// Displacement is the storage key of the map that bends the design.
	Displacement string
	// DisplacementPx is how far a full-strength value of the map moves the design.
	DisplacementPx float64
}

// Layers are storage keys.
type Layers struct {
	Base string `json:"base"`
	// Mask is the product, which a color tints.
	Mask    string `json:"mask"`
	Shading string `json:"shading"`
}

type TemplateColor struct {
	Name string
	// Hex tints the base photo, such as #1a1a1a.
	Hex string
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

func (v TemplateView) Surface(side string) (Surface, bool) {
	index := slices.IndexFunc(v.Surfaces, func(surface Surface) bool { return surface.Side == side })
	if index < 0 {
		return Surface{}, false
	}
	return v.Surfaces[index], true
}

// Shows tells whether one of the prints of the revision is in the photo.
func (v TemplateView) Shows(revision Revision) bool { return len(v.placements(revision)) > 0 }

// placements are the prints that the photo shows, in the order of its surfaces.
func (v TemplateView) placements(revision Revision) []Placement {
	var out []Placement
	for _, surface := range v.Surfaces {
		if placement, ok := revision.Placement(surface.Side); ok {
			out = append(out, placement)
		}
	}
	return out
}

// ViewsFor returns the photos to make: those that show each print as a whole, and the chosen
// ones. Without a choice it adds the first scene.
func (t Template) ViewsFor(revision Revision, chosen []string) ([]TemplateView, error) {
	main := t.MainViews(revision)
	for _, name := range chosen {
		view, ok := t.View(name)
		if !ok {
			return nil, &InvalidError{Message: fmt.Sprintf("the product has no view %q", name)}
		}
		if !view.Shows(revision) {
			return nil, &InvalidError{Message: fmt.Sprintf("the view %q shows none of the designs", name)}
		}
	}
	sceneAdded := false
	var views []TemplateView
	for _, view := range t.Views {
		wanted := slices.Contains(main, view.Name) || slices.Contains(chosen, view.Name)
		if len(chosen) == 0 && !sceneAdded && view.Kind == ViewScene && view.Shows(revision) {
			wanted, sceneAdded = true, true
		}
		if wanted {
			views = append(views, view)
		}
	}
	return views, nil
}

// MainViews are the names of the photos that show each print of the revision as a whole.
func (t Template) MainViews(revision Revision) []string {
	var names []string
	for _, placement := range revision.Placements {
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
