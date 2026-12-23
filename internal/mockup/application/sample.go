package application

import (
	"encoding/json"
	"image"
	"math"
	"os"
	"path/filepath"

	"github.com/tuannm99/podzone/internal/mockup/domain"
	"github.com/tuannm99/podzone/internal/mockup/render"
)

// WriteSamples draws the products, each into a folder of its own that Import accepts. It
// returns the folders.
func WriteSamples(folder string, products []render.SampleProduct) ([]string, error) {
	folders := make([]string, 0, len(products))
	for _, product := range products {
		target := filepath.Join(folder, product.Key)
		if err := os.MkdirAll(target, 0o750); err != nil {
			return nil, err
		}
		if err := writeSample(target, product); err != nil {
			return nil, err
		}
		folders = append(folders, target)
	}
	return folders, nil
}

func writeSample(folder string, product render.SampleProduct) error {
	manifest := Manifest{
		Key:         product.Key,
		Name:        product.Name,
		ProductType: product.ProductType,
		Source:      "Drawn by the Podzone project; see internal/mockup/render/sample.go",
		License:     "Part of the Podzone project",
	}
	darkBases := map[string]string{}
	for _, side := range product.Sides {
		name := side.Name
		drawn := side.Draw(MockupSize)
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
		manifest.Sides = append(manifest.Sides, ManifestSide{
			Name: name, Base: name + "-base.png", Mask: name + "-mask.png", Shading: name + "-shading.png",
			Displacement: name + "-displacement.png", DisplacementPx: side.Displacement * MockupSize / 1000,
			PrintArea: ManifestPrintArea{
				Corners: inPixels(side.Area), WidthMM: side.WidthMM, HeightMM: side.HeightMM,
			},
		})
	}
	for _, color := range product.Colors {
		entry := ManifestColor{Name: color.Name, Hex: color.Hex}
		if color.Dark {
			entry.Bases = darkBases
		}
		manifest.Colors = append(manifest.Colors, entry)
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, ManifestName), encoded, 0o600)
}

func inPixels(area [4]domain.Point) [4]domain.Point {
	for index, corner := range area {
		area[index] = domain.Point{X: math.Round(corner.X * MockupSize), Y: math.Round(corner.Y * MockupSize)}
	}
	return area
}
