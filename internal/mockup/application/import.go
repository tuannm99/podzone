package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/tuannm99/podzone/internal/mockup/domain"
	"github.com/tuannm99/podzone/internal/mockup/render"
	"github.com/tuannm99/podzone/pkg/ddd"
)

const (
	ManifestName = "manifest.json"

	// MockupSize is the width and height of every photo and every mockup.
	MockupSize = 2000

	maxLayerBytes    = 30 << 20
	maxManifestBytes = 1 << 20
	maxPrintPixels   = 50_000_000
	maxDisplacement  = 100
)

var (
	nameKey    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	layerTypes = map[string]string{"png": "image/png", "jpeg": "image/jpeg"}
)

// Manifest describes a folder with one template.
type Manifest struct {
	Key         string          `json:"key"`
	Name        string          `json:"name"`
	ProductType string          `json:"productType"`
	Source      string          `json:"source"`
	License     string          `json:"license"`
	Sides       []ManifestSide  `json:"sides"`
	Colors      []ManifestColor `json:"colors"`
}

// ManifestSide names files in the folder.
type ManifestSide struct {
	Name string `json:"name"`
	ManifestLayers
	PrintArea ManifestPrintArea `json:"printArea"`
	Scenes    []ManifestScene   `json:"scenes,omitempty"`
}

type ManifestLayers struct {
	Base         string `json:"base"`
	Mask         string `json:"mask"`
	Shading      string `json:"shading"`
	Displacement string `json:"displacement"`
	// DisplacementPx is how far the map moves the design at most.
	DisplacementPx float64 `json:"displacementPx"`
}

// ManifestScene is one more photo of a side.
type ManifestScene struct {
	Name string `json:"name"`
	ManifestLayers
	// Corners show where the print area of the side is in this photo.
	Corners [4]domain.Point `json:"corners"`
	// Bases name a photo in a color, by the name of the color.
	Bases map[string]string `json:"bases,omitempty"`
}

type ManifestPrintArea struct {
	// Corners are top left, top right, bottom right and bottom left, in pixels.
	Corners  [4]domain.Point `json:"corners"`
	WidthMM  float64         `json:"widthMm"`
	HeightMM float64         `json:"heightMm"`
}

type ManifestColor struct {
	Name string `json:"name"`
	Hex  string `json:"hex"`
	// Bases name a photo in this color, by side.
	Bases map[string]string `json:"bases,omitempty"`
}

type Importer struct {
	repo    domain.TemplateRepository
	objects domain.ObjectStore
	ids     ddd.IDGenerator
}

func NewImporter(repo domain.Repository, objects domain.ObjectStore, ids ddd.IDGenerator) *Importer {
	return &Importer{repo: repo, objects: objects, ids: ids}
}

type templateFile struct {
	key         string
	contentType string
	data        []byte
}

// Import stores the template of the folder. The same content again changes nothing,
// and other content with the same key becomes a new version.
func (i *Importer) Import(ctx context.Context, folder string) (*domain.Template, bool, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = root.Close() }()
	template, files, err := readTemplate(root)
	if err != nil {
		return nil, false, err
	}
	// Files have names of their own for each content, so an older version keeps its files.
	for _, file := range files {
		if err := i.objects.Put(ctx, file.key, file.contentType, file.data); err != nil {
			return nil, false, err
		}
	}
	id, err := i.ids.NewID("template")
	if err != nil {
		return nil, false, err
	}
	template.ID = id.String()
	return i.repo.SaveTemplate(ctx, *template)
}

