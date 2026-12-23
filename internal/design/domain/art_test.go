package domain

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	layerStart = `{"id":"a","type":"text","name":"Xin chào","hidden":false,"locked":false,"opacity":1,"blend":"normal",` +
		`"x":1,"y":2,"width":10,"height":20,"rotation":0,"flipX":false,"flipY":false,`
	textLayer = layerStart + `"text":{"content":"Xin chào","font":"lora","weight":700,"italic":true,"align":"center",` +
		`"letterSpacing":0.1,"lineHeight":1.2,"arc":-120,"fill":{"kind":"solid","color":"#ff0000"},` +
		`"outline":{"width":0.05,"color":"#00ff00"}}}`
	starFill = `{"kind":"linear","angle":0,"stops":[{"at":0,"color":"#000000"},{"at":1,"color":"#ffffff"}]}`
)

var shapeLayer = strings.Replace(layerStart, `"type":"text"`, `"type":"shape"`, 1) +
	`"shape":{"kind":"star","corner":0,"points":5,"inner":0.5,"fill":` + starFill + `,"border":null}}`

var pathLayer = strings.NewReplacer(
	`"kind":"star"`, `"kind":"path"`,
	`"border":null`, `"border":null,"path":{"closed":false,"nodes":[0,0,0,0,0.5,0,1,1,1,0.5,1,1]}`,
).Replace(shapeLayer)

func TestTextAndShapesComeBackAsTheyWere(t *testing.T) {
	t.Parallel()
	for _, layer := range []string{textLayer, shapeLayer, pathLayer} {
		document, err := ParseDocument(documentWith(layer))
		require.NoError(t, err)
		again, err := json.Marshal(document)
		require.NoError(t, err)
		assert.JSONEq(t, documentWith(layer), string(again))
	}
}

func TestTextAndShapesAreReadStrictly(t *testing.T) {
	t.Parallel()
	for name, change := range map[string][3]string{
		"unknown font":     {textLayer, `"lora"`, `"comic"`},
		"unknown weight":   {textLayer, `700`, `900`},
		"no italic":        {textLayer, `"lora"`, `"oswald"`},
		"no content":       {textLayer, `"content":"Xin chào"`, `"content":" \n"`},
		"long content":     {textLayer, `"content":"Xin chào"`, `"content":"` + strings.Repeat("à", 501) + `"`},
		"whole circle":     {textLayer, `-120`, `360`},
		"unknown side":     {textLayer, `"center"`, `"justify"`},
		"color as text":    {textLayer, `#ff0000`, `url(x)`},
		"wide outline":     {textLayer, `0.05`, `0.6`},
		"text without box": {textLayer, `"x":1,"y":2,"width":10,"height":20,"rotation":0,"flipX":false,"flipY":false,`, ``},
		"two contents":     {textLayer, `"text":`, `"designId":"d","text":`},
		"text as a shape":  {textLayer, `"type":"text"`, `"type":"shape"`},
		"unknown shape":    {shapeLayer, `"star"`, `"heart"`},
		"path of a star":   {pathLayer, `"path","corner"`, `"star","corner"`},
		"path without one": {shapeLayer, `"star"`, `"path"`},
		"one node":         {pathLayer, `,1,1,1,0.5,1,1]`, `]`},
		"half a node":      {pathLayer, `,1,1]`, `,1]`},
		"far node":         {pathLayer, `,1,1]`, `,1,11]`},
		"two points":       {shapeLayer, `"points":5`, `"points":2`},
		"one stop":         {shapeLayer, `,{"at":1,"color":"#ffffff"}`, ``},
		"stop outside":     {shapeLayer, `"at":1`, `"at":1.5`},
		"no angle":         {shapeLayer, `"angle":0,`, ``},
		"fill of nothing":  {shapeLayer, `"linear"`, `"solid"`},
		"flat border":      {shapeLayer, `"border":null`, `"border":{"width":0,"color":"#000000"}`},
	} {
		require.Contains(t, change[0], change[1], name)
		_, err := ParseDocument(documentWith(strings.Replace(change[0], change[1], change[2], 1)))
		var invalid *InvalidError
		require.ErrorAs(t, err, &invalid, name)
	}
}

// The editor offers exactly the fonts that are accepted here.
func TestFontsAreThoseOfTheEditor(t *testing.T) {
	t.Parallel()
	file, err := os.ReadFile(
		"../../../frontend-v2/src/app/features/backoffice/design/editor/core/fonts.json",
	)
	require.NoError(t, err)
	var list struct {
		Fonts []struct {
			ID      string
			Weights []int
			Italic  bool
		}
	}
	require.NoError(t, json.Unmarshal(file, &list))
	fonts := map[string]Font{}
	for _, font := range list.Fonts {
		fonts[font.ID] = Font{Weights: font.Weights, Italic: font.Italic}
	}
	assert.Equal(t, fonts, Fonts)
}

// Text has no pixels, so it needs a drawn file but no resolution.
func TestTextIsDrawn(t *testing.T) {
	t.Parallel()
	document, err := ParseDocument(documentWith(textLayer))
	require.NoError(t, err)
	template := Template{Places: map[string]PrintPlace{"front": {WidthMM: 25.4, HeightMM: 25.4}}, MinDPI: 150}
	_, err = document.Placements(template, nil, nil)
	var refused *PreconditionError
	require.ErrorAs(t, err, &refused)

	drawn := Design{ID: "file", Drawn: true, Image: DesignImage{Width: 300, Height: 300}}
	placed, err := document.Placements(template, map[string]Design{"file": drawn}, map[string]string{"front": "file"})
	require.NoError(t, err)
	assert.Equal(t, "file", placed[0].DesignID)
}
