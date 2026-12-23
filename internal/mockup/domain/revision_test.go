package domain

import (
	"math"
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

func testDesigns() map[string]Design {
	return map[string]Design{
		"ready":    {ID: "ready", Name: "ready", Status: DesignReady, Image: DesignImage{Width: 1000, Height: 500}},
		"checking": {ID: "checking", Name: "checking", Status: DesignChecking},
	}
}

func TestNewRevision(t *testing.T) {
	t.Parallel()
	good := Placement{Side: "front", DesignID: "ready", CenterXMM: 150, CenterYMM: 200, WidthMM: 254}
	with := func(change func(*Placement)) []Placement {
		placement := good
		change(&placement)
		return []Placement{placement}
	}

	revision, err := NewRevision("r", Scope{}, "p", testTemplate(), []Placement{good}, testDesigns())
	require.NoError(t, err)
	// 1000 pixels on 10 inches.
	assert.InDelta(t, 100, revision.Placements[0].DPI, 1e-9)

	var invalid *InvalidError
	var precondition *PreconditionError
	for name, test := range map[string]struct {
		placements []Placement
		target     any
	}{
		"no placement":      {nil, &invalid},
		"unknown side":      {with(func(p *Placement) { p.Side = "sleeve" }), &invalid},
		"side twice":        {[]Placement{good, good}, &invalid},
		"design not ready":  {with(func(p *Placement) { p.DesignID = "checking" }), &precondition},
		"not a number":      {with(func(p *Placement) { p.CenterXMM = math.NaN() }), &invalid},
		"no width":          {with(func(p *Placement) { p.WidthMM = 0 }), &invalid},
		"far too wide":      {with(func(p *Placement) { p.WidthMM = 1201 }), &invalid},
		"rotation":          {with(func(p *Placement) { p.RotationDegrees = 361 }), &invalid},
		"outside left":      {with(func(p *Placement) { p.CenterXMM = -127 }), &invalid},
		"outside below":     {with(func(p *Placement) { p.CenterYMM = 463.5 }), &invalid},
		"outside when flat": {with(func(p *Placement) { p.CenterYMM = 500 }), &invalid},
	} {
		_, err := NewRevision("r", Scope{}, "p", testTemplate(), test.placements, testDesigns())
		require.ErrorAs(t, err, test.target, name)
	}

	_, err = NewRevision("r", Scope{}, "p", testTemplate(),
		with(func(p *Placement) { p.DesignID = "other" }), testDesigns())
	require.ErrorIs(t, err, ErrNotFound)

	// Turned by 90 degrees the design is 254 mm high and touches the area again.
	_, err = NewRevision("r", Scope{}, "p", testTemplate(),
		with(func(p *Placement) { p.CenterYMM, p.RotationDegrees = 500, 90 }), testDesigns())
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
	placement := Placement{Side: "front", DesignID: "d", CenterXMM: 1, CenterYMM: 2, WidthMM: 3}
	base := NewRenderJob("a", JobMockup, revision, placement, "White", "", "sha")

	// Another revision and another job id give the same image.
	again := revision
	again.ID = "r2"
	assert.Equal(t, base.InputHash, NewRenderJob("b", JobMockup, again, placement, "White", "", "sha").InputHash)

	moved, otherTemplate, otherStore := placement, revision, revision
	moved.RotationDegrees = 0.5
	otherTemplate.TemplateID = "template_2"
	otherStore.Scope.StoreID = "s2"
	for name, job := range map[string]Job{
		"kind":      NewRenderJob("a", JobPrint, revision, placement, "White", "", "sha"),
		"placement": NewRenderJob("a", JobMockup, revision, moved, "White", "", "sha"),
		"color":     NewRenderJob("a", JobMockup, revision, placement, "Black", "", "sha"),
		"scene":     NewRenderJob("a", JobMockup, revision, placement, "White", "worn", "sha"),
		"design":    NewRenderJob("a", JobMockup, revision, placement, "White", "", "sha2"),
		"template":  NewRenderJob("a", JobMockup, otherTemplate, placement, "White", "", "sha"),
		"store":     NewRenderJob("a", JobMockup, otherStore, placement, "White", "", "sha"),
	} {
		assert.NotEqual(t, base.InputHash, job.InputHash, name)
	}
}

func TestNewDesign(t *testing.T) {
	t.Parallel()
	design, err := NewDesign("d", Scope{TenantID: "t", StoreID: "s"}, " Sun.png ", 10)
	require.NoError(t, err)
	assert.Equal(t, "Sun.png", design.Name)
	assert.Equal(t, "tenants/t/uploads/d.png", design.UploadKey)
	original, preview := design.ImageKeys()
	assert.NotEqual(t, design.UploadKey, original)
	assert.NotEqual(t, original, preview)

	var invalid *InvalidError
	_, err = NewDesign("d", Scope{}, " ", 10)
	require.ErrorAs(t, err, &invalid)
	_, err = NewDesign("d", Scope{}, "a", MaxDesignBytes+1)
	require.ErrorAs(t, err, &invalid)
	_, err = NewDesign("d", Scope{}, "a", 0)
	require.ErrorAs(t, err, &invalid)
}
