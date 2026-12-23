package domain

import (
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
	Colors    []TemplateColor
	CreatedAt time.Time
}

type TemplateSide struct {
	Name        string
	ImageWidth  int
	ImageHeight int
	// PrintCorners are top left, top right, bottom right and bottom left, in pixels.
	PrintCorners  [4]Point
	PrintWidthMM  float64
	PrintHeightMM float64
	Layers        Layers
	// DisplacementPx is how far a full-strength value of the map moves the design.
	DisplacementPx float64
	// Scenes are more photos of this side. Templates without any keep their content hash.
	Scenes []Scene `json:",omitempty"`
}

// Scene shows a side once more, such as worn or on a table. The print area has the
// same size on the product and another place in the photo.
type Scene struct {
	Name           string   `json:"name"`
	PrintCorners   [4]Point `json:"printCorners"`
	Layers         Layers   `json:"layers"`
	DisplacementPx float64  `json:"displacementPx"`
	// Bases are storage keys of photos used, by color, instead of tinting.
	Bases map[string]string `json:"bases"`
}

// In returns the side as the scene shows it.
func (s TemplateSide) In(name string) (TemplateSide, Scene, bool) {
	index := slices.IndexFunc(s.Scenes, func(scene Scene) bool { return scene.Name == name })
	if index < 0 {
		return TemplateSide{}, Scene{}, false
	}
	scene := s.Scenes[index]
	s.PrintCorners, s.Layers, s.DisplacementPx = scene.PrintCorners, scene.Layers, scene.DisplacementPx
	return s, scene, true
}

// Layers are storage keys.
type Layers struct {
	Base         string `json:"base"`
	Mask         string `json:"mask"`
	Shading      string `json:"shading"`
	Displacement string `json:"displacement"`
}

type TemplateColor struct {
	Name string
	// Hex tints the base photo, such as #1a1a1a.
	Hex string
	// Bases are storage keys of photos used, by side, instead of tinting.
	Bases map[string]string
}

func (t Template) Side(name string) (TemplateSide, bool) {
	index := slices.IndexFunc(t.Sides, func(side TemplateSide) bool { return side.Name == name })
	if index < 0 {
		return TemplateSide{}, false
	}
	return t.Sides[index], true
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
