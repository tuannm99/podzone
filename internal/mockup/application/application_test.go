package application_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/mockup/application"
	"github.com/tuannm99/podzone/internal/mockup/config"
	"github.com/tuannm99/podzone/internal/mockup/domain"
	"github.com/tuannm99/podzone/internal/mockup/infrastructure/repository"
	"github.com/tuannm99/podzone/internal/mockup/migrations"
	"github.com/tuannm99/podzone/internal/mockup/render"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/testkit"
)

var testScope = domain.Scope{TenantID: "tenant_a", StoreID: "store_a"}

// memoryStore is a storage in memory.
type memoryStore struct {
	mutex   sync.Mutex
	objects map[string][]byte
}

func (s *memoryStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	data, ok := s.objects[key]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *memoryStore) Size(_ context.Context, key string) (int64, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	data, ok := s.objects[key]
	if !ok {
		return 0, fs.ErrNotExist
	}
	return int64(len(data)), nil
}

func (s *memoryStore) Put(_ context.Context, key string, _ string, data []byte) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.objects[key] = bytes.Clone(data)
	return nil
}

func (s *memoryStore) Delete(_ context.Context, key string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	delete(s.objects, key)
	return nil
}

// CopyDesign reads the storage of designs, which has a prefix here.
func (s *memoryStore) CopyDesign(_ context.Context, designKey string, key string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	data, ok := s.objects["design:"+designKey]
	if !ok {
		return fs.ErrNotExist
	}
	s.objects[key] = data
	return nil
}

func (s *memoryStore) DownloadURL(_ context.Context, key string, _ string) (string, error) {
	return "get:" + key, nil
}

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

type fixture struct {
	*application.Interactor
	t        *testing.T
	worker   *application.Worker
	importer *application.Importer
	store    *memoryStore
	clock    *clock
	db       *sqlx.DB
}

func setup(t *testing.T) *fixture {
	t.Helper()
	testkit.EnsurePostgresDB(t, "mockup_application_test")
	db, err := sqlx.Connect("postgres", testkit.PostgresDSNWithDB(t, "mockup_application_test"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, migrations.Apply(t.Context(), db.DB, "postgres"))
	_, err = db.Exec(`TRUNCATE mockup_templates, design_revisions, render_jobs, render_turns CASCADE`)
	require.NoError(t, err)

	repo := repository.New(repository.Params{DB: db})
	store := &memoryStore{objects: map[string][]byte{}}
	now := &clock{now: time.Now()}
	ids := ddd.NewUUIDGenerator()
	return &fixture{
		Interactor: application.NewInteractor(repo, store, store, ids, now, config.Config{
			WarnDPI: 150, MinDPI: 100, MaxWaitingJobs: 200,
		}),
		t:        t,
		worker:   application.NewWorker(repo, store, render.New(), now, pdlog.NopLogger{}),
		importer: application.NewImporter(repo, store, ids),
		store:    store,
		clock:    now,
		db:       db,
	}
}

func (f *fixture) work() {
	f.t.Helper()
	for {
		worked, err := f.worker.RunOne(f.t.Context())
		require.NoError(f.t, err)
		if !worked {
			return
		}
	}
}

// design puts a square file into the storage of designs.
func (f *fixture) design(size int, fill color.Color) domain.Placement {
	f.t.Helper()
	const id = "sun"
	data := squarePNG(f.t, size, fill)
	sum := sha256.Sum256(data)
	art := domain.Art{
		Name: id, Key: "tenants/tenant_a/designs/" + id + "/original.png",
		PreviewKey: "tenants/tenant_a/designs/" + id + "/preview.png", SHA256: hex.EncodeToString(sum[:]),
		Width: size, Height: size, PreviewWidth: size, PreviewHeight: size,
	}
	f.store.objects["design:"+art.Key], f.store.objects["design:"+art.PreviewKey] = data, data
	return domain.Placement{DesignID: id, Art: art}
}

func squarePNG(t *testing.T, size int, fill color.Color) []byte {
	t.Helper()
	design := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			design.Set(x, y, fill)
		}
	}
	var out bytes.Buffer
	require.NoError(t, png.Encode(&out, design))
	return out.Bytes()
}

