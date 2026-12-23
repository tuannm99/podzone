package domain

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

const (
	mmPerInch = 25.4
	// A design may be larger than the print area, which then cuts it.
	maxWidthFactor   = 4
	maxProductIDSize = 100
)

// Placement puts one design on one side. Lengths are millimeters from the top left
// corner of the print area. The height follows from the width.
type Placement struct {
	Side string `json:"side"`
	// DesignID says where the art came from. It is a part of the hash of each image.
	DesignID        string  `json:"designId"`
	CenterXMM       float64 `json:"centerXMm"`
	CenterYMM       float64 `json:"centerYMm"`
	WidthMM         float64 `json:"widthMm"`
	RotationDegrees float64 `json:"rotationDegrees"`
	// DPI is the resolution of the print.
	DPI float64 `json:"-"`
	Art Art     `json:"-"`
}

// Revision is one saved placement of all sides. It never changes.
type Revision struct {
	ID         string
	Scope      Scope
	ProductID  string
	TemplateID string
	Placements []Placement
	CreatedAt  time.Time
}

func NewRevision(
	id string,
	scope Scope,
	productID string,
	template Template,
	placements []Placement,
) (*Revision, error) {
	productID = strings.TrimSpace(productID)
	if productID == "" || len(productID) > maxProductIDSize {
		return nil, &InvalidError{Message: "a product is required"}
	}
	if len(placements) == 0 {
		return nil, &InvalidError{Message: "place a design on at least one side"}
	}
	revision := &Revision{ID: id, Scope: scope, ProductID: productID, TemplateID: template.ID}
	used := make(map[string]TemplateSide, len(placements))
	for _, placement := range placements {
		side, ok := template.Side(placement.Side)
		if !ok {
			return nil, &InvalidError{Message: fmt.Sprintf("the product has no side %q", placement.Side)}
		}
		if _, ok := used[side.Name]; ok {
			return nil, &InvalidError{Message: fmt.Sprintf("side %q has two designs", side.Name)}
		}
		for _, other := range used {
			if slices.Contains(side.Overlaps, other.Name) || slices.Contains(other.Overlaps, side.Name) {
				return nil, &InvalidError{Message: fmt.Sprintf(
					"sides %q and %q share a part of the product; use one of them", side.Name, other.Name,
				)}
			}
		}
		used[side.Name] = side
		if err := placement.check(side); err != nil {
			return nil, err
		}
		placement.DPI = placement.dpi()
		revision.Placements = append(revision.Placements, placement)
	}
	return revision, nil
}

func (r Revision) Placement(side string) (Placement, bool) {
	for _, placement := range r.Placements {
		if placement.Side == side {
			return placement, true
		}
	}
	return Placement{}, false
}

func (p Placement) dpi() float64 {
	return float64(p.Art.Width) / (p.WidthMM / mmPerInch)
}

func (p Placement) check(side TemplateSide) error {
	for _, value := range []float64{p.CenterXMM, p.CenterYMM, p.WidthMM, p.RotationDegrees} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return &InvalidError{Message: "position, width and rotation must be numbers"}
		}
	}
	if math.Abs(p.RotationDegrees) > 360 {
		return &InvalidError{Message: "rotation must be between -360 and 360 degrees"}
	}
	if p.WidthMM < 1 || p.WidthMM > maxWidthFactor*side.PrintWidthMM {
		return &InvalidError{Message: fmt.Sprintf(
			"width must be between 1 and %.0f mm", maxWidthFactor*side.PrintWidthMM,
		)}
	}
	halfWidth, halfHeight := p.halfBounds()
	if p.CenterXMM+halfWidth <= 0 || p.CenterXMM-halfWidth >= side.PrintWidthMM ||
		p.CenterYMM+halfHeight <= 0 || p.CenterYMM-halfHeight >= side.PrintHeightMM {
		return &InvalidError{Message: fmt.Sprintf("the design on side %q is outside the print area", side.Name)}
	}
	return nil
}

// halfBounds is half the size of the box around the rotated design.
func (p Placement) halfBounds() (float64, float64) {
	width := p.WidthMM / 2
	height := width * float64(p.Art.Height) / float64(p.Art.Width)
	sin, cos := math.Sincos(p.RotationDegrees * math.Pi / 180)
	sin, cos = math.Abs(sin), math.Abs(cos)
	return width*cos + height*sin, width*sin + height*cos
}
