package domain

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	cropped = `"crop":{"left":0,"top":0.25,"right":0.5,"bottom":0}`
	masked  = `"mask":[{"op":"only","kind":"ellipse","area":{"x":0,"y":0,"width":1,"height":0.5}},` +
		`{"op":"add","kind":"lasso","points":[0,0,1,0,1,1]},` +
		`{"op":"cut","kind":"brush","points":[0,0],"brush":{"size":0.1,"hardness":0}},` +
		`{"op":"cut","kind":"wand","wand":{"x":0,"y":0,"tolerance":0,"everywhere":false}}]`
	adjusted = `"adjust":{"brightness":0,"contrast":-100,"saturation":0,"hue":180,"black":0,"white":255,"gamma":1,` +
		`"invert":false,"overlay":{"color":"#ff0000","amount":0}}`
	withEffects = `"effects":{"blur":0,"outline":{"width":1,"color":"#ffffff"},` +
		`"shadow":{"x":0,"y":-1,"blur":0,"color":"#000000","opacity":0},"glow":{"size":2,"color":"#ffff00","opacity":1}}`
	patterned = `"pattern":{"gapX":0,"gapY":5,"shift":0.5}`
	clipped   = `"clip":true`
	retouched = `"retouch":[{"kind":"heal","points":[0.5,0.5,0.6,0.5],"brush":{"size":0.1,"hardness":0.5},` +
		`"shiftX":0,"shiftY":-0.2}]`
	subject = `"mask":[{"op":"only","kind":"subject","area":{"x":0,"y":0,"width":1,"height":1}}]`
	warped  = `"warp":[` +
		`0,0,0.25,0,0.75,0,1,0,0,0.25,0.25,0.25,0.75,0.25,1,0.25,` +
		`0,0.75,0.25,0.75,0.75,0.75,1,0.75,0,1,0.25,1,0.75,1,1,1.5]`
)

func pictureWith(settings ...string) string {
	return strings.TrimSuffix(picture, "}") + "," + strings.Join(settings, ",") + "}"
}

var painted = strings.Replace(layerStart, `"type":"text"`, `"type":"paint"`, 1) +
	`"paint":{"width":10,"height":20,"strokes":[{"points":[0,0,5,5],"size":2,"hardness":0,"opacity":0,` +
	`"color":"#00ff00","erase":false}]}}`

func TestPixelSettingsComeBackAsTheyWere(t *testing.T) {
	t.Parallel()
	layers := pictureWith(cropped, masked, adjusted, withEffects, patterned, clipped, retouched, warped) + "," +
		strings.Replace(painted, `"id":"a"`, `"id":"b"`, 1)
	document, err := ParseDocument(documentWith(layers))
	require.NoError(t, err)
	again, err := json.Marshal(document)
	require.NoError(t, err)
	assert.JSONEq(t, documentWith(layers), string(again))
}

