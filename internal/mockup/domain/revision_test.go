package domain

import (
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testTemplate() Template {
	shows := func(name string, kind string, sides ...string) TemplateView {
		view := TemplateView{Name: name, Kind: kind}
		for _, side := range sides {
			view.Surfaces = append(view.Surfaces, Surface{Side: side})
		}
		return view
	}
	return Template{
		ID: "template_1",
		Sides: []TemplateSide{
			{Name: "front", View: "front", PrintWidthMM: 300, PrintHeightMM: 400},
			{Name: "back", View: "back", PrintWidthMM: 300, PrintHeightMM: 400},
			{Name: "sleeve", View: "sleeve", PrintWidthMM: 300, PrintHeightMM: 400},
			{Name: "around", View: "front", PrintWidthMM: 900, PrintHeightMM: 400, Overlaps: []string{"front"}},
		},
		Views: []TemplateView{
			shows("front", ViewAngle, "front", "sleeve", "around"),
			shows("back", ViewAngle, "back", "sleeve"),
			shows("sleeve", ViewAngle, "sleeve"),
			shows("collar", ViewDetail, "front"),
			shows("back-worn", ViewScene, "back"),
			shows("front-worn", ViewScene, "front", "sleeve"),
			shows("front-desk", ViewScene, "front"),
		},
		Colors: []TemplateColor{{Name: "White", Hex: "#ffffff"}, {Name: "Dark Navy", Hex: "#000033"}},
	}
}

func TestNewRevision(t *testing.T) {
	t.Parallel()
	good := Placement{
		Side: "front", DesignID: "d", CenterXMM: 150, CenterYMM: 200, WidthMM: 254,
		Art: Art{Width: 1000, Height: 500},
	}
	with := func(change func(*Placement)) []Placement {
		placement := good
		change(&placement)
		return []Placement{placement}
	}

	revision, err := NewRevision("r", Scope{}, "p", testTemplate(), []Placement{good})
	require.NoError(t, err)
	// 1000 pixels on 10 inches.
	assert.InDelta(t, 100, revision.Placements[0].DPI, 1e-9)

	var invalid *InvalidError
	for name, test := range map[string]struct {
		placements []Placement
		target     any
	}{
		"no placement":      {nil, &invalid},
		"unknown side":      {with(func(p *Placement) { p.Side = "hood" }), &invalid},
		"side twice":        {[]Placement{good, good}, &invalid},
		"not a number":      {with(func(p *Placement) { p.CenterXMM = math.NaN() }), &invalid},
		"no width":          {with(func(p *Placement) { p.WidthMM = 0 }), &invalid},
		"far too wide":      {with(func(p *Placement) { p.WidthMM = 1201 }), &invalid},
		"rotation":          {with(func(p *Placement) { p.RotationDegrees = 361 }), &invalid},
		"outside left":      {with(func(p *Placement) { p.CenterXMM = -127 }), &invalid},
		"outside below":     {with(func(p *Placement) { p.CenterYMM = 463.5 }), &invalid},
		"outside when flat": {with(func(p *Placement) { p.CenterYMM = 500 }), &invalid},
	} {
		_, err := NewRevision("r", Scope{}, "p", testTemplate(), test.placements)
		require.ErrorAs(t, err, test.target, name)
	}

	// Turned by 90 degrees the design is 254 mm high and touches the area again.
	_, err = NewRevision("r", Scope{}, "p", testTemplate(),
		with(func(p *Placement) { p.CenterYMM, p.RotationDegrees = 500, 90 }))
	require.NoError(t, err)
}

func TestSidesThatShareAPartOfTheProduct(t *testing.T) {
	t.Parallel()
	place := func(sides ...string) error {
		placements := make([]Placement, 0, len(sides))
		for _, side := range sides {
			placements = append(placements, Placement{
				Side: side, CenterXMM: 150, CenterYMM: 200, WidthMM: 100, Art: Art{Width: 10, Height: 10},
			})
		}
		_, err := NewRevision("r", Scope{}, "p", testTemplate(), placements)
		return err
	}
	require.NoError(t, place("front", "back", "sleeve"))
	require.NoError(t, place("around", "back"))
	var invalid *InvalidError
	require.ErrorAs(t, place("front", "around"), &invalid)
	require.ErrorAs(t, place("around", "front"), &invalid)
}

// Acceptance criterion 3 of slice 2 of PZEP-0028.
func TestViewsToMake(t *testing.T) {
	t.Parallel()
	with := func(sides ...string) Revision {
		var revision Revision
		for _, side := range sides {
			revision.Placements = append(revision.Placements, Placement{Side: side})
		}
		return revision
	}
	names := func(revision Revision, chosen ...string) []string {
		views, err := testTemplate().ViewsFor(revision, chosen)
		require.NoError(t, err)
		var out []string
		for _, view := range views {
			out = append(out, view.Name)
		}
		return out
	}
	assert.Equal(t, []string{"front", "front-worn"}, names(with("front")))
	assert.Equal(t, []string{"back", "back-worn"}, names(with("back")))
	assert.Equal(t, []string{"back", "sleeve", "front-worn"}, names(with("sleeve", "back"), "front-worn"))
	assert.Equal(t, []string{"front", "collar"}, names(with("front"), "collar", "front", "collar"))
	assert.Equal(t, []string{"front"}, names(with("around")), "no scene shows it")

	var invalid *InvalidError
	for _, view := range []string{"moon", "back"} {
		_, err := testTemplate().ViewsFor(with("front"), []string{view})
		require.ErrorAs(t, err, &invalid, view)
	}
}

func TestTemplateColorIgnoresCase(t *testing.T) {
	t.Parallel()
	color, ok := testTemplate().Color(" dark NAVY ")
	assert.True(t, ok)
	assert.Equal(t, "Dark Navy", color.Name)
	_, ok = testTemplate().Color("Navy")
	assert.False(t, ok)
}

func viewOf(name string, sides ...string) TemplateView {
	view := TemplateView{Name: name}
	for _, side := range sides {
		view.Surfaces = append(view.Surfaces, Surface{Side: side})
	}
	return view
}

func TestRenderJobHashCoversEverythingThatChangesTheImage(t *testing.T) {
	t.Parallel()
	placement := Placement{Side: "front", DesignID: "d", CenterXMM: 1, CenterYMM: 2, WidthMM: 3, Art: Art{SHA256: "sha"}}
	sleeve := placement
	sleeve.Side = "sleeve"
	with := func(change func(*Revision), placements ...Placement) Revision {
		revision := Revision{
			ID: "r1", Scope: Scope{TenantID: "t", StoreID: "s"}, TemplateID: "template_1", Placements: placements,
		}
		if change != nil {
			change(&revision)
		}
		return revision
	}
	front, both := viewOf("front", "front"), viewOf("front", "front", "sleeve")
	hash := func(revision Revision, view TemplateView, color string) string {
		return NewMockupJob("a", revision, view, color).InputHash
	}
	base := hash(with(nil, placement), front, "White")

	// Another revision and another job id give the same image, and so does a design that the
	// photo does not show.
	assert.Equal(t, base, NewMockupJob("b", with(func(r *Revision) { r.ID = "r2" }, placement), front, "White").InputHash)
	assert.Equal(t, base, hash(with(nil, placement, sleeve), front, "White"))
	assert.Equal(t, base, hash(with(nil, placement), both, "White"))
	assert.Equal(t,
		hash(with(nil, placement, sleeve), both, "White"), hash(with(nil, sleeve, placement), both, "White"),
	)

	moved, redrawn, movedSleeve := placement, placement, sleeve
	redrawn.Art.SHA256 = "sha2"
	moved.RotationDegrees, movedSleeve.RotationDegrees = 0.5, 0.5
	seen := map[string]string{base: "base"}
	for name, other := range map[string]string{
		"kind":           NewPrintJob("a", with(nil, placement), placement).InputHash,
		"placement":      hash(with(nil, moved), front, "White"),
		"color":          hash(with(nil, placement), front, "Black"),
		"scene":          hash(with(nil, placement), viewOf("front-worn", "front"), "White"),
		"other view":     hash(with(nil, placement), viewOf("left", "front"), "White"),
		"design":         hash(with(nil, redrawn), front, "White"),
		"template":       hash(with(func(r *Revision) { r.TemplateID = "template_2" }, placement), front, "White"),
		"store":          hash(with(func(r *Revision) { r.Scope.StoreID = "s2" }, placement), front, "White"),
		"two designs":    hash(with(nil, placement, sleeve), both, "White"),
		"second design":  hash(with(nil, placement, movedSleeve), both, "White"),
		"two, elsewhere": hash(with(nil, placement, sleeve), viewOf("left", "front", "sleeve"), "White"),
	} {
		assert.Empty(t, seen[other], name)
		seen[other] = name
	}
}

// Images that were made before must be found again. A hash changes only on purpose, with
// RendererVersion.
func TestRenderJobHashStaysTheSame(t *testing.T) {
	t.Parallel()
	placement := Placement{
		Side: "front", DesignID: "d", CenterXMM: 1, CenterYMM: 2, WidthMM: 3, DPI: 200,
		Art: Art{Name: "Sun", Key: "k", PreviewKey: "p", SHA256: "sha", Width: 10, Height: 10},
	}
	revision := Revision{
		ID: "r1", Scope: Scope{TenantID: "t", StoreID: "s"}, TemplateID: "template_1",
		Placements: []Placement{placement},
	}
	for view, want := range map[string]string{
		"front":      "71af31cb639c87a08d72e0c93ed4a8f2c06c3fe96dce9f0611619bfb18a59c05",
		"front-worn": "d990405a76e0ccd290ca3b03dd1b86fa6ea6f37e0598b1cfc02ffbcf38f688e4",
	} {
		assert.Equal(t, want, NewMockupJob("a", revision, viewOf(view, "front"), "White").InputHash)
	}
}

func TestArtCopy(t *testing.T) {
	t.Parallel()
	scope := Scope{TenantID: "t", StoreID: "s"}
	sum := strings.Repeat("ab", 32)
	good := Art{
		Name: "Sun", Key: "tenants/t/designs/d/original.png", PreviewKey: "tenants/t/designs/d/preview.png",
		SHA256: sum, Width: 10, Height: 5, PreviewWidth: 4, PreviewHeight: 2,
	}
	art, err := good.CopyFor(scope)
	require.NoError(t, err)
	assert.Equal(t, "tenants/t/art/"+sum+"/original.png", art.Key)
	assert.Equal(t, "tenants/t/art/"+sum+"/preview.png", art.PreviewKey)
	assert.Equal(t, 10, art.Width)

	for name, change := range map[string]func(*Art){
		"no file":         func(a *Art) { a.Key = "" },
		"other workspace": func(a *Art) { a.Key = "tenants/t2/designs/d/original.png" },
		"other preview":   func(a *Art) { a.PreviewKey = "tenants/t2/designs/d/preview.png" },
		"not a design":    func(a *Art) { a.Key = "templates/shirt/front.png" },
		"hash is a path":  func(a *Art) { a.SHA256 = "../../x" },
		"no size":         func(a *Art) { a.Height = 0 },
	} {
		bad := good
		change(&bad)
		_, err := bad.CopyFor(scope)
		var invalid *InvalidError
		require.ErrorAs(t, err, &invalid, name)
	}
}
