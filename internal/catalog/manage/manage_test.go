package manage_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/audit"
	"github.com/metap-org/metap/pkg/db/migrate"
	"github.com/metap-org/metap/pkg/metadata"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/permission/policypg"
	"github.com/metap-org/metap/pkg/secrets"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/tenant-manager/provision"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/catalog"
	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/catalog/manage"
	"github.com/tuannm99/podzone/internal/catalog/manage/migrations"
	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/media/mediatest"
	"github.com/tuannm99/podzone/internal/podzone/records"
	"github.com/tuannm99/podzone/pkg/testkit"
)

type object = map[string]any

type page struct {
	t       *testing.T
	files   *mediatest.Files
	service *manage.Service
	records action.Backend
	actions *action.Registry
	admin   *permission.RequestContext
}

func open(t *testing.T) *page {
	t.Helper()
	dsn := testkit.NewDatabase(t, "catalog_page")
	require.NoError(t,
		provision.ProductMigrations(migrate.Product{Name: "catalog", FS: migrations.FS})(t.Context(), dsn))
	pool, err := pgxpool.New(context.Background(), dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	registry := metadata.NewMetadataRegistry()
	require.NoError(t, registry.RegisterAllSubmitted())
	var current atomic.Pointer[metadata.MetadataRegistry]
	current.Store(registry)
	router := tenancy.NewSingleDatabaseRouter(pool, secrets.EnvStore{})
	backend := action.WithAudit(router, &current,
		permission.NewPermissionService(policypg.NewPostgresPolicyStore(router)), audit.NewPostgresStore(pool))
	p := &page{
		t: t, files: &mediatest.Files{}, records: manage.Guard{Backend: backend}, actions: action.NewRegistry(),
		admin: &permission.RequestContext{
			TenantID: blanks.Owner.String(), UserID: uuid.NewString(), Roles: []string{"admin"}, HasRoles: true,
		},
	}
	p.service = manage.New(p.files, backend.Trusted(), blanks.Owner)
	require.NoError(t, p.service.Register(p.actions, action.Deps{Records: backend, Sink: action.NewSink(router)}))
	return p
}

func (p *page) run(name string, id uuid.UUID) error {
	_, err := p.actions.Invoke(p.t.Context(), action.Call{Entity: manage.Products, Name: name, ID: id, RC: p.admin})
	return err
}

func (p *page) set(id uuid.UUID, fields object) error {
	now, err := p.records.Get(p.t.Context(), manage.Products, id, p.admin)
	require.NoError(p.t, err)
	_, err = p.records.Update(
		p.t.Context(), manage.Products, id, now.Record.Version, records.Object(fields), p.admin, nil,
	)
	return err
}

// shown is what the editor gets.
func (p *page) shown() map[string]design.Template {
	require.NoError(p.t, p.service.Tell(p.t.Context()))
	answer := httptest.NewRecorder()
	catalog.New(p.files).Handler().ServeHTTP(
		answer, httptest.NewRequest(http.MethodGet, "/public/product-templates", nil),
	)
	require.Equal(p.t, 200, answer.Code)
	var list struct{ Data []design.Template }
	require.NoError(p.t, json.Unmarshal(answer.Body.Bytes(), &list))
	out := map[string]design.Template{}
	for _, one := range list.Data {
		out[one.Key] = one
	}
	return out
}

func photo(shade color.Color) image.Image {
	out := image.NewNRGBA(image.Rect(0, 0, catalog.MockupSize, catalog.MockupSize))
	for y := range catalog.MockupSize {
		for x := range catalog.MockupSize {
			out.Set(x, y, shade)
		}
	}
	return out
}

func (p *page) upload(kind string, content []byte) (code int, out struct{ File, Shading, Displacement string }) {
	answer := httptest.NewRecorder()
	p.service.Upload(answer, httptest.NewRequest(http.MethodPost, "/?kind="+kind, bytes.NewReader(content)))
	body := struct{ Data any }{&out}
	require.NoError(p.t, json.Unmarshal(answer.Body.Bytes(), &body))
	return answer.Code, out
}

func TestAProductFromThePageIsInTheEditor(t *testing.T) {
	p := open(t)
	var white bytes.Buffer
	require.NoError(t, jpeg.Encode(&white, photo(color.Gray{Y: 230}), nil))
	code, base := p.upload("photo", white.Bytes())
	require.Equal(t, 201, code)
	require.NotEmpty(t, base.Displacement)
	code, _ = p.upload("photo", []byte("no photo"))
	assert.Equal(t, 422, code)

	surface := object{
		"side":         "front",
		"corners":      []object{{"x": 700, "y": 480}, {"x": 1300, "y": 480}, {"x": 1300, "y": 1280}, {"x": 700, "y": 1280}},
		"displacement": base.Displacement, "displacementPx": 6,
	}
	view := object{
		"name": "front", "kind": "angle", "base": base.File, "shading": base.Shading, "surfaces": []object{surface},
	}
	product := object{
		"key": "cap", "name": "Cap", "productType": "Hat", "source": "Us", "license": "Ours",
	}
	made, err := p.records.Create(t.Context(), manage.Products, records.Object(product), p.admin, nil)
	require.NoError(t, err)
	id := made.ID
	require.ErrorContains(t, p.run("publish", id), "not complete")
	require.NoError(t, p.set(id, object{
		"colors": []object{{"name": "White", "hex": "#ffffff"}, {"name": "Black", "hex": "#111111"}},
		"sides":  []object{{"name": "front", "widthMm": 100, "heightMm": 60, "view": "front"}},
		"views":  []object{view},
	}))
	require.ErrorContains(t, p.run("publish", id), "needs a photo in Black")
	require.NoError(t, p.set(id, object{"colors": []object{{"name": "White", "hex": "#ffffff"}}}))
	assert.Empty(t, p.shown())

	require.NoError(t, p.run("publish", id))
	first := p.shown()["cap"]
	assert.Equal(t, "Cap", first.Name)
	whole, err := (&blanks.Reader{Files: p.files}).Get(t.Context(), first.ID)
	require.NoError(t, err)
	assert.Equal(t, catalog.MockupSize, whole.Views[0].Width)
	mask, _, err := p.files.Get(t.Context(), blanks.Owner, whole.Views[0].Surfaces[0].Mask)
	require.NoError(t, err)
	open, err := png.Decode(bytes.NewReader(mask))
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, color.NRGBAModel.Convert(open.At(5, 5)))

	// A change is not seen before it is published, and old versions stay.
	require.NoError(t, p.set(id, object{"name": "Better cap"}))
	assert.Equal(t, "Cap", p.shown()["cap"].Name)
	require.NoError(t, p.run("publish", id))
	assert.Equal(t, "Better cap", p.shown()["cap"].Name)
	_, err = (&blanks.Reader{Files: p.files}).Get(t.Context(), first.ID)
	require.NoError(t, err)

	require.Error(t, p.set(id, object{"status": "draft"}))
	require.Error(t, p.set(id, object{"key": "hat"}))
	now, err := p.records.Get(t.Context(), manage.Products, id, p.admin)
	require.NoError(t, err)
	_, err = p.records.Delete(t.Context(), manage.Products, id, now.Record.Version, p.admin, nil)
	require.ErrorContains(t, err, "Withdraw")
	require.NoError(t, p.run("withdraw", id))
	assert.Empty(t, p.shown())
	require.Error(t, p.run("withdraw", id))
	require.NoError(t, p.run("publish", id), "it can come back")

	// The storage has files that nobody may name.
	view["base"] = "catalog/latest.json"
	require.NoError(t, p.set(id, object{"views": []object{view}}))
	require.ErrorContains(t, p.run("publish", id), "missing")

	// A product that comes with podzone keeps its key.
	require.NoError(t, blanks.FromFolders.Write(t.Context(), p.files, map[string]uuid.UUID{"cap": first.ID}))
	require.Error(t, p.run("publish", id))
}

