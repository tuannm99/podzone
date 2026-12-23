package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"time"
	"unicode/utf8"
)

const (
	MaxDocumentBytes = 2 << 20

	documentVersion  = 1
	maxPlaces        = 20
	maxLayers        = 100
	maxLayerDepth    = 5
	maxGuides        = 100
	maxLayerName     = 200
	maxIDLength      = 100
	maxMillimeters   = 100_000
	minLayerMM       = 0.1
	plainToleranceMM = 0.05
	mmPerInch        = 25.4
	printDPI         = 300
	layerImage       = "image"
	layerText        = "text"
	layerShape       = "shape"
	layerPaint       = "paint"
	layerGroup       = "group"
	normalBlend      = "normal"
	maxProductID     = 100
)

// The names are those of CSS and canvas.
var blends = []string{
	normalBlend, "multiply", "screen", "overlay", "darken", "lighten", "color-dodge", "color-burn",
	"hard-light", "soft-light", "difference", "exclusion",
}

// Document is what a person draws for a product: layers for each print place. Lengths are
// millimeters from the top left corner of the place. The editor has the same types in
// frontend-v2/src/app/features/backoffice/design/editor/core/document.ts.
type Document struct {
	Version int              `json:"version"`
	Places  map[string]Place `json:"places"`
}

type Place struct {
	// Layers are from bottom to top.
	Layers []Layer `json:"layers"`
	Guides []Guide `json:"guides"`
}

type Guide struct {
	Axis string  `json:"axis"`
	At   float64 `json:"at"`
}

type Layer struct {
	ID      string  `json:"id"`
	Type    string  `json:"type"`
	Name    string  `json:"name"`
	Hidden  bool    `json:"hidden"`
	Locked  bool    `json:"locked"`
	Opacity float64 `json:"opacity"`
	Blend   string  `json:"blend"`
	// Every layer but a group has a box and exactly one of the contents below it.
	*Box
	DesignID string `json:"designId,omitzero"`
	Text     *Text  `json:"text,omitzero"`
	Shape    *Shape `json:"shape,omitzero"`
	Paint    *Paint `json:"paint,omitzero"`
	// Clip shows the layer only where the next lower layer without it is.
	Clip    bool       `json:"clip,omitzero"`
	Crop    *Crop      `json:"crop,omitzero"`
	Mask    []MaskStep `json:"mask,omitzero"`
	Retouch []Retouch  `json:"retouch,omitzero"`
	Warp    Warp       `json:"warp,omitzero"`
	Adjust  *Adjust    `json:"adjust,omitzero"`
	Effects *Effects   `json:"effects,omitzero"`
	Pattern *Pattern   `json:"pattern,omitzero"`
	// Layers are only in a group.
	Layers []Layer `json:"layers,omitzero"`
}

// Box is where a layer is: its center, its size before turning, and the rotation.
type Box struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	// Rotation is clockwise, in degrees.
	Rotation float64 `json:"rotation"`
	FlipX    bool    `json:"flipX"`
	FlipY    bool    `json:"flipY"`
}

// ParseDocument reads a document from a browser. It accepts nothing that it does not know.
func ParseDocument(text string) (*Document, error) {
	if len(text) > MaxDocumentBytes {
		return nil, invalidf("the design has more than %d MB of settings", MaxDocumentBytes>>20)
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(text)))
	decoder.DisallowUnknownFields()
	var document Document
	if err := decoder.Decode(&document); err != nil {
		return nil, invalidf("the design cannot be read: %v", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, invalidf("the design cannot be read: text after its end")
	}
	return &document, document.check()
}

func (d Document) check() error {
	if d.Version != documentVersion {
		return invalidf("the design has the unknown version %d", d.Version)
	}
	if len(d.Places) > maxPlaces {
		return invalidf("a design has at most %d print places", maxPlaces)
	}
	ids := map[string]bool{}
	for side, place := range d.Places {
		if side == "" || len(side) > maxIDLength {
			return invalidf("a print place has no name")
		}
		if place.Layers == nil || place.Guides == nil {
			return invalidf("a print place needs layers and guides")
		}
		if len(place.Guides) > maxGuides {
			return invalidf("a print place has at most %d guides", maxGuides)
		}
		for _, guide := range place.Guides {
			if (guide.Axis != "x" && guide.Axis != "y") || math.Abs(guide.At) > maxMillimeters {
				return invalidf("a guide is not valid")
			}
		}
		if err := checkLayers(place.Layers, 1, ids); err != nil {
			return err
		}
	}
	return nil
}