const templatesFolder = "../../../deployments/mockup-templates"

// shirtFolder is a copy of the T-shirt that a test may change. It has only the photos that the
// editor shows, so that tests render fewer images.
func shirtFolder(t *testing.T) string {
	t.Helper()
	folder := t.TempDir()
	require.NoError(t, os.CopyFS(folder, os.DirFS(filepath.Join(templatesFolder, "t-shirt"))))
	changeManifest(t, folder, func(manifest *application.Manifest) {
		manifest.Views = slices.DeleteFunc(manifest.Views, func(view application.ManifestView) bool {
			return !slices.ContainsFunc(manifest.Sides, func(side application.ManifestSide) bool {
				return side.View == view.Name
			})
		})
	})
	return folder
}

func changeManifest(t *testing.T, folder string, edit func(*application.Manifest)) {
	t.Helper()
	path := filepath.Join(folder, application.ManifestName)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var manifest application.Manifest
	require.NoError(t, json.Unmarshal(data, &manifest))
	edit(&manifest)
	data, err = json.Marshal(manifest)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
}

func TestEveryTemplateCanBeImported(t *testing.T) {
	f := setup(t)
	manifests, err := filepath.Glob(filepath.Join(templatesFolder, "*", application.ManifestName))
	require.NoError(t, err)
	assert.Len(t, manifests, 6)
	for _, manifest := range manifests {
		folder := filepath.Dir(manifest)
		template, created, err := f.importer.Import(t.Context(), folder)
		require.NoError(t, err, folder)
		assert.True(t, created, folder)
		assert.NotEmpty(t, template.Colors)
		assert.GreaterOrEqual(t, len(template.Views), 4, folder)
		for _, view := range template.Views {
			for _, surface := range view.Surfaces {
				side, ok := template.Side(surface.Side)
				require.True(t, ok)
				squeeze, whole := f.checkSurface(side, surface)
				name := template.Key + " " + view.Name + " " + side.Name
				if !whole || side.Name == "around" {
					continue
				}
				switch {
				case view.Name == "front" || view.Name == "back":
					if side.Name == view.Name {
						assert.InDelta(t, 1, squeeze, 0.05, name)
					}
				case view.Kind == domain.ViewScene && (side.Name == "front" || side.Name == "back"):
					// Folds hang down, so they hide a part of the width and never of the height.
					assert.Greater(t, squeeze, 0.95, name)
					assert.Less(t, squeeze, 1.3, name)
				}
			}
		}
	}
}

// checkSurface makes sure that the ink can only be where the template has the product, and near
// the print area. It returns how much higher than wide a square of the design looks in the middle
// of it, and whether the photo shows the whole print area.
func (f *fixture) checkSurface(side domain.TemplateSide, surface domain.Surface) (float64, bool) {
	f.t.Helper()
	layer := func(name string) image.Image {
		decoded, err := png.Decode(bytes.NewReader(f.store.objects[name]))
		require.NoError(f.t, err)
		return decoded
	}
	mask, displacement := layer(surface.Mask), layer(surface.Displacement)
	corners := surface.PrintCorners
	at := func(u, v float64) (int, int) {
		const margin = 0.03
		u, v = margin+u*(1-2*margin), margin+v*(1-2*margin)
		return int(corners[0].X + u*(corners[1].X-corners[0].X) + v*(corners[3].X-corners[0].X)),
			int(corners[0].Y + u*(corners[1].Y-corners[0].Y) + v*(corners[3].Y-corners[0].Y))
	}
	covered := 0
	for u := 0.0; u <= 1; u += 0.25 {
		for v := 0.0; v <= 1; v += 0.25 {
			if _, _, _, alpha := mask.At(at(u, v)).RGBA(); alpha == 0xffff {
				covered++
			}
		}
	}
	const reach = 100
	x, y := at(0.5, 0.5)
	shift := func(x, y int) (float64, float64) {
		pixel, _ := color.RGBAModel.Convert(displacement.At(x, y)).(color.RGBA)
		return (float64(pixel.R) - 128) / 127 * surface.DisplacementPx,
			(float64(pixel.G) - 128) / 127 * surface.DisplacementPx
	}
	left, _ := shift(x-reach, y)
	right, _ := shift(x+reach, y)
	_, top := shift(x, y-reach)
	_, bottom := shift(x, y+reach)
	across := (2*reach + right - left) * side.PrintWidthMM / (corners[1].X - corners[0].X)
	down := (2*reach + bottom - top) * side.PrintHeightMM / (corners[3].Y - corners[0].Y)
	return across / down, covered == 25
}

