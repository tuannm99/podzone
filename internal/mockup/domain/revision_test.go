package domain

import (
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testTemplate() Template {
	return Template{
		ID: "template_1",
		Sides: []TemplateSide{
			{Name: "front", PrintWidthMM: 300, PrintHeightMM: 400},
			{Name: "back", PrintWidthMM: 300, PrintHeightMM: 400},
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
		"unknown side":      {with(func(p *Placement) { p.Side = "sleeve" }), &invalid},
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

func TestTemplateColorIgnoresCase(t *testing.T) {
	t.Parallel()
	color, ok := testTemplate().Color(" dark NAVY ")
	assert.True(t, ok)
	assert.Equal(t, "Dark Navy", color.Name)
	_, ok = testTemplate().Color("Navy")
	assert.False(t, ok)
}

func TestRenderJobHashCoversEverythingThatChangesTheImage(t *testing.T) {
	t.Parallel()
	revision := Revision{ID: "r1", Scope: Scope{TenantID: "t", StoreID: "s"}, TemplateID: "template_1"}
	placement := Placement{Side: "front", DesignID: "d", CenterXMM: 1, CenterYMM: 2, WidthMM: 3, Art: Art{SHA256: "sha"}}
	base := NewRenderJob("a", JobMockup, revision, placement, "White", "")

	// Another revision and another job id give the same image.
	again := revision
	again.ID = "r2"
	assert.Equal(t, base.InputHash, NewRenderJob("b", JobMockup, again, placement, "White", "").InputHash)

	moved, redrawn, otherTemplate, otherStore := placement, placement, revision, revision
	redrawn.Art.SHA256 = "sha2"
	moved.RotationDegrees = 0.5
	otherTemplate.TemplateID = "template_2"
	otherStore.Scope.StoreID = "s2"
	for name, job := range map[string]Job{
		"kind":      NewRenderJob("a", JobPrint, revision, placement, "White", ""),
		"placement": NewRenderJob("a", JobMockup, revision, moved, "White", ""),
		"color":     NewRenderJob("a", JobMockup, revision, placement, "Black", ""),
		"scene":     NewRenderJob("a", JobMockup, revision, placement, "White", "worn"),
		"design":    NewRenderJob("a", JobMockup, revision, redrawn, "White", ""),
		"template":  NewRenderJob("a", JobMockup, otherTemplate, placement, "White", ""),
		"store":     NewRenderJob("a", JobMockup, otherStore, placement, "White", ""),
	} {
		assert.NotEqual(t, base.InputHash, job.InputHash, name)
	}
}

// Images that were made before must be found again. A hash changes only on purpose, with
// RendererVersion.
func TestRenderJobHashStaysTheSame(t *testing.T) {
	t.Parallel()
	revision := Revision{ID: "r1", Scope: Scope{TenantID: "t", StoreID: "s"}, TemplateID: "template_1"}
	placement := Placement{
		Side: "front", DesignID: "d", CenterXMM: 1, CenterYMM: 2, WidthMM: 3, DPI: 200,
		Art: Art{Name: "Sun", Key: "k", PreviewKey: "p", SHA256: "sha", Width: 10, Height: 10},
	}
	for scene, want := range map[string]string{
		"":     "71af31cb639c87a08d72e0c93ed4a8f2c06c3fe96dce9f0611619bfb18a59c05",
		"worn": "d990405a76e0ccd290ca3b03dd1b86fa6ea6f37e0598b1cfc02ffbcf38f688e4",
	} {
		assert.Equal(t, want, NewRenderJob("a", JobMockup, revision, placement, "White", scene).InputHash)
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
