package manage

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
	"image/jpeg"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/kit/errcode"
	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/storage"
	"github.com/metap-org/metap/pkg/web"
	"golang.org/x/image/draw"

	"github.com/tuannm99/podzone/internal/catalog"
	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/media/render"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

const (
	linkLifetime = time.Hour
	// maxFiles is more than a product has.
	maxFiles = 1000
	// testDPI is that of the test print.
	testDPI  = 50
	testSize = 1000
	// tellEvery is how often the published products are compared with what browsers get.
	tellEvery = 5 * time.Second
)

// ourFile are the names that uploads get. The storage has other files too, which nobody may name.
var ourFile = regexp.MustCompile(`^templates/[a-z0-9-]{1,63}/[0-9a-f]{64}$`)

// Files is the storage.
type Files interface {
	storage.ObjectStore
	storage.Linker
}

// Service has the actions and routes of the page.
type Service struct {
	Files   Files
	Records action.Backend
	// Tenant is the one that all records of this program belong to.
	Tenant uuid.UUID
	// drawing lets one photo at a time be read or drawn, as each takes 100 MB for a moment.
	drawing chan struct{}
}

// New makes the service.
func New(files Files, records action.Backend, tenant uuid.UUID) *Service {
	return &Service{Files: files, Records: records, Tenant: tenant, drawing: make(chan struct{}, 1)}
}

// Register adds the actions.
func (s *Service) Register(registry *action.Registry, deps action.Deps) error {
	for _, a := range []action.Action{
		action.OnRecord(Products, actionPublish, s.publish),
		action.OnRecord(Products, actionWithdraw, s.withdraw),
	} {
		if err := a.Register(registry, deps); err != nil {
			return err
		}
	}
	return nil
}

// Mount adds the routes for photos. Who may change products may use them.
func (s *Service) Mount(r *web.Router, state *web.State) {
	// The pages ask this for every address, and show those of this program.
	web.Public(r, state).Get("/public/workspace", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": s.Tenant, "blankProducts": true}})
	})
	mayChange := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			allowed, err := state.Permissions.CanUpdateEntity(r.Context(), web.RC(r), Products)
			if err != nil {
				fail(w, err)
				return
			}
			if !allowed.Allowed {
				httpx.WriteError(w, http.StatusForbidden, errcode.Forbidden, "You may not change blank products.")
				return
			}
			next(w, r)
		}
	}
	group := web.Authenticated(r, state)
	group.Post("/blank-products/files", mayChange(s.Upload))
	group.Post("/blank-products/links", mayChange(s.links))
	group.Post("/blank-products/test-print", mayChange(s.TestPrint))
}

func fail(w http.ResponseWriter, err error) {
	var known *action.Error
	if errors.As(err, &known) {
		httpx.WriteError(w, int(known.Status), known.Code, known.Message)
		return
	}
	slog.Error("catalog: blank products", "error", err)
	httpx.WriteError(w, http.StatusInternalServerError, errcode.InternalError, "Internal server error.")
}

func refused(format string, values ...any) error {
	return action.Conflict("rule_refused", fmt.Sprintf(format, values...))
}

// alone waits until nobody else reads or draws a photo.
func (s *Service) alone(ctx context.Context) (done func(), err error) {
	select {
	case s.drawing <- struct{}{}:
		return func() { <-s.drawing }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type uploadOutput struct {
	File string `json:"file"`
	// Shading and Displacement are made of a photo of the product. Other files have none.
	Shading      string `json:"shading,omitempty"`
	Displacement string `json:"displacement,omitempty"`
}

// Upload takes one file as the body: kind=photo, mask or layer. A mask is gray, white where it lets through.
func (s *Service) Upload(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if !slices.Contains([]string{"photo", "mask", "layer"}, kind) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_kind", "kind is photo, mask or layer.")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, catalog.MaxLayerBytes))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_file",
			fmt.Sprintf("The file did not arrive, or has more than %d MB.", catalog.MaxLayerBytes>>20))
		return
	}
	done, err := s.alone(r.Context())
	if err != nil {
		return
	}
	defer done()
	file, err := catalog.Layer(data, kind == "mask")
	if err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "invalid_file", "The file cannot be used: "+err.Error()+".")
		return
	}
	out, err := s.keep(r.Context(), file.Data, file.ContentType, kind == "photo")
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"data": out})
}

