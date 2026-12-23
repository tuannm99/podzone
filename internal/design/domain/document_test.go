package domain

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const picture = `{"id":"a","type":"image","name":"Sun","hidden":false,"locked":true,"opacity":0.5,` +
	`"blend":"soft-light","designId":"d","x":1.25,"y":2,"width":10,"height":20,"rotation":-90,"flipX":true,"flipY":false}`

func documentWith(layers string) string {
	return `{"version":1,"places":{"front":{"layers":[` + layers + `],"guides":[{"axis":"y","at":12.5}]}}}`
}

func groupOf(id string, layers string) string {
	return `{"id":"` + id + `","type":"group","name":"","hidden":false,"locked":false,"opacity":1,"blend":"normal",` +
		`"layers":[` + layers + `]}`
}

func TestADocumentComesBackAsItWas(t *testing.T) {
	t.Parallel()
	text := documentWith(groupOf("g", picture) + "," + groupOf("empty", ""))
	document, err := ParseDocument(text)
	require.NoError(t, err)
	assert.Equal(t, []string{"d"}, document.DesignIDs())
	again, err := json.Marshal(document)
	require.NoError(t, err)
	assert.JSONEq(t, text, string(again))
}

func TestDocumentsFromABrowserAreReadStrictly(t *testing.T) {
	t.Parallel()
	replaced := func(old string, text string) string {
		require.Contains(t, picture, old)
		return documentWith(strings.Replace(picture, old, text, 1))
	}
	many := make([]string, 101)
	for index := range many {
		many[index] = strings.Replace(picture, `"id":"a"`, `"id":"a`+strings.Repeat("x", index)+`"`, 1)
	}
	deep := picture
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		deep = groupOf(id, deep)
	}
	for name, text := range map[string]string{
		"empty":          "",
		"more after it":  documentWith("") + "{}",
		"other version":  strings.Replace(documentWith(""), `"version":1`, `"version":2`, 1),
		"unknown field":  replaced(`"x":1.25`, `"x":1.25,"script":"alert(1)"`),
		"unknown type":   replaced(`"image"`, `"video"`),
		"unknown blend":  replaced(`"soft-light"`, `"url(x)"`),
		"too opaque":     replaced(`0.5`, `1.5`),
		"no size":        replaced(`"width":10`, `"width":0`),
		"endless":        replaced(`"width":10`, `"width":1e300`),
		"no picture":     replaced(`"designId":"d"`, `"designId":""`),
		"long name":      replaced(`"Sun"`, `"`+strings.Repeat("ü", 201)+`"`),
		"same id twice":  documentWith(picture + "," + picture),
		"too many":       documentWith(strings.Join(many, ",")),
		"too deep":       documentWith(deep),
		"group with box": documentWith(strings.Replace(groupOf("g", ""), `"opacity"`, `"width":1,"opacity"`, 1)),
		"no layers":      `{"version":1,"places":{"front":{"guides":[]}}}`,
		"unknown guide":  strings.Replace(documentWith(""), `"y"`, `"z"`, 1),
		"too large":      documentWith("") + strings.Repeat(" ", MaxDocumentBytes),
	} {
		_, err := ParseDocument(text)
		var invalid *InvalidError
		require.ErrorAs(t, err, &invalid, name)
	}
}

func TestPlainPictures(t *testing.T) {
	t.Parallel()
	designs := map[string]Design{"d": {ID: "d", Image: DesignImage{Width: 100, Height: 200}}}
	plain := Layer{ID: "a", Type: layerImage, Opacity: 1, Blend: normalBlend, ImageLayer: &ImageLayer{
		DesignID: "d", Width: 10, Height: 20.04,
	}}
	hidden := plain
	hidden.Hidden = true
	_, ok := Place{Layers: []Layer{hidden, plain}}.plainImage(designs)
	assert.True(t, ok)

	stretched, faded, mirrored := plain, plain, plain
	stretched.ImageLayer = &ImageLayer{DesignID: "d", Width: 10, Height: 21}
	faded.Opacity = 0.9
	mirrored.ImageLayer = &ImageLayer{DesignID: "d", Width: 10, Height: 20, FlipX: true}
	for name, layers := range map[string][]Layer{
		"two": {plain, plain}, "stretched": {stretched}, "faded": {faded}, "mirrored": {mirrored}, "none": {hidden},
	} {
		_, ok := Place{Layers: layers}.plainImage(designs)
		assert.False(t, ok, name)
	}
}