func readTemplate(root *os.Root) (*domain.Template, []templateFile, error) {
	manifestData, err := readFile(root, ManifestName, maxManifestBytes)
	if err != nil {
		return nil, nil, err
	}
	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(manifestData))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", ManifestName, err)
	}
	if err := manifest.check(); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", ManifestName, err)
	}

	template := &domain.Template{
		Key:         manifest.Key,
		Name:        strings.TrimSpace(manifest.Name),
		ProductType: strings.TrimSpace(manifest.ProductType),
		Source:      strings.TrimSpace(manifest.Source),
		License:     strings.TrimSpace(manifest.License),
	}
	var files []templateFile
	add := func(name string, asMask bool) (string, error) {
		file, err := readLayer(root, name, asMask)
		if err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		sum := sha256.Sum256(file.data)
		file.key = "templates/" + manifest.Key + "/" + hex.EncodeToString(sum[:])
		files = append(files, *file)
		return file.key, nil
	}
	addLayers := func(source ManifestLayers) (domain.Layers, error) {
		var layers domain.Layers
		for _, layer := range []struct {
			name string
			key  *string
			mask bool
		}{
			{source.Base, &layers.Base, false},
			{source.Mask, &layers.Mask, true},
			{source.Shading, &layers.Shading, false},
			{source.Displacement, &layers.Displacement, false},
		} {
			var err error
			if *layer.key, err = add(layer.name, layer.mask); err != nil {
				return domain.Layers{}, err
			}
		}
		return layers, nil
	}
	for _, source := range manifest.Sides {
		side := domain.TemplateSide{
			Name: source.Name, ImageWidth: MockupSize, ImageHeight: MockupSize,
			PrintCorners: source.PrintArea.Corners,
			PrintWidthMM: source.PrintArea.WidthMM, PrintHeightMM: source.PrintArea.HeightMM,
			DisplacementPx: source.DisplacementPx,
		}
		if side.Layers, err = addLayers(source.ManifestLayers); err != nil {
			return nil, nil, err
		}
		for _, source := range source.Scenes {
			scene := domain.Scene{
				Name: source.Name, PrintCorners: source.Corners, DisplacementPx: source.DisplacementPx,
				Bases: map[string]string{},
			}
			if scene.Layers, err = addLayers(source.ManifestLayers); err != nil {
				return nil, nil, err
			}
			for color, name := range source.Bases {
				if scene.Bases[color], err = add(name, false); err != nil {
					return nil, nil, err
				}
			}
			side.Scenes = append(side.Scenes, scene)
		}
		template.Sides = append(template.Sides, side)
	}
	for _, source := range manifest.Colors {
		color := domain.TemplateColor{
			Name: strings.TrimSpace(source.Name), Hex: strings.ToLower(source.Hex), Bases: map[string]string{},
		}
		for side, name := range source.Bases {
			if color.Bases[side], err = add(name, false); err != nil {
				return nil, nil, err
			}
		}
		template.Colors = append(template.Colors, color)
	}

	// The template holds the names of its files, and those are hashes of their content.
	content, err := json.Marshal(template)
	if err != nil {
		return nil, nil, err
	}
	sum := sha256.Sum256(content)
	template.ContentHash = hex.EncodeToString(sum[:])
	return template, files, nil
}

func readFile(root *os.Root, name string, limit int64) ([]byte, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("the file has more than %d MB", limit>>20)
	}
	return data, nil
}

func readLayer(root *os.Root, name string, asMask bool) (*templateFile, error) {
	data, err := readFile(root, name, maxLayerBytes)
	if err != nil {
		return nil, err
	}
	header, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if header.Width != MockupSize || header.Height != MockupSize {
		return nil, fmt.Errorf(
			"the image has %d x %d pixels and needs %d x %d", header.Width, header.Height, MockupSize, MockupSize,
		)
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if asMask {
		if data, err = render.EncodePNG(alphaFromGray(decoded)); err != nil {
			return nil, err
		}
		format = "png"
	}
	return &templateFile{contentType: layerTypes[format], data: data}, nil
}

// alphaFromGray turns white into opaque and black into transparent, which is what a
// browser needs to cut an image.
func alphaFromGray(mask image.Image) *image.NRGBA {
	bounds := mask.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			gray, _ := color.GrayModel.Convert(mask.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.Gray)
			out.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: gray.Y})
		}
	}
	return out
}

