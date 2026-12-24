package design

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Kinds of an image that we make.
const (
	KindMockup = "mockup"
	KindPrint  = "print"
)

// States of an image.
const (
	ImageQueued = "queued"
	ImageDone   = "done"
	ImageFailed = "failed"
)

// rendererVersion changes whenever the same input gives another image.
const rendererVersion = 1

const maxColorsPerRequest = 50

// Image is one file that we make of placements: a photo of the product in a color, or the file for the
// printer of one side.
type Image struct {
	Kind string
	// Side is set for a print file.
	Side string
	// View and Color are set for a mockup.
	View  string
	Color string
	// Hash is the same for the same image, so that it is made once in a store.
	Hash string
	// Status is empty for an image that nobody asked for yet.
	Status string
}

// Images are the photos in each color, and a print file for each side. Without views it adds one scene
// to the photos that are always made.
func (t Template) Images(
	placements []Placement, pictures map[string]Picture, colors, views []string,
) ([]Image, error) {
	names, unknown := t.ColorNames(colors)
	if len(unknown) > 0 {
		return nil, &RefusedError{Message: missingColors(unknown)}
	}
	if len(names) == 0 || len(names) > maxColorsPerRequest {
		return nil, invalidf("choose between 1 and %d colors", maxColorsPerRequest)
	}
	photos, err := t.ViewsFor(placements, views)
	if err != nil {
		return nil, err
	}
	var out []Image
	for _, view := range photos {
		shown := view.Shown(placements)
		for _, color := range names {
			out = append(out, Image{
				Kind: KindMockup, View: view.Name, Color: color,
				Hash: t.hash(KindMockup, view.Name, color, shown, pictures),
			})
		}
	}
	for _, placement := range placements {
		out = append(out, Image{
			Kind: KindPrint, Side: placement.Side,
			Hash: t.hash(KindPrint, "", "", []Placement{placement}, pictures),
		})
	}
	return out, nil
}

func (t Template) hash(
	kind, view, color string, placements []Placement, pictures map[string]Picture,
) string {
	placements = slices.Clone(placements)
	for index := range placements {
		// The editor uploads a new file each time, often with the same content.
		placements[index].PictureID = pictures[placements[index].PictureID].SHA256
	}
	encoded, err := json.Marshal([]any{rendererVersion, kind, t.ID, view, color, placements})
	if err != nil {
		// Only numbers that JSON lacks fail, and placements were checked for those.
		panic(err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// Codes of what images still need before they can go to a printer.
const (
	// NeedColors is about colors of the product that the template does not have.
	NeedColors = "colors"
	// NeedPrint is about the print file of a side.
	NeedPrint = "print"
	// NeedMockup is about a photo that is missing in some colors.
	NeedMockup = "mockup"
)

// Problem is one thing that images still need. Code and Detail are for a page that says it in the language of the
// reader. Message says it in English.
type Problem struct {
	Code string
	// Detail is a side, or colors with commas between them.
	Detail  string
	Message string
}

// Problems say why the images cannot go to a printer yet. colors are those that the product is sold in.
func (t Template) Problems(placements []Placement, images []Image, colors []string) []Problem {
	var problems []Problem
	names, unknown := t.ColorNames(colors)
	if len(unknown) > 0 {
		problems = append(problems, Problem{NeedColors, strings.Join(unknown, ", "), missingColors(unknown)})
	}
	for _, placement := range placements {
		if !slices.ContainsFunc(images, func(image Image) bool {
			return image.Kind == KindPrint && image.Side == placement.Side && image.Status == ImageDone
		}) {
			problems = append(problems, Problem{
				NeedPrint, placement.Side, fmt.Sprintf("the print file of side %q is not ready", placement.Side),
			})
		}
	}
	main := t.MainViews(placements)
	for _, view := range t.Views {
		var missing []string
		for _, color := range names {
			index := slices.IndexFunc(images, func(image Image) bool {
				return image.Kind == KindMockup && image.View == view.Name && image.Color == color
			})
			// A photo that is not needed counts only if somebody asked for it.
			if index < 0 && slices.Contains(main, view.Name) || index >= 0 && images[index].Status != ImageDone {
				missing = append(missing, color)
			}
		}
		if len(missing) > 0 {
			in := strings.Join(missing, ", ")
			problems = append(problems, Problem{
				NeedMockup, in, fmt.Sprintf("the mockup %q is not ready in %s", view.Name, in),
			})
		}
	}
	return problems
}

func missingColors(names []string) string {
	return "the product template does not have these colors: " + strings.Join(names, ", ")
}