// Acceptance criteria 1 and 3 of slice 2 of PZEP-0028.
func TestAPrintOnTheSleeve(t *testing.T) {
	f := setup(t)
	template, _, err := f.importer.Import(t.Context(), filepath.Join(templatesFolder, "t-shirt"))
	require.NoError(t, err)
	blue := f.design(1000, color.NRGBA{B: 255, A: 255})
	front, sleeve := blue, blue
	front.Side, front.CenterXMM, front.CenterYMM, front.WidthMM = "front", 152.4, 203.2, 250
	sleeve.Side, sleeve.CenterXMM, sleeve.CenterYMM, sleeve.WidthMM = "left-sleeve", 50.8, 50.8, 90
	revision, err := f.CreateRevision(t.Context(), application.CreateRevisionCmd{
		Scope: testScope, ProductID: "product_1", TemplateID: template.ID,
		Placements: []domain.Placement{front, sleeve},
	})
	require.NoError(t, err)
	var invalid *domain.InvalidError
	_, err = f.RenderRevision(t.Context(), testScope, revision.ID, []string{"White"}, []string{"moon"})
	require.ErrorAs(t, err, &invalid)
	_, err = f.RenderRevision(t.Context(), testScope, revision.ID, []string{"White"}, []string{"left", "collar"})
	require.NoError(t, err)
	f.work()
	rendered, err := f.GetRevision(t.Context(), testScope, revision.ID)
	require.NoError(t, err)

	made := map[string]image.Image{}
	for _, job := range rendered.Renders {
		require.Equal(t, domain.JobDone, job.Status, job.Error)
		decoded, _, err := image.Decode(bytes.NewReader(f.store.objects[job.ResultKey]))
		require.NoError(t, err)
		made[job.Kind+" "+job.Side+job.View] = decoded
	}
	names := slices.Sorted(maps.Keys(made))
	assert.Equal(t, []string{
		"mockup collar", "mockup front", "mockup left", "mockup left-sleeve", "print front", "print left-sleeve",
	}, names)
	assert.Equal(t, image.Pt(1200, 1200), made["print left-sleeve"].Bounds().Size())
	for _, name := range []string{"front", "left"} {
		view, ok := template.View(name)
		require.True(t, ok)
		for _, side := range []string{"front", "left-sleeve"} {
			surface, ok := view.Surface(side)
			require.True(t, ok, "%s %s", name, side)
			x := (surface.PrintCorners[0].X + surface.PrintCorners[2].X) / 2
			y := (surface.PrintCorners[0].Y + surface.PrintCorners[2].Y) / 2
			if name == "front" && side == "left-sleeve" {
				// The front shows the half that is nearer to the chest.
				x = surface.PrintCorners[0].X*0.4 + surface.PrintCorners[2].X*0.6 - 40
			}
			r, _, b, _ := made["mockup "+name].At(int(x), int(y)).RGBA()
			assert.Greater(t, b, 2*r, "%s shows the print on %s", name, side)
		}
	}

	check := func() []string {
		problems, err := f.CheckRevision(t.Context(), application.CheckRevisionCmd{
			Scope: testScope, RevisionID: revision.ID, ProductID: "product_1", Colors: []string{"White"},
		})
		require.NoError(t, err)
		return problems
	}
	assert.Empty(t, check(), "views that nobody chose are not missing")
	_, err = f.db.Exec(`UPDATE render_jobs SET status = 'failed' WHERE view = 'collar'`)
	require.NoError(t, err)
	problems := check()
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], `the mockup "collar" is not ready in White`)
}