func checkLayers(layers []Layer, depth int, ids map[string]bool) error {
	if len(layers) > 0 && depth > maxLayerDepth {
		return invalidf("groups cannot be nested any deeper")
	}
	for _, layer := range layers {
		if layer.ID == "" || len(layer.ID) > maxIDLength || ids[layer.ID] {
			return invalidf("every layer needs an id of its own")
		}
		ids[layer.ID] = true
		if len(ids) > maxLayers {
			return invalidf("a design has at most %d layers", maxLayers)
		}
		if err := layer.check(); err != nil {
			return err
		}
		if err := checkLayers(layer.Layers, depth+1, ids); err != nil {
			return err
		}
	}
	return nil
}

func (l Layer) check() error {
	if utf8.RuneCountInString(l.Name) > maxLayerName {
		return invalidf("the name of a layer has at most %d characters", maxLayerName)
	}
	if l.Opacity < 0 || l.Opacity > 1 {
		return invalidf("the opacity of layer %q must be between 0 and 1", l.Name)
	}
	if !slices.Contains(blends, l.Blend) {
		return invalidf("layer %q has the unknown blend mode %q", l.Name, l.Blend)
	}
	contents := map[string]bool{
		layerGroup: l.Layers != nil,
		layerImage: l.DesignID != "",
		layerText:  l.Text != nil,
		layerShape: l.Shape != nil,
		layerPaint: l.Paint != nil,
	}
	if _, known := contents[l.Type]; !known {
		return invalidf("layer %q has the unknown type %q", l.Name, l.Type)
	}
	for kind, present := range contents {
		if present != (kind == l.Type) {
			return invalidf("layer %q must have the content of its type and no other", l.Name)
		}
	}
	if (l.Box == nil) != (l.Type == layerGroup) {
		return invalidf("layer %q has no position, or is a group with one", l.Name)
	}
	if l.Type == layerGroup {
		if l.changed() {
			return invalidf("group %q has settings that only a layer can have", l.Name)
		}
		return nil
	}
	if math.Abs(l.X) > maxMillimeters || math.Abs(l.Y) > maxMillimeters || math.Abs(l.Rotation) > 360 ||
		l.Width < minLayerMM || l.Height < minLayerMM || l.Width > maxMillimeters || l.Height > maxMillimeters {
		return invalidf("the position or size of layer %q is not valid", l.Name)
	}
	if err := l.checkPixels(); err != nil {
		return err
	}
	switch l.Type {
	case layerPaint:
		return l.Paint.check(l.Name)
	case layerText:
		return l.Text.check(l.Name)
	case layerShape:
		return l.Shape.check(l.Name)
	default:
		if len(l.DesignID) > maxIDLength {
			return invalidf("layer %q has no picture", l.Name)
		}
		return nil
	}
}

