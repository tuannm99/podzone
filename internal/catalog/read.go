package catalog

import (
	"bytes"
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
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/media/render"
)

const (
	ManifestName = "manifest.json"

	// MockupSize is the width and height of every photo and every mockup.
	MockupSize = 2000

	// MaxLayerBytes is the size of the largest file of a view.
	MaxLayerBytes = 30 << 20

	maxManifestBytes = 1 << 20
	maxPrintPixels   = 50_000_000
	maxDisplacement  = 100
	maxCorner        = 10 * MockupSize
)

var (
	nameKey    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	layerTypes = map[string]string{"png": "image/png", "jpeg": "image/jpeg"}
)

// Manifest describes a folder with one template. Its views name files in the folder.
type Manifest struct {
	Key         string                 `json:"key"`
	Name        string                 `json:"name"`
	ProductType string                 `json:"productType"`
	Source      string                 `json:"source"`
	License     string                 `json:"license"`
	Sides       []design.TemplateSide  `json:"sides"`
	Views       []design.TemplateView  `json:"views"`
	Colors      []design.TemplateColor `json:"colors"`
}

// File is a file of a template.
type File struct {
	Key         string
	ContentType string
	Data        []byte
}

// Read reads the template of a folder. Its files are named by their content, so an older version keeps
// its own.
func Read(folder string) (*design.Template, []File, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	return readTemplate(root)
}

func readTemplate(root *os.Root) (*design.Template, []File, error) {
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
	if err := manifest.Check(); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", ManifestName, err)
	}

	template := &design.Template{
		Key:         manifest.Key,
		Name:        strings.TrimSpace(manifest.Name),
		ProductType: strings.TrimSpace(manifest.ProductType),
		Source:      strings.TrimSpace(manifest.Source),
		License:     strings.TrimSpace(manifest.License),
		Sides:       manifest.Sides,
	}
	layers, err := readLayers(root, manifest.Views)
	if err != nil {
		return nil, nil, err
	}
	var files []File
	add := func(name string, asMask bool) string {
		file := layers[layerFile{name, asMask}]
		sum := sha256.Sum256(file.Data)
		file.Key = "templates/" + manifest.Key + "/" + hex.EncodeToString(sum[:])
		files = append(files, *file)
		return file.Key
	}
	for _, source := range manifest.Views {
		view := source.WithFiles(add)
		view.Width, view.Height = MockupSize, MockupSize
		template.Views = append(template.Views, view)
	}
	for _, source := range manifest.Colors {
		template.Colors = append(template.Colors, design.TemplateColor{
			Name: strings.TrimSpace(source.Name), Hex: strings.ToLower(source.Hex),
		})
	}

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

type layerFile struct {
	name string
	mask bool
}

// readLayers reads the files of the views on several processors, since a template can have a
// hundred photos. It stops at the first file that is wrong.
func readLayers(root *os.Root, views []design.TemplateView) (map[layerFile]*File, error) {
	layers := map[layerFile]*File{}
	for _, view := range views {
		// The first pass only asks for the names.
		view.WithFiles(func(name string, asMask bool) string {
			layers[layerFile{name, asMask}] = &File{}
			return ""
		})
	}
	var (
		readers sync.WaitGroup
		failure atomic.Pointer[error]
		free    = make(chan struct{}, runtime.GOMAXPROCS(0))
	)
	for layer, target := range layers {
		free <- struct{}{}
		if failure.Load() != nil {
			break
		}
		readers.Go(func() {
			defer func() { <-free }()
			file, err := readLayer(root, layer.name, layer.mask)
			if err != nil {
				err = fmt.Errorf("%s: %w", layer.name, err)
				failure.CompareAndSwap(nil, &err)
				return
			}
			*target = *file
		})
	}
	readers.Wait()
	if err := failure.Load(); err != nil {
		return nil, *err
	}
	return layers, nil
}

func readLayer(root *os.Root, name string, asMask bool) (*File, error) {
	data, err := readFile(root, name, MaxLayerBytes)
	if err != nil {
		return nil, err
	}
	return Layer(data, asMask)
}

// Layer checks a file of a view. A mask is gray, and becomes an image whose opacity counts.
func Layer(data []byte, asMask bool) (*File, error) {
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
	return &File{ContentType: layerTypes[format], Data: data}, nil
}