func TestFromRevisionToApproval(t *testing.T) {
	f := setup(t)
	template, created, err := f.importer.Import(t.Context(), shirtFolder(t))
	require.NoError(t, err)
	assert.True(t, created)

	blue := f.design(1000, color.NRGBA{B: 255, A: 255})
	place := func(width float64) *application.RenderedRevision {
		placement := blue
		placement.Side, placement.CenterXMM, placement.CenterYMM, placement.WidthMM = "front", 152.4, 203.2, width
		revision, err := f.CreateRevision(t.Context(), application.CreateRevisionCmd{
			Scope: testScope, ProductID: "product_1", TemplateID: template.ID,
			Placements: []domain.Placement{placement},
		})
		require.NoError(t, err)
		return revision
	}
	revision := place(127)
	art := revision.Placements[0].Art
	assert.Contains(t, f.store.objects, art.Key)
	assert.Contains(t, f.store.objects, art.PreviewKey)
	assert.True(t, strings.HasPrefix(art.Key, "tenants/tenant_a/art/"))
	// What happens to the design later changes nothing.
	for _, key := range []string{blue.Art.Key, blue.Art.PreviewKey} {
		f.store.objects["design:"+key] = squarePNG(t, 10, color.White)
	}
	check := func(id string, product string, colors ...string) ([]string, error) {
		return f.CheckRevision(t.Context(), application.CheckRevisionCmd{
			Scope: testScope, RevisionID: id, ProductID: product, Colors: colors,
		})
	}

	problems, err := check(revision.ID, "product_1", "white", "Purple")
	require.NoError(t, err)
	require.Len(t, problems, 3)
	assert.Contains(t, problems[0], "Purple")
	assert.Contains(t, problems[1], "print file")
	assert.Contains(t, problems[2], `the mockup "front" is not ready in White`)
	_, err = check(revision.ID, "product_2", "white")
	require.ErrorIs(t, err, domain.ErrNotFound)

	var precondition *domain.PreconditionError
	_, err = f.PrintFiles(t.Context(), testScope, revision.ID)
	require.ErrorAs(t, err, &precondition)
	_, err = f.RenderRevision(t.Context(), testScope, revision.ID, []string{"Purple"}, nil)
	require.ErrorAs(t, err, &precondition)
	_, err = f.RenderRevision(t.Context(), testScope, revision.ID, []string{"WHITE", "white", "Black"}, nil)
	require.NoError(t, err)
	f.work()

	rendered, err := f.GetRevision(t.Context(), testScope, revision.ID)
	require.NoError(t, err)
	require.Len(t, rendered.Renders, 3)
	for _, job := range rendered.Renders {
		require.Equal(t, domain.JobDone, job.Status, job.Error)
		assert.True(t, strings.HasPrefix(job.ResultKey, "tenants/tenant_a/"))
		decoded, _, err := image.Decode(bytes.NewReader(f.store.objects[job.ResultKey]))
		require.NoError(t, err)
		if job.Kind == domain.JobPrint {
			assert.Equal(t, image.Pt(3600, 4800), decoded.Bounds().Size())
			continue
		}
		assert.Equal(t, image.Pt(2000, 2000), decoded.Bounds().Size())
		// Not the white of the later design.
		_, _, b, _ := decoded.At(1000, 880).RGBA()
		r, _, _, _ := decoded.At(1000, 880).RGBA()
		assert.Greater(t, b, 3*r)
	}

	problems, err = check(revision.ID, "product_1", "white", "BLACK")
	require.NoError(t, err)
	assert.Empty(t, problems)
	files, err := f.PrintFiles(t.Context(), testScope, revision.ID)
	require.NoError(t, err)
	assert.Len(t, files, 1)

	// 1000 pixels on 10.2 inches are below 100 DPI.
	f.clock.now = f.clock.now.Add(time.Second)
	coarse := place(260)
	_, err = f.RenderRevision(t.Context(), testScope, coarse.ID, []string{"White"}, nil)
	require.NoError(t, err)
	f.work()
	problems, err = check(coarse.ID, "product_1", "White")
	require.NoError(t, err)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "98 DPI")

	page, err := f.ListRevisions(t.Context(), testScope, "product_1", collection.Query{})
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	assert.Len(t, page.Items[1].Renders, 3)

	// Only the images of the revision that passed the check outlive the cleanup.
	f.clock.now = f.clock.now.Add(40 * 24 * time.Hour)
	require.NoError(t, f.worker.CleanUp(t.Context()))
	kept, err := f.PrintFiles(t.Context(), testScope, revision.ID)
	require.NoError(t, err)
	assert.Contains(t, f.store.objects, kept[0].ResultKey)
	assert.Contains(t, f.store.objects, art.Key)
	gone, err := f.GetRevision(t.Context(), testScope, coarse.ID)
	require.NoError(t, err)
	assert.Empty(t, gone.Renders)
}