func (s *Service) keep(ctx context.Context, data []byte, contentType string, layers bool) (uploadOutput, error) {
	var out uploadOutput
	var err error
	if out.File, err = s.put(ctx, data, contentType); err != nil || !layers {
		return out, err
	}
	photo, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return out, err
	}
	shading, folds := layersOf(photo)
	for _, layer := range []struct {
		image image.Image
		key   *string
	}{{shading, &out.Shading}, {folds, &out.Displacement}} {
		encoded, err := render.EncodePNG(layer.image)
		if err != nil {
			return out, err
		}
		if *layer.key, err = s.put(ctx, encoded, "image/png"); err != nil {
			return out, err
		}
	}
	return out, nil
}

// put names a file by its content, as published versions share it and never change.
func (s *Service) put(ctx context.Context, data []byte, contentType string) (string, error) {
	sum := sha256.Sum256(data)
	key := "templates/made/" + hex.EncodeToString(sum[:])
	return key, s.Files.Put(ctx, blanks.Owner, key, data, contentType)
}

func (s *Service) links(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Files []string `json:"files"`
	}
	if !httpx.DecodeJSONOrFail(w, r, &in) {
		return
	}
	if len(in.Files) > maxFiles {
		httpx.WriteError(w, http.StatusBadRequest, "too_many", fmt.Sprintf("At most %d files.", maxFiles))
		return
	}
	out := make(map[string]string, len(in.Files))
	for _, file := range in.Files {
		if !ourFile.MatchString(file) {
			continue
		}
		url, err := s.Files.DownloadURL(r.Context(), blanks.Owner, file, "", linkLifetime)
		if err != nil {
			fail(w, err)
			return
		}
		out[file] = url
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

// TestPrint draws a grid on the print areas of one photo, as a design would be drawn. Nothing of it is kept.
func (s *Service) TestPrint(w http.ResponseWriter, r *http.Request) {
	var in struct {
		View  design.TemplateView   `json:"view"`
		Sides []design.TemplateSide `json:"sides"`
		Color design.TemplateColor  `json:"color"`
	}
	if !httpx.DecodeJSONOrFail(w, r, &in) {
		return
	}
	done, err := s.alone(r.Context())
	if err != nil {
		return
	}
	defer done()
	drawn, err := s.draw(r.Context(), in.View, in.Sides, in.Color)
	if err != nil {
		fail(w, err)
		return
	}
	small := image.NewRGBA(image.Rect(0, 0, testSize, testSize))
	draw.ApproxBiLinear.Scale(small, small.Rect, drawn, drawn.Bounds(), draw.Src, nil)
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	_ = jpeg.Encode(w, small, &jpeg.Options{Quality: 88})
}

func (s *Service) draw(
	ctx context.Context, view design.TemplateView, sides []design.TemplateSide, tint design.TemplateColor,
) (image.Image, error) {
	view, err := s.complete(ctx, view)
	if err != nil {
		return nil, err
	}
	var input render.Input
	if own, ok := view.Bases[tint.Name]; ok {
		view.Base = own
	} else if tint.Hex != "" {
		shade, err := render.ParseHex(tint.Hex)
		if err != nil {
			return nil, refused("%s", err)
		}
		input.Tint = &shade
	}
	for _, layer := range []struct {
		file string
		into *image.Image
	}{{view.Base, &input.Base}, {view.Mask, &input.Mask}, {view.Shading, &input.Shading}} {
		if *layer.into, err = s.image(ctx, layer.file); err != nil {
			return nil, err
		}
	}
	for _, surface := range view.Surfaces {
		index := slices.IndexFunc(sides, func(side design.TemplateSide) bool { return side.Name == surface.Side })
		if index < 0 {
			return nil, refused("The photo shows an unknown print area %q.", surface.Side)
		}
		side := sides[index]
		if !(side.WidthMM >= 10 && side.HeightMM >= 10 && side.WidthMM <= 5000 && side.HeightMM <= 5000) {
			return nil, refused("A print area has 10 to 5000 mm on each side.")
		}
		if err := catalog.CheckSurface(surface); err != nil {
			return nil, refused("Print area %s: %s.", side.Name, err)
		}
		grid := gridOf(side)
		print := render.PrintInput{
			Side: side, Surface: surface, Picture: render.Art{Image: grid, Size: grid.Bounds().Size()},
			Placement: design.Placement{
				Side: side.Name, CenterXMM: side.WidthMM / 2, CenterYMM: side.HeightMM / 2, WidthMM: side.WidthMM,
			},
		}
		if print.Mask, err = s.image(ctx, surface.Mask); err != nil {
			return nil, err
		}
		if print.Displacement, err = s.image(ctx, surface.Displacement); err != nil {
			return nil, err
		}
		input.Prints = append(input.Prints, print)
	}
	return render.Mockup(input)
}

func (s *Service) image(ctx context.Context, file string) (image.Image, error) {
	if !ourFile.MatchString(file) {
		return nil, refused("The photo is missing.")
	}
	data, found, err := s.Files.Get(ctx, blanks.Owner, file)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, refused("A file of the photo is gone. Upload it again.")
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	return decoded, err
}

// gridOf has a line each inch, which shows whether the size, the corners and the folds fit.
func gridOf(side design.TemplateSide) image.Image {
	const thick = testDPI / 12
	size := image.Pt(int(side.WidthMM/25.4*testDPI), int(side.HeightMM/25.4*testDPI))
	out := image.NewNRGBA(image.Rectangle{Max: size})
	for y := range size.Y {
		for x := range size.X {
			edge := x < 2*thick || y < 2*thick || x >= size.X-2*thick || y >= size.Y-2*thick
			switch {
			case edge:
				out.SetNRGBA(x, y, color.NRGBA{R: 200, G: 30, B: 60, A: 255})
			case x%testDPI < thick || y%testDPI < thick:
				out.SetNRGBA(x, y, color.NRGBA{R: 30, G: 90, B: 220, A: 255})
			}
		}
	}
	return out
}

// complete puts plain files where a view has none: no mask of the product means that no color tints it, and no mask of
// a print area that ink goes everywhere.
func (s *Service) complete(ctx context.Context, view design.TemplateView) (design.TemplateView, error) {
	view.Width, view.Height = catalog.MockupSize, catalog.MockupSize
	if view.Shading == "" {
		return view, refused("The photo %q is missing.", view.Name)
	}
	var err error
	if view.Mask == "" {
		if view.Mask, err = s.plain(ctx, 0); err != nil {
			return view, err
		}
	}
	view.Surfaces = slices.Clone(view.Surfaces)
	for index := range view.Surfaces {
		if surface := &view.Surfaces[index]; surface.Mask == "" {
			if surface.Mask, err = s.plain(ctx, 255); err != nil {
				return view, err
			}
		}
	}
	return view, nil
}

func (s *Service) plain(ctx context.Context, opacity uint8) (string, error) {
	out := image.NewNRGBA(image.Rect(0, 0, catalog.MockupSize, catalog.MockupSize))
	for index := range out.Pix {
		out.Pix[index] = 255
		if index%4 == 3 {
			out.Pix[index] = opacity
		}
	}
	encoded, err := render.EncodePNG(out)
	if err != nil {
		return "", err
	}
	return s.put(ctx, encoded, "image/png")
}

type none = struct{}

// publish makes a version of the product. The same content again is the same version.
func (s *Service) publish(ctx context.Context, a *action.Ctx, data product, _ none) (none, error) {
	folders, err := blanks.FromFolders.Read(ctx, s.Files)
	if err != nil {
		return none{}, err
	}
	if _, taken := folders[data.Key]; taken {
		return none{}, action.Invalid(keyField, "is that of a product that comes with podzone")
	}
	template, err := s.version(ctx, data)
	if err != nil {
		return none{}, err
	}
	if err := blanks.Publish(ctx, s.Files, template, "page-"+template.ID.String()); err != nil {
		return none{}, err
	}
	return none{}, s.set(ctx, a, action.Object{
		"status": records.Raw(published), "publishedId": records.Raw(template.ID),
		"publishedVersion": records.Raw(a.Current.Version + 1), "publishedAt": records.Raw(time.Now().UTC()),
	})
}

// version checks the product and its files.
func (s *Service) version(ctx context.Context, data product) (design.Template, error) {
	manifest := catalog.Manifest{
		Key: data.Key, Name: data.Name, ProductType: data.ProductType, Source: data.Source, License: data.License,
		Sides: data.Sides, Views: data.Views, Colors: data.Colors,
	}
	if err := manifest.Check(); err != nil {
		return design.Template{}, refused("The product is not complete: %s.", err)
	}
	template := design.Template{
		Key: data.Key, Name: data.Name, ProductType: data.ProductType, Source: data.Source, License: data.License,
		Sides: data.Sides, Colors: data.Colors,
	}
	for _, view := range data.Views {
		if view.Mask == "" {
			// The photo itself has the first color.
			for _, color := range data.Colors[1:] {
				if view.Bases[color.Name] == "" {
					return template, refused(
						"The photo %q needs a photo in %s, or a mask of the product to color it.", view.Name, color.Name,
					)
				}
			}
		}
		whole, err := s.complete(ctx, view)
		if err != nil {
			return template, err
		}
		template.Views = append(template.Views, whole)
	}
	files := map[string]bool{}
	for _, view := range template.Views {
		view.WithFiles(func(file string, _ bool) string { files[file] = true; return file })
	}
	for file := range files {
		there := ourFile.MatchString(file)
		if there {
			var err error
			if there, err = s.Files.Exists(ctx, blanks.Owner, file); err != nil {
				return template, err
			}
		}
		if !there {
			return template, refused("A file of a photo is missing. Upload it again.")
		}
	}
	content, err := json.Marshal(template)
	if err != nil {
		return template, err
	}
	template.ID = uuid.NewSHA1(blanks.Owner, append([]byte("page "), content...))
	return template, nil
}

func (s *Service) withdraw(ctx context.Context, a *action.Ctx, data product, _ none) (none, error) {
	if data.Status != published {
		return none{}, refused("The product is not published.")
	}
	return none{}, s.set(ctx, a, action.Object{"status": records.Raw(withdrawn)})
}

func (s *Service) set(ctx context.Context, a *action.Ctx, fields action.Object) error {
	return a.Step(ctx, "set the status", func(ctx context.Context) error {
		_, err := a.Records.Update(ctx, Products, a.ID, a.Current.Version, fields, a.RC, nil)
		return err
	})
}

// Run tells the program that answers browsers what is published, until ctx ends. The database is what counts: a list
// that is wrong for any reason is right again after some seconds.
func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := s.Tell(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "catalog: telling what is published", "error", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(tellEvery):
		}
	}
}

// Tell writes the list if it is another one.
func (s *Service) Tell(ctx context.Context) error {
	rc := &permission.RequestContext{
		TenantID: s.Tenant.String(), UserID: uuid.Nil.String(), Roles: []string{permission.RoleAdmin}, HasRoles: true,
	}
	all, err := records.All[product](ctx, s.Records, rc, Products, "", [2]string{"status", published})
	if err != nil {
		return err
	}
	wanted := make(map[string]uuid.UUID, len(all))
	for _, one := range all {
		id, err := uuid.Parse(one.Data.PublishedID)
		if err != nil {
			return fmt.Errorf("product %s: %w", one.ID, err)
		}
		wanted[one.Data.Key] = id
	}
	told, err := blanks.FromPages.Read(ctx, s.Files)
	if err != nil || maps.Equal(told, wanted) {
		return err
	}
	slog.InfoContext(ctx, "catalog: the published products changed", "count", len(wanted))
	return blanks.FromPages.Write(ctx, s.Files, wanted)
}