func (m Manifest) check() error {
	if !nameKey.MatchString(m.Key) {
		return errors.New("key takes lower case letters, digits and hyphens")
	}
	for _, field := range []struct{ name, value string }{
		{"name", m.Name}, {"productType", m.ProductType}, {"source", m.Source}, {"license", m.License},
	} {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("%s is required", field.name)
		}
	}
	if len(m.Sides) == 0 || len(m.Colors) == 0 {
		return errors.New("at least one side and one color are required")
	}
	sides := make([]string, 0, len(m.Sides))
	for _, side := range m.Sides {
		if !nameKey.MatchString(side.Name) || slices.Contains(sides, side.Name) {
			return fmt.Errorf("side %q needs a name of its own in lower case", side.Name)
		}
		sides = append(sides, side.Name)
		if err := side.check(); err != nil {
			return fmt.Errorf("side %q: %w", side.Name, err)
		}
	}
	colors := make([]string, 0, len(m.Colors))
	for _, source := range m.Colors {
		name := strings.ToLower(strings.TrimSpace(source.Name))
		if name == "" || slices.Contains(colors, name) {
			return fmt.Errorf("color %q needs a name of its own", source.Name)
		}
		colors = append(colors, name)
		if _, err := parseHex(source.Hex); err != nil {
			return err
		}
		for side := range source.Bases {
			if !slices.Contains(sides, side) {
				return fmt.Errorf("color %q has a photo of unknown side %q", source.Name, side)
			}
		}
	}
	for _, side := range m.Sides {
		for _, scene := range side.Scenes {
			for name := range scene.Bases {
				if !slices.ContainsFunc(m.Colors, func(color ManifestColor) bool {
					return strings.TrimSpace(color.Name) == name
				}) {
					return fmt.Errorf("scene %q of side %q has a photo of unknown color %q", scene.Name, side.Name, name)
				}
			}
		}
	}
	return nil
}

func (s ManifestSide) check() error {
	area := s.PrintArea
	if area.WidthMM < 10 || area.HeightMM < 10 {
		return errors.New("the print area needs at least 10 x 10 mm")
	}
	size := render.PrintSize(domain.TemplateSide{PrintWidthMM: area.WidthMM, PrintHeightMM: area.HeightMM})
	if float64(size.X)*float64(size.Y) > maxPrintPixels {
		return fmt.Errorf("the print file would have more than %d million pixels", maxPrintPixels/1_000_000)
	}
	if err := checkPhoto(s.DisplacementPx, area.Corners); err != nil {
		return err
	}
	names := make([]string, 0, len(s.Scenes))
	for _, scene := range s.Scenes {
		if !nameKey.MatchString(scene.Name) || slices.Contains(names, scene.Name) {
			return fmt.Errorf("scene %q needs a name of its own in lower case", scene.Name)
		}
		names = append(names, scene.Name)
		if err := checkPhoto(scene.DisplacementPx, scene.Corners); err != nil {
			return fmt.Errorf("scene %q: %w", scene.Name, err)
		}
	}
	return nil
}

func checkPhoto(displacementPx float64, corners [4]domain.Point) error {
	if displacementPx < 0 || displacementPx > maxDisplacement {
		return fmt.Errorf("displacementPx must be between 0 and %d", maxDisplacement)
	}
	for index, corner := range corners {
		if corner.X < 0 || corner.Y < 0 || corner.X > MockupSize || corner.Y > MockupSize {
			return errors.New("the corners of the print area must be in the photo")
		}
		// Clockwise on a screen, and without a dent.
		next, after := corners[(index+1)%4], corners[(index+2)%4]
		turn := (next.X-corner.X)*(after.Y-next.Y) - (next.Y-corner.Y)*(after.X-next.X)
		if !(turn > 1) || math.IsInf(turn, 0) {
			return errors.New("the corners must be top left, top right, bottom right and bottom left")
		}
	}
	return nil
}
