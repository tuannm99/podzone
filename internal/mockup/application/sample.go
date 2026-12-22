package application

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"

	"github.com/tuannm99/podzone/internal/mockup/domain"
	"github.com/tuannm99/podzone/internal/mockup/render"
)

// WriteSample draws the T-shirt of this project into a folder that Import accepts.
func WriteSample(folder string) error {
	manifest := Manifest{
		Key:         "sample-t-shirt",
		Name:        "T-shirt (drawn)",
		ProductType: "T-Shirt",
		Source:      "Drawn by the Podzone project; see internal/mockup/render/sample.go",
		License:     "Part of the Podzone project",
	}
	darkBases := map[string]string{}
	for _, name := range []string{"front", "back"} {
		drawn := render.DrawSampleSide(MockupSize, name == "back")
		darkBases[name] = name + "-dark.png"
		for file, layer := range map[string]image.Image{
			name + "-base.png":         drawn.Base,
			darkBases[name]:            drawn.DarkBase,
			name + "-mask.png":         drawn.Mask,
			name + "-shading.png":      drawn.Shading,
			name + "-displacement.png": drawn.Displacement,
		} {
			data, err := render.EncodePNG(layer)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(folder, file), data, 0o600); err != nil {
				return err
			}
		}
		// 12 x 16 inches, the usual full print of a T-shirt.
		manifest.Sides = append(manifest.Sides, ManifestSide{
			Name: name, Base: name + "-base.png", Mask: name + "-mask.png", Shading: name + "-shading.png",
			Displacement: name + "-displacement.png", DisplacementPx: 7,
			PrintArea: ManifestPrintArea{
				Corners: [4]domain.Point{
					{X: 700, Y: 480}, {X: 1300, Y: 480}, {X: 1300, Y: 1280}, {X: 700, Y: 1280},
				},
				WidthMM: 304.8, HeightMM: 406.4,
			},
		})
	}
	manifest.Colors = []ManifestColor{
		{Name: "White", Hex: "#ffffff"},
		{Name: "Black", Hex: "#1e1e21", Bases: darkBases},
		{Name: "Grey", Hex: "#a7a9ac"},
		{Name: "Navy", Hex: "#27324f"},
		{Name: "Red", Hex: "#b3202c"},
		{Name: "Green", Hex: "#2f6b45"},
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, ManifestName), encoded, 0o600)
}