// DesignIDs are the pictures in the document, also the hidden ones, in order.
func (d Document) DesignIDs() []string {
	var ids []string
	var collect func(layers []Layer)
	collect = func(layers []Layer) {
		for _, layer := range layers {
			if layer.DesignID != "" {
				ids = append(ids, layer.DesignID)
			}
			collect(layer.Layers)
		}
	}
	for _, place := range d.Places {
		collect(place.Layers)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func (l Layer) visible() bool { return !l.Hidden && l.Opacity > 0 }

// visibleArt is what is printed, without the groups.
func visibleArt(layers []Layer) []Layer {
	var out []Layer
	// A clipped layer is hidden with the one that it is clipped to.
	base := true
	for _, layer := range layers {
		if !layer.Clip {
			base = layer.visible()
		}
		switch {
		case !layer.visible() || !base:
		case layer.Type == layerGroup:
			out = append(out, visibleArt(layer.Layers)...)
		default:
			out = append(out, layer)
		}
	}
	return out
}

// plainImage returns the only layer when it is one unchanged picture. The Mockup service then
// uses the original file. The editor has the same rule.
func (p Place) plainImage(designs map[string]Design) (Layer, bool) {
	var only []Layer
	for _, layer := range p.Layers {
		if layer.visible() {
			only = append(only, layer)
		}
	}
	if len(only) != 1 || only[0].Type != layerImage {
		return Layer{}, false
	}
	layer := only[0]
	image := designs[layer.DesignID].Image
	if image.Width == 0 || layer.Opacity < 1 || layer.Blend != normalBlend || layer.FlipX || layer.FlipY ||
		layer.changed() {
		return Layer{}, false
	}
	height := layer.Width * float64(image.Height) / float64(image.Width)
	return layer, math.Abs(height-layer.Height) <= plainToleranceMM
}

func (l Layer) dpi(image DesignImage) float64 {
	var crop Crop
	if l.Crop != nil {
		crop = *l.Crop
	}
	wider, higher := l.Warp.stretch()
	return mmPerInch * min(
		float64(image.Width)*(1-crop.Left-crop.Right)/(l.Width*wider),
		float64(image.Height)*(1-crop.Top-crop.Bottom)/(l.Height*higher),
	)
}

// PrintPlace is a print place of a product, from the Mockup service.
type PrintPlace struct {
	WidthMM  float64
	HeightMM float64
}

// Template is what must be known about a product to print on it.
type Template struct {
	Places map[string]PrintPlace
	MinDPI float64
}

// drawnPixels is the size of the print file.
func (p PrintPlace) drawnPixels() (int, int) {
	return int(math.Round(p.WidthMM / mmPerInch * printDPI)), int(math.Round(p.HeightMM / mmPerInch * printDPI))
}

// Placements turn the document into one picture for each print place. designs has every
// picture of the document and of drawn, which are the files that the editor drew, by place.
func (d Document) Placements(
	template Template,
	designs map[string]Design,
	drawn map[string]string,
) ([]PlacedDesign, error) {
	var out []PlacedDesign
	sides := make([]string, 0, len(d.Places))
	for side := range d.Places {
		sides = append(sides, side)
	}
	slices.Sort(sides)
	for _, side := range sides {
		place := d.Places[side]
		art := visibleArt(place.Layers)
		if len(art) == 0 {
			continue
		}
		area, ok := template.Places[side]
		if !ok {
			return nil, invalidf("the product has no side %q", side)
		}
		// A drawn file always has the full resolution, so the pictures in it are checked.
		for _, layer := range art {
			if layer.Type != layerImage {
				continue
			}
			if dpi := layer.dpi(designs[layer.DesignID].Image); dpi < template.MinDPI {
				return nil, &PreconditionError{Message: fmt.Sprintf(
					"%q on side %q has %.0f DPI, but a print needs at least %.0f; make it smaller or use a larger file",
					layer.Name, side, math.Floor(dpi), template.MinDPI,
				)}
			}
		}
		placed, err := place.placed(side, area, designs, drawn[side])
		if err != nil {
			return nil, err
		}
		out = append(out, placed)
	}
	if len(out) == 0 {
		return nil, invalidf("place a design on at least one side")
	}
	return out, nil
}

func (p Place) placed(side string, area PrintPlace, designs map[string]Design, drawnID string) (PlacedDesign, error) {
	if layer, ok := p.plainImage(designs); ok {
		return PlacedDesign{Design: designs[layer.DesignID], Placement: Placement{
			Side: side, DesignID: layer.DesignID, CenterXMM: layer.X, CenterYMM: layer.Y,
			WidthMM: layer.Width, RotationDegrees: layer.Rotation,
		}}, nil
	}
	drawing, ok := designs[drawnID]
	if !ok || !drawing.Drawn {
		return PlacedDesign{}, &PreconditionError{Message: fmt.Sprintf("side %q was not drawn", side)}
	}
	if width, height := area.drawnPixels(); drawing.Image.Width != width || drawing.Image.Height != height {
		return PlacedDesign{}, &PreconditionError{Message: fmt.Sprintf(
			"the drawing of side %q must have %d x %d pixels", side, width, height,
		)}
	}
	return PlacedDesign{Design: drawing, Placement: Placement{
		Side: side, DesignID: drawnID, CenterXMM: area.WidthMM / 2, CenterYMM: area.HeightMM / 2, WidthMM: area.WidthMM,
	}}, nil
}

// Draft is the design of a product that people work on. It changes; a revision does not.
type Draft struct {
	Scope      Scope
	ProductID  string
	TemplateID string
	Document   Document
	// Number goes up with each change.
	Number int64
	// RevisionID is the revision that was made of exactly this draft, or empty.
	RevisionID string
	UpdatedAt  time.Time
}

func NewDraft(scope Scope, productID string, templateID string, document Document, number int64) (*Draft, error) {
	if productID == "" || len(productID) > maxProductID {
		return nil, invalidf("a product is required")
	}
	if templateID == "" || len(templateID) > maxIDLength {
		return nil, invalidf("a product template is required")
	}
	if number < 0 {
		return nil, invalidf("the number of the draft is not valid")
	}
	return &Draft{
		Scope: scope, ProductID: productID, TemplateID: templateID, Document: document, Number: number,
	}, nil
}

func invalidf(format string, values ...any) error {
	return &InvalidError{Message: fmt.Sprintf(format, values...)}
}