func TestARenderThatFailsIsTriedAgain(t *testing.T) {
	f := setup(t)
	template, _, err := f.importer.Import(t.Context(), shirtFolder(t))
	require.NoError(t, err)
	placement := f.design(300, color.Black)
	placement.Side, placement.CenterXMM, placement.CenterYMM, placement.WidthMM = "back", 100, 100, 50
	revision, err := f.CreateRevision(t.Context(), application.CreateRevisionCmd{
		Scope: testScope, ProductID: "p", TemplateID: template.ID,
		Placements: []domain.Placement{placement},
	})
	require.NoError(t, err)
	key := revision.Placements[0].Art.Key
	original := f.store.objects[key]
	delete(f.store.objects, key)
	_, err = f.RenderRevision(t.Context(), testScope, revision.ID, []string{"Red"}, nil)
	require.NoError(t, err)
	for range domain.MaxJobAttempts {
		f.work()
		_, err = f.db.Exec(`UPDATE render_jobs SET available_at = NOW()`)
		require.NoError(t, err)
	}
	status := func() map[string]domain.Job {
		current, err := f.GetRevision(t.Context(), testScope, revision.ID)
		require.NoError(t, err)
		out := map[string]domain.Job{}
		for _, job := range current.Renders {
			out[job.Kind] = job
		}
		return out
	}
	assert.Equal(t, domain.JobFailed, status()[domain.JobPrint].Status)
	assert.Equal(t, "an internal error occurred", status()[domain.JobPrint].Error)
	assert.Equal(t, domain.JobDone, status()[domain.JobMockup].Status, "the preview is enough for a small mockup")

	f.store.objects[key] = original
	_, err = f.RenderRevision(t.Context(), testScope, revision.ID, []string{"Red"}, nil)
	require.NoError(t, err)
	f.work()
	assert.Equal(t, domain.JobDone, status()[domain.JobPrint].Status)
}

func TestARevisionNeedsArtOfItsWorkspace(t *testing.T) {
	f := setup(t)
	template, _, err := f.importer.Import(t.Context(), shirtFolder(t))
	require.NoError(t, err)
	placement := f.design(300, color.Black)
	placement.Side, placement.CenterXMM, placement.CenterYMM, placement.WidthMM = "front", 100, 100, 50
	create := func(scope domain.Scope) error {
		_, err := f.CreateRevision(t.Context(), application.CreateRevisionCmd{
			Scope: scope, ProductID: "p", TemplateID: template.ID, Placements: []domain.Placement{placement},
		})
		return err
	}
	var invalid *domain.InvalidError
	require.ErrorAs(t, create(domain.Scope{TenantID: "other", StoreID: "store_a"}), &invalid)
	delete(f.store.objects, "design:"+placement.Art.Key)
	require.Error(t, create(testScope))
	page, err := f.ListRevisions(t.Context(), testScope, "p", collection.Query{})
	require.NoError(t, err)
	assert.Empty(t, page.Items, "no revision without its files")
}