// alphaFromGray turns white into opaque and black into transparent, which is what a
// browser needs to cut an image.
func alphaFromGray(mask image.Image) *image.NRGBA {
	bounds := mask.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	if gray, ok := mask.(*image.Gray); ok {
		for y := range bounds.Dy() {
			row := out.Pix[y*out.Stride:]
			for x, value := range gray.Pix[y*gray.Stride : y*gray.Stride+bounds.Dx()] {
				row[4*x], row[4*x+1], row[4*x+2], row[4*x+3] = 255, 255, 255, value
			}
		}
		return out
	}
	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			gray, _ := color.GrayModel.Convert(mask.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.Gray)
			out.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: gray.Y})
		}
	}
	return out
}

// Check finds what is missing or does not fit together. It does not look at the files.
func (m Manifest) Check() error {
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
	colors := make([]string, 0, len(m.Colors))
	for _, source := range m.Colors {
		name := strings.TrimSpace(source.Name)
		if name == "" ||
			slices.ContainsFunc(colors, func(other string) bool { return strings.EqualFold(other, name) }) {
			return fmt.Errorf("color %q needs a name of its own", source.Name)
		}
		colors = append(colors, name)
		if _, err := render.ParseHex(source.Hex); err != nil {
			return err
		}
	}
	sides := make([]string, 0, len(m.Sides))
	for _, side := range m.Sides {
		if !nameKey.MatchString(side.Name) || slices.Contains(sides, side.Name) {
			return fmt.Errorf("side %q needs a name of its own in lower case", side.Name)
		}
		sides = append(sides, side.Name)
	}
	views := make([]string, 0, len(m.Views))
	for _, view := range m.Views {
		if !nameKey.MatchString(view.Name) || slices.Contains(views, view.Name) {
			return fmt.Errorf("view %q needs a name of its own in lower case", view.Name)
		}
		views = append(views, view.Name)
		if err := checkView(view, sides, colors); err != nil {
			return fmt.Errorf("view %q: %w", view.Name, err)
		}
	}
	for _, side := range m.Sides {
		if err := checkSide(side, sides, m.Views); err != nil {
			return fmt.Errorf("side %q: %w", side.Name, err)
		}
	}
	return nil
}

func checkSide(s design.TemplateSide, sides []string, views []design.TemplateView) error {
	if s.WidthMM < 10 || s.HeightMM < 10 {
		return errors.New("the print area needs at least 10 x 10 mm")
	}
	if width, height := s.PrintPixels(); float64(width)*float64(height) > maxPrintPixels {
		return fmt.Errorf("the print file would have more than %d million pixels", maxPrintPixels/1_000_000)
	}
	for _, other := range s.Overlaps {
		if other == s.Name || !slices.Contains(sides, other) {
			return fmt.Errorf("it overlaps the unknown side %q", other)
		}
	}
	if !slices.ContainsFunc(views, func(view design.TemplateView) bool {
		return view.Name == s.View && slices.ContainsFunc(view.Surfaces, func(surface design.Surface) bool {
			return surface.Side == s.Name
		})
	}) {
		return fmt.Errorf("the view %q does not show it", s.View)
	}
	return nil
}

func checkView(v design.TemplateView, sides []string, colors []string) error {
	if !slices.Contains([]string{design.ViewAngle, design.ViewDetail, design.ViewScene}, v.Kind) {
		return fmt.Errorf("unknown kind %q", v.Kind)
	}
	for name := range v.Bases {
		if !slices.Contains(colors, name) {
			return fmt.Errorf("it has a photo of unknown color %q", name)
		}
	}
	if len(v.Surfaces) == 0 {
		return errors.New("it shows no side")
	}
	shown := make([]string, 0, len(v.Surfaces))
	for _, surface := range v.Surfaces {
		if !slices.Contains(sides, surface.Side) || slices.Contains(shown, surface.Side) {
			return fmt.Errorf("it shows an unknown side %q, or shows it twice", surface.Side)
		}
		shown = append(shown, surface.Side)
		if err := CheckSurface(surface); err != nil {
			return fmt.Errorf("side %q: %w", surface.Side, err)
		}
	}
	return nil
}

// CheckSurface refuses corners that make no print area.
func CheckSurface(surface design.Surface) error {
	corners := surface.Corners
	if surface.DisplacementPx < 0 || surface.DisplacementPx > maxDisplacement {
		return fmt.Errorf("displacementPx must be between 0 and %d", maxDisplacement)
	}
	for index, corner := range corners {
		// A close-up shows a part of the print area.
		if max(math.Abs(corner.X), math.Abs(corner.Y)) > maxCorner {
			return errors.New("the corners of the print area are too far from the photo")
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