func TestATestPrintShowsTheGrid(t *testing.T) {
	p := &page{t: t, files: &mediatest.Files{}}
	p.service = manage.New(p.files, nil, blanks.Owner)
	var white bytes.Buffer
	require.NoError(t, png.Encode(&white, photo(color.White)))
	_, base := p.upload("photo", white.Bytes())
	in, err := json.Marshal(object{
		"view": object{
			"name": "front", "base": base.File, "shading": base.Shading,
			"surfaces": []object{{
				"side": "front", "displacement": base.Displacement, "displacementPx": 6,
				"corners": []object{{"x": 500, "y": 500}, {"x": 1500, "y": 500}, {"x": 1500, "y": 1500}, {"x": 500, "y": 1500}},
			}},
		},
		"sides": []object{{"name": "front", "widthMm": 254, "heightMm": 254}}, "color": object{"name": "White"},
	})
	require.NoError(t, err)
	answer := httptest.NewRecorder()
	p.service.TestPrint(answer, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(in)))
	require.Equal(t, 200, answer.Code, answer.Body)
	drawn, err := jpeg.Decode(answer.Body)
	require.NoError(t, err)
	at := func(x, y int) color.NRGBA {
		shade, _ := color.NRGBAModel.Convert(drawn.At(x, y)).(color.NRGBA)
		return shade
	}
	assert.Greater(t, at(100, 100).G, uint8(240), "nothing outside of the print area")
	assert.Less(t, at(251, 500).G, uint8(150), "its edge")
	assert.Greater(t, at(330, 330).G, uint8(200), "between the lines")
}
