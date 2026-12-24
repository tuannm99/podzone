package design

import (
	"math"
	"slices"
)

const (
	// MinDPI is the least that a print takes. The editor warns below WarnDPI.
	MinDPI  = 100
	WarnDPI = 150
	// PrintDPI is the resolution of a print file.
	PrintDPI = 300

	mmPerInch = 25.4
	// A picture may be larger than the print area, which then cuts it.
	maxWidthFactor = 4
)

// Picture is an uploaded file that passed its check.
type Picture struct {
	Width  int
	Height int
	SHA256 string
	// PreviewWidth is that of the small copy.
	PreviewWidth int
	// WorkWidth is that of the copy that most prints use. A picture that is not larger has none.
	WorkWidth int
	// Drawn files come from the editor and hold all layers of a side.
	Drawn bool
}

// Placement puts one picture on one side. Lengths are millimeters from the top left
// corner of the print area. The height follows from the width.
type Placement struct {
	Side            string  `json:"side"`
	PictureID       string  `json:"pictureId"`
	CenterXMM       float64 `json:"centerXMm"`
	CenterYMM       float64 `json:"centerYMm"`
	WidthMM         float64 `json:"widthMm"`
	RotationDegrees float64 `json:"rotationDegrees"`
}

// CheckPlacements refuses what cannot be printed on the product.
func CheckPlacements(template Template, placements []Placement, pictures map[string]Picture) error {
	if len(placements) == 0 {
		return invalidf("place a design on at least one side")
	}
	used := make([]TemplateSide, 0, len(placements))
	for _, placement := range placements {
		side, ok := template.Side(placement.Side)
		if !ok {
			return invalidf("the product has no side %q", placement.Side)
		}
		for _, other := range used {
			if other.Name == side.Name {
				return invalidf("side %q has two designs", side.Name)
			}
			if slices.Contains(side.Overlaps, other.Name) || slices.Contains(other.Overlaps, side.Name) {
				return invalidf(
					"sides %q and %q share a part of the product; use one of them", side.Name, other.Name,
				)
			}
		}
		used = append(used, side)
		picture, ok := pictures[placement.PictureID]
		if !ok || min(picture.Width, picture.Height) <= 0 {
			return invalidf("side %q has no picture", side.Name)
		}
		if err := placement.check(side, picture); err != nil {
			return err
		}
	}
	return nil
}

func (p Placement) check(side TemplateSide, picture Picture) error {
	for _, value := range []float64{p.CenterXMM, p.CenterYMM, p.WidthMM, p.RotationDegrees} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return invalidf("position, width and rotation must be numbers")
		}
	}
	if math.Abs(p.RotationDegrees) > 360 {
		return invalidf("rotation must be between -360 and 360 degrees")
	}
	if p.WidthMM < 1 || p.WidthMM > maxWidthFactor*side.WidthMM {
		return invalidf("width must be between 1 and %.0f mm", maxWidthFactor*side.WidthMM)
	}
	halfWidth, halfHeight := p.halfBounds(picture)
	if p.CenterXMM+halfWidth <= 0 || p.CenterXMM-halfWidth >= side.WidthMM ||
		p.CenterYMM+halfHeight <= 0 || p.CenterYMM-halfHeight >= side.HeightMM {
		return invalidf("the design on side %q is outside the print area", side.Name)
	}
	return nil
}

// halfBounds is half the size of the box around the turned picture.
func (p Placement) halfBounds(picture Picture) (float64, float64) {
	width := p.WidthMM / 2
	height := width * float64(picture.Height) / float64(picture.Width)
	sin, cos := math.Sincos(p.RotationDegrees * math.Pi / 180)
	sin, cos = math.Abs(sin), math.Abs(cos)
	return width*cos + height*sin, width*sin + height*cos
}