func TestPixelSettingsAreReadStrictly(t *testing.T) {
	t.Parallel()
	for name, change := range map[string][3]string{
		"nothing left":      {pictureWith(cropped), `"left":0,`, `"left":0.5,`},
		"larger than all":   {pictureWith(cropped), `"left":0,`, `"left":-0.1,`},
		"unknown op":        {pictureWith(masked), `"op":"add"`, `"op":"xor"`},
		"unknown mask":      {pictureWith(masked), `"kind":"lasso"`, `"kind":"pen"`},
		"half a point":      {pictureWith(masked), `1,0,1,1]`, `1,0,1]`},
		"far point":         {pictureWith(masked), `1,0,1,1]`, `1,0,1,11]`},
		"brush alone":       {pictureWith(masked), `"op":"cut","kind":"brush"`, `"op":"only","kind":"brush"`},
		"wand outside":      {pictureWith(masked), `"wand":{"x":0`, `"wand":{"x":1.1`},
		"two kinds":         {pictureWith(masked), `"kind":"lasso",`, `"kind":"lasso","brush":{"size":1,"hardness":1},`},
		"empty mask":        {pictureWith(`"mask":[]`), `[]`, `[]`},
		"black over white":  {pictureWith(adjusted), `"black":0`, `"black":255`},
		"no gamma":          {pictureWith(adjusted), `"gamma":1`, `"gamma":0`},
		"overlay as text":   {pictureWith(adjusted), `#ff0000`, `red`},
		"far shadow":        {pictureWith(withEffects), `"y":-1`, `"y":-101`},
		"no glow":           {pictureWith(withEffects), `"size":2`, `"size":0`},
		"overlapping tiles": {pictureWith(patterned), `"gapX":0`, `"gapX":-1`},
		"no strokes":        {painted, painted[strings.Index(painted, `[`):strings.LastIndex(painted, `]`)], `[`},
		"cropped paint":     {painted, `"paint":`, cropped + `,"paint":`},
		"wand on paint": {
			painted, `"paint":`,
			`"mask":[{"op":"cut","kind":"wand","wand":{"x":0,"y":0,"tolerance":0,"everywhere":false}}],"paint":`,
		},
		"wrong retouch":  {pictureWith(retouched), `"kind":"heal"`, `"kind":"copy"`},
		"far retouch":    {pictureWith(retouched), `"shiftX":0`, `"shiftX":11`},
		"no retouch":     {pictureWith(`"retouch":[]`), `[]`, `[]`},
		"half a warp":    {pictureWith(warped), `,1,1.5]`, `]`},
		"far warp":       {pictureWith(warped), `1.5]`, `2.5]`},
		"subject at all": {pictureWith(subject), `"area":{"x":0,"y":0,"width":1,"height":1}`, `"points":[0,0,1,0,1,1]`},
		"painted retouch": {
			painted, `"paint":`, retouched + `,"paint":`,
		},
		"subject of paint": {painted, `"paint":`, subject + `,"paint":`},
		"clipped group":    {groupOf("g", ""), `"type":"group"`, `"type":"group","clip":true`},
	} {
		require.Contains(t, change[0], change[1], name)
		_, err := ParseDocument(documentWith(strings.Replace(change[0], change[1], change[2], 1)))
		var invalid *InvalidError
		require.ErrorAs(t, err, &invalid, name)
	}
}

func TestChangedPicturesAreNotPlain(t *testing.T) {
	t.Parallel()
	designs := map[string]Design{"d": {ID: "d", Image: DesignImage{Width: 100, Height: 200}}}
	plain := strings.NewReplacer(
		`"opacity":0.5`,
		`"opacity":1`,
		`"soft-light"`,
		`"normal"`,
		`"flipX":true`,
		`"flipX":false`,
	)
	for _, settings := range []string{
		"", cropped, masked, adjusted, withEffects, patterned, clipped, retouched, subject, warped,
	} {
		layer := picture
		if settings != "" {
			layer = pictureWith(settings)
		}
		document, err := ParseDocument(documentWith(plain.Replace(layer)))
		require.NoError(t, err)
		_, ok := document.Places["front"].plainImage(designs)
		assert.Equal(t, settings == "", ok, settings)
	}
}

// What is cut away does not count as pixels of the print.
func TestResolutionOfACroppedPicture(t *testing.T) {
	t.Parallel()
	layer := Layer{Box: &Box{Width: 25.4, Height: 25.4}, Crop: &Crop{Left: 0.5}}
	assert.InDelta(t, 150, layer.dpi(DesignImage{Width: 300, Height: 200}), 1e-9)
	// It may become three times as wide.
	layer.Warp = make(Warp, warpNumbers)
	layer.Warp[0], layer.Warp[2] = -1, 2
	assert.InDelta(t, 50, layer.dpi(DesignImage{Width: 300, Height: 200}), 1e-9)
}

func TestAClippedLayerIsHiddenWithItsBase(t *testing.T) {
	t.Parallel()
	layers := []Layer{
		{ID: "base", Type: layerImage, Opacity: 1, Hidden: true},
		{ID: "clipped", Type: layerImage, Opacity: 1, Clip: true},
		{ID: "next", Type: layerImage, Opacity: 1},
	}
	assert.Len(t, visibleArt(layers), 1)
	layers[0].Hidden = false
	assert.Len(t, visibleArt(layers), 3)
}