func TestImportTemplate(t *testing.T) {
	f := setup(t)
	folder := shirtFolder(t)
	path := filepath.Join(folder, application.ManifestName)
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	change := func(edit func(*application.Manifest)) (*domain.Template, bool, error) {
		var manifest application.Manifest
		require.NoError(t, json.Unmarshal(original, &manifest))
		edit(&manifest)
		encoded, err := json.Marshal(manifest)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, encoded, 0o600))
		return f.importer.Import(t.Context(), folder)
	}

	first, created, err := change(func(*application.Manifest) {})
	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, 1, first.Version)
	same, created, err := change(func(*application.Manifest) {})
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, first.ID, same.ID)
	second, created, err := change(func(m *application.Manifest) { m.Colors[2].Hex = "#aaaaaa" })
	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, 2, second.Version)
	mask, err := png.Decode(bytes.NewReader(f.store.objects[first.Views[0].Layers.Mask]))
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{R: 255, G: 255, B: 255}, color.NRGBAModel.Convert(mask.At(5, 5)))
	assert.Equal(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, color.NRGBAModel.Convert(mask.At(1000, 1000)))

	require.NoError(t, os.WriteFile(filepath.Join(folder, "small.png"), squarePNG(t, 10, color.White), 0o600))
	for name, test := range map[string]struct {
		edit   func(*application.Manifest)
		reason string
	}{
		// Acceptance criterion 8.
		"no source":     {func(m *application.Manifest) { m.Source = " " }, "source is required"},
		"no license":    {func(m *application.Manifest) { m.License = "" }, "license is required"},
		"key":           {func(m *application.Manifest) { m.Key = "../x" }, "key takes"},
		"no color":      {func(m *application.Manifest) { m.Colors = nil }, "color"},
		"color twice":   {func(m *application.Manifest) { m.Colors[1].Name = "WHITE" }, "name of its own"},
		"wrong color":   {func(m *application.Manifest) { m.Colors[1].Hex = "black" }, "#1a1a1a"},
		"unknown color": {func(m *application.Manifest) { m.Views[0].Bases["Purple"] = "a.png" }, "unknown color"},
		"unknown side":  {func(m *application.Manifest) { m.Views[0].Surfaces[0].Side = "x" }, "unknown side"},
		"unknown kind":  {func(m *application.Manifest) { m.Views[0].Kind = "x" }, "unknown kind"},
		"side twice":    {func(m *application.Manifest) { m.Sides[1].Name = "front" }, "name of its own"},
		"view twice":    {func(m *application.Manifest) { m.Views[1].Name = "front" }, "name of its own"},
		"empty view":    {func(m *application.Manifest) { m.Views[0].Surfaces = nil }, "shows no side"},
		"main view":     {func(m *application.Manifest) { m.Sides[1].View = "collar" }, "does not show it"},
		"overlap":       {func(m *application.Manifest) { m.Sides[1].Overlaps = []string{"x"} }, "overlaps"},
		"corners": {func(m *application.Manifest) {
			corners := &m.Views[0].Surfaces[0].Corners
			corners[0], corners[1] = corners[1], corners[0]
		}, "corners"},
		"far from photo": {func(m *application.Manifest) { m.Views[0].Surfaces[0].Corners[2].X = 20001 }, "corners"},
		"print size":     {func(m *application.Manifest) { m.Sides[0].WidthMM = 5000 }, "million pixels"},
		"missing file":   {func(m *application.Manifest) { m.Views[0].Base = "none.png" }, "none.png"},
		"outside folder": {func(m *application.Manifest) { m.Views[0].Base = "../../etc/passwd" }, "escapes"},
		"image size":     {func(m *application.Manifest) { m.Views[0].Shading = "small.png" }, "2000 x 2000"},
	} {
		_, _, err := change(test.edit)
		require.ErrorContains(t, err, test.reason, name)
	}
	templates, err := f.ListTemplates(t.Context())
	require.NoError(t, err)
	require.Len(t, templates, 1)
	assert.Equal(t, 2, templates[0].Version)
}
