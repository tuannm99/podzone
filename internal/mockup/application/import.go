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
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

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
	maxCorner        = 10 * MockupSize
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
	Views       []ManifestView  `json:"views"`
	Colors      []ManifestColor `json:"colors"`
}

// ManifestSide is a place for a print.
type ManifestSide struct {
	Name     string  `json:"name"`
	WidthMM  float64 `json:"widthMm"`
	HeightMM float64 `json:"heightMm"`
	// View is the photo of the editor.
	View string `json:"view"`
	// Overlaps are sides that share a part of the product with this one.
	Overlaps []string `json:"overlaps,omitempty"`
}

// ManifestView is one photo. It names files in the folder.
type ManifestView struct {
	Name string `json:"name"`
	// Kind is angle, detail or scene.
	Kind    string `json:"kind"`
	Base    string `json:"base"`
	Mask    string `json:"mask"`
	Shading string `json:"shading"`
	// Bases name a photo in a color, by the name of the color.
	Bases    map[string]string `json:"bases,omitempty"`
	Surfaces []ManifestSurface `json:"surfaces"`
}

type ManifestSurface struct {
	Side string `json:"side"`
	// Corners are top left, top right, bottom right and bottom left, in pixels.
	Corners      [4]domain.Point `json:"corners"`
	Mask         string          `json:"mask"`
	Displacement string          `json:"displacement"`
	// DisplacementPx is how far the map moves the design at most.
	DisplacementPx float64 `json:"displacementPx"`
}

type ManifestColor struct {
	Name string `json:"name"`
	Hex  string `json:"hex"`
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
	layers, err := readLayers(root, manifest.Views)
	if err != nil {
		return nil, nil, err
	}
	var files []templateFile
	add := func(name string, asMask bool) (string, error) {
		file := layers[layerFile{name, asMask}]
		sum := sha256.Sum256(file.data)
		file.key = "templates/" + manifest.Key + "/" + hex.EncodeToString(sum[:])
		files = append(files, *file)
		return file.key, nil
	}
	for _, source := range manifest.Sides {
		template.Sides = append(template.Sides, domain.TemplateSide{
			Name: source.Name, PrintWidthMM: source.WidthMM, PrintHeightMM: source.HeightMM,
			View: source.View, Overlaps: source.Overlaps,
		})
	}
	for _, source := range manifest.Views {
		view, err := source.read(add)
		if err != nil {
			return nil, nil, err
		}
		template.Views = append(template.Views, view)
	}
	for _, source := range manifest.Colors {
		template.Colors = append(template.Colors, domain.TemplateColor{
			Name: strings.TrimSpace(source.Name), Hex: strings.ToLower(source.Hex),
		})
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

// read passes each file to add, which returns its storage key.
func (v ManifestView) read(add func(name string, asMask bool) (string, error)) (domain.TemplateView, error) {
	view := domain.TemplateView{
		Name: v.Name, Kind: v.Kind, ImageWidth: MockupSize, ImageHeight: MockupSize, Bases: map[string]string{},
	}
	surfaces := make([]domain.Surface, len(v.Surfaces))
	type file struct {
		name string
		key  *string
		mask bool
	}
	files := []file{
		{v.Base, &view.Layers.Base, false},
		{v.Mask, &view.Layers.Mask, true},
		{v.Shading, &view.Layers.Shading, false},
	}
	for index, source := range v.Surfaces {
		surfaces[index] = domain.Surface{
			Side: source.Side, PrintCorners: source.Corners, DisplacementPx: source.DisplacementPx,
		}
		files = append(files,
			file{source.Mask, &surfaces[index].Mask, true},
			file{source.Displacement, &surfaces[index].Displacement, false},
		)
	}
	view.Surfaces = surfaces
	var err error
	for _, file := range files {
		if *file.key, err = add(file.name, file.mask); err != nil {
			return domain.TemplateView{}, err
		}
	}
	for color, name := range v.Bases {
		if view.Bases[color], err = add(name, false); err != nil {
			return domain.TemplateView{}, err
		}
	}
	return view, nil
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
func readLayers(root *os.Root, views []ManifestView) (map[layerFile]*templateFile, error) {
	layers := map[layerFile]*templateFile{}
	for _, view := range views {
		// The first pass only asks for the names.
		_, _ = view.read(func(name string, asMask bool) (string, error) {
			layers[layerFile{name, asMask}] = &templateFile{}
			return "", nil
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
	colors := make([]string, 0, len(m.Colors))
	for _, source := range m.Colors {
		name := strings.TrimSpace(source.Name)
		if name == "" || slices.ContainsFunc(colors, func(other string) bool { return strings.EqualFold(other, name) }) {
			return fmt.Errorf("color %q needs a name of its own", source.Name)
		}
		colors = append(colors, name)
		if _, err := parseHex(source.Hex); err != nil {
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
		if err := view.check(sides, colors); err != nil {
			return fmt.Errorf("view %q: %w", view.Name, err)
		}
	}
	for _, side := range m.Sides {
		if err := side.check(sides, m.Views); err != nil {
			return fmt.Errorf("side %q: %w", side.Name, err)
		}
	}
	return nil
}

func (s ManifestSide) check(sides []string, views []ManifestView) error {
	if s.WidthMM < 10 || s.HeightMM < 10 {
		return errors.New("the print area needs at least 10 x 10 mm")
	}
	size := render.PrintSize(domain.TemplateSide{PrintWidthMM: s.WidthMM, PrintHeightMM: s.HeightMM})
	if float64(size.X)*float64(size.Y) > maxPrintPixels {
		return fmt.Errorf("the print file would have more than %d million pixels", maxPrintPixels/1_000_000)
	}
	for _, other := range s.Overlaps {
		if other == s.Name || !slices.Contains(sides, other) {
			return fmt.Errorf("it overlaps the unknown side %q", other)
		}
	}
	if !slices.ContainsFunc(views, func(view ManifestView) bool {
		return view.Name == s.View && slices.ContainsFunc(view.Surfaces, func(surface ManifestSurface) bool {
			return surface.Side == s.Name
		})
	}) {
		return fmt.Errorf("the view %q does not show it", s.View)
	}
	return nil
}

func (v ManifestView) check(sides []string, colors []string) error {
	if !slices.Contains([]string{domain.ViewAngle, domain.ViewDetail, domain.ViewScene}, v.Kind) {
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
		if err := checkSurface(surface.DisplacementPx, surface.Corners); err != nil {
			return fmt.Errorf("side %q: %w", surface.Side, err)
		}
	}
	return nil
}

func checkSurface(displacementPx float64, corners [4]domain.Point) error {
	if displacementPx < 0 || displacementPx > maxDisplacement {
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
