package design

import (
	"math"
	"testing"

	"github.com/google/uuid"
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
		ID: uuid.UUID{1},
		Sides: []TemplateSide{
			{Name: "front", View: "front", WidthMM: 300, HeightMM: 400},
			{Name: "back", View: "back", WidthMM: 300, HeightMM: 400},
			{Name: "sleeve", View: "sleeve", WidthMM: 300, HeightMM: 400},
			{Name: "around", View: "front", WidthMM: 900, HeightMM: 400, Overlaps: []string{"front"}},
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

func TestPlacementsOnAProduct(t *testing.T) {
	t.Parallel()
	pictures := map[string]Picture{"d": {Width: 1000, Height: 500}}
	good := Placement{Side: "front", PictureID: "d", CenterXMM: 150, CenterYMM: 200, WidthMM: 254}
	with := func(change func(*Placement)) []Placement {
		placement := good
		change(&placement)
		return []Placement{placement}
	}
	require.NoError(t, CheckPlacements(testTemplate(), []Placement{good}, pictures))
	for name, placements := range map[string][]Placement{
		"no placement":      nil,
		"unknown side":      with(func(p *Placement) { p.Side = "hood" }),
		"unknown picture":   with(func(p *Placement) { p.PictureID = "e" }),
		"side twice":        {good, good},
		"not a number":      with(func(p *Placement) { p.CenterXMM = math.NaN() }),
		"no width":          with(func(p *Placement) { p.WidthMM = 0 }),
		"far too wide":      with(func(p *Placement) { p.WidthMM = 1201 }),
		"rotation":          with(func(p *Placement) { p.RotationDegrees = 361 }),
		"outside left":      with(func(p *Placement) { p.CenterXMM = -127 }),
		"outside below":     with(func(p *Placement) { p.CenterYMM = 463.5 }),
		"outside when flat": with(func(p *Placement) { p.CenterYMM = 500 }),
	} {
		var invalid *InvalidError
		require.ErrorAs(t, CheckPlacements(testTemplate(), placements, pictures), &invalid, name)
	}

	// Turned by 90 degrees the picture is 254 mm high and touches the area again.
	require.NoError(t, CheckPlacements(testTemplate(),
		with(func(p *Placement) { p.CenterYMM, p.RotationDegrees = 500, 90 }), pictures))
}

func placed(sides ...string) []Placement {
	out := make([]Placement, 0, len(sides))
	for _, side := range sides {
		out = append(out, Placement{Side: side, PictureID: "d", CenterXMM: 150, CenterYMM: 200, WidthMM: 100})
	}
	return out
}

func TestSidesThatShareAPartOfTheProduct(t *testing.T) {
	t.Parallel()
	check := func(sides ...string) error {
		return CheckPlacements(testTemplate(), placed(sides...), map[string]Picture{"d": {Width: 10, Height: 10}})
	}
	require.NoError(t, check("front", "back", "sleeve"))
	require.NoError(t, check("around", "back"))
	var invalid *InvalidError
	require.ErrorAs(t, check("front", "around"), &invalid)
	require.ErrorAs(t, check("around", "front"), &invalid)
}

// Acceptance criterion 3 of slice 2 of PZEP-0028.
func TestViewsToMake(t *testing.T) {
	t.Parallel()
	names := func(placements []Placement, chosen ...string) []string {
		views, err := testTemplate().ViewsFor(placements, chosen)
		require.NoError(t, err)
		var out []string
		for _, view := range views {
			out = append(out, view.Name)
		}
		return out
	}
	assert.Equal(t, []string{"front", "front-worn"}, names(placed("front")))
	assert.Equal(t, []string{"back", "back-worn"}, names(placed("back")))
	assert.Equal(t, []string{"back", "sleeve", "front-worn"}, names(placed("sleeve", "back"), "front-worn"))
	assert.Equal(t, []string{"front", "collar"}, names(placed("front"), "collar", "front", "collar"))
	assert.Equal(t, []string{"front"}, names(placed("around")), "no scene shows it")

	var invalid *InvalidError
	for _, view := range []string{"moon", "back"} {
		_, err := testTemplate().ViewsFor(placed("front"), []string{view})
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

func TestTheHashCoversEverythingThatChangesTheImage(t *testing.T) {
	t.Parallel()
	pictures := map[string]Picture{"d": {SHA256: "sun"}, "same": {SHA256: "sun"}, "moon": {SHA256: "moon"}}
	hash := func(template Template, view, color string, placements ...Placement) string {
		images, err := template.Images(placements, pictures, []string{color}, []string{view})
		require.NoError(t, err)
		for _, image := range images {
			if image.View == view {
				return image.Hash
			}
		}
		t.Fatal("no image of " + view)
		return ""
	}
	template := testTemplate()
	front := placed("front")[0]
	base := hash(template, "front-desk", "White", front)
	// The same file under another id, and a side that the photo does not show, change nothing.
	copied := front
	copied.PictureID = "same"
	assert.Equal(t, base, hash(template, "front-desk", "White", copied))
	assert.Equal(t, base, hash(template, "front-desk", "White", front, placed("back")[0]))

	moved, redrawn, other := front, front, testTemplate()
	moved.RotationDegrees, redrawn.PictureID, other.ID = 0.5, "moon", uuid.UUID{2}
	seen := map[string]string{base: "base"}
	for name, value := range map[string]string{
		"placement": hash(template, "front-desk", "White", moved),
		"picture":   hash(template, "front-desk", "White", redrawn),
		"color":     hash(template, "front-desk", "Dark Navy", front),
		"view":      hash(template, "front-worn", "White", front),
		"two":       hash(template, "front-worn", "White", front, placed("sleeve")[0]),
		"template":  hash(other, "front-desk", "White", front),
	} {
		assert.Empty(t, seen[value], name)
		seen[value] = name
	}
}

func TestWhatAPrintStillNeeds(t *testing.T) {
	t.Parallel()
	template, placements := testTemplate(), placed("front")
	pictures := map[string]Picture{"d": {SHA256: "sun"}}
	images, err := template.Images(placements, pictures, []string{"white"}, []string{"collar"})
	require.NoError(t, err)
	assert.Equal(t, []string{"front", "collar", ""}, []string{images[0].View, images[1].View, images[2].View})
	assert.Len(t, template.Problems(placements, images, []string{"White"}), 3)

	for index := range images {
		images[index].Status = ImageDone
	}
	assert.Empty(t, template.Problems(placements, images, []string{"White"}))
	// The collar was not asked for in the other color, and is not needed.
	assert.Equal(t, []Problem{{NeedMockup, "Dark Navy", `the mockup "front" is not ready in Dark Navy`}},
		template.Problems(placements, images, []string{"White", "Dark Navy"}))
	assert.Len(t, template.Problems(placements, images, []string{"White", "Pink"}), 1)

	_, err = template.Images(placements, pictures, []string{"Pink"}, nil)
	var refused *RefusedError
	require.ErrorAs(t, err, &refused)
	_, err = template.Images(placements, pictures, nil, nil)
	var invalid *InvalidError
	require.ErrorAs(t, err, &invalid)
}
