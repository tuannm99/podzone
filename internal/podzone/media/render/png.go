// Package render makes mockups and print files. It has no input or output.
package render

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"strings"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

const jpegQuality = 92

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// DecodeDesign expects a file that passed picture.Check.
func DecodeDesign(data []byte) (image.Image, error) {
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, invalid("the PNG is damaged or incomplete")
	}
	switch decoded.(type) {
	case *image.RGBA, *image.NRGBA:
		return decoded, nil
	}
	// The scaler is much slower with other types.
	return toRGBA(decoded), nil
}

func toRGBA(source image.Image) *image.RGBA {
	if converted, ok := source.(*image.RGBA); ok && converted.Rect.Min == (image.Point{}) {
		return converted
	}
	bounds := source.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(out, out.Rect, source, bounds.Min, draw.Src)
	return out
}

func EncodeJPEG(source image.Image) ([]byte, error) {
	var out bytes.Buffer
	err := jpeg.Encode(&out, source, &jpeg.Options{Quality: jpegQuality})
	return out.Bytes(), err
}

func EncodePNG(source image.Image) ([]byte, error) {
	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	err := encoder.Encode(&out, source)
	return out.Bytes(), err
}

// EncodePrintFile adds what the encoder leaves out: that the colors are sRGB, and
// the resolution, from which print software takes the size on paper.
func EncodePrintFile(source image.Image) ([]byte, error) {
	encoded, err := EncodePNG(source)
	if err != nil {
		return nil, err
	}
	pixelsPerMeter := uint32(math.Round(design.PrintDPI / mmPerInch * 1000))
	density := binary.BigEndian.AppendUint32(nil, pixelsPerMeter)
	density = binary.BigEndian.AppendUint32(density, pixelsPerMeter)
	density = append(density, 1)

	headerEnd := len(pngSignature) + 12 + 13
	out := make([]byte, 0, len(encoded)+64)
	out = append(out, encoded[:headerEnd]...)
	out = appendChunk(out, "sRGB", []byte{0})
	out = appendChunk(out, "pHYs", density)
	return append(out, encoded[headerEnd:]...), nil
}

func appendChunk(out []byte, kind string, body []byte) []byte {
	out = binary.BigEndian.AppendUint32(out, uint32(len(body)))
	start := len(out)
	out = append(out, kind...)
	out = append(out, body...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[start:]))
}

func invalid(message string) error {
	return &design.InvalidError{Message: message}
}

// ParseHex reads a color such as #1a1a1a.
func ParseHex(text string) ([3]uint8, error) {
	digits, ok := strings.CutPrefix(text, "#")
	value, err := hex.DecodeString(digits)
	if !ok || err != nil || len(value) != 3 {
		return [3]uint8{}, fmt.Errorf("color %q is not like #1a1a1a", text)
	}
	return [3]uint8(value), nil
}
