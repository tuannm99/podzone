// Package render makes mockups and print files. It has no input or output.
package render

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"

	"github.com/tuannm99/podzone/internal/mockup/domain"
)

const (
	maxPixels = 100_000_000
	// Limits memory: 100 million pixels with 8 bits, half of that with 16 bits.
	maxDecodedBytes = 400_000_000
	// A real sRGB profile has a few kilobytes.
	maxProfileBytes = 4 << 20

	jpegQuality = 92
)

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

type Header struct {
	Width  int
	Height int
}

// InspectPNG checks what can be checked without decoding the pixels.
func InspectPNG(data []byte) (Header, error) {
	if !bytes.HasPrefix(data, pngSignature) {
		return Header{}, invalid("the file is not a PNG")
	}
	var header Header
	profileKnown, gamma := false, uint32(0)
	rest := data[len(pngSignature):]
	for first := true; ; first = false {
		if len(rest) < 12 {
			return Header{}, invalid("the PNG is damaged or incomplete")
		}
		length := int64(binary.BigEndian.Uint32(rest))
		kind := string(rest[4:8])
		if length > int64(len(rest)-12) {
			return Header{}, invalid("the PNG is damaged or incomplete")
		}
		body := rest[8 : 8+length]
		rest = rest[12+length:]
		if first != (kind == "IHDR") {
			return Header{}, invalid("the PNG is damaged or incomplete")
		}
		switch kind {
		case "IHDR":
			var err error
			if header, err = readHeader(body); err != nil {
				return Header{}, err
			}
		case "sRGB":
			profileKnown = true
		case "iCCP":
			if err := checkProfile(body); err != nil {
				return Header{}, err
			}
			profileKnown = true
		case "cICP":
			// Color primaries of BT.709 with the sRGB curve.
			if len(body) != 4 || body[0] != 1 || body[1] != 13 {
				return Header{}, errProfile
			}
			profileKnown = true
		case "gAMA":
			if len(body) == 4 {
				gamma = binary.BigEndian.Uint32(body)
			}
		case "IDAT":
			// 1/2.2, which programs write for sRGB.
			if !profileKnown && gamma != 0 && (gamma < 45000 || gamma > 46000) {
				return Header{}, errProfile
			}
			return header, nil
		}
	}
}

func readHeader(body []byte) (Header, error) {
	if len(body) != 13 {
		return Header{}, invalid("the PNG is damaged or incomplete")
	}
	width, height := int64(binary.BigEndian.Uint32(body)), int64(binary.BigEndian.Uint32(body[4:]))
	if width == 0 || height == 0 || width > maxPixels || height > maxPixels || width*height > maxPixels {
		return Header{}, invalid(fmt.Sprintf("the image may have at most %d million pixels", maxPixels/1_000_000))
	}
	bytesPerPixel := int64(4)
	if body[8] == 16 {
		bytesPerPixel = 8
	}
	if width*height*bytesPerPixel > maxDecodedBytes {
		return Header{}, invalid(fmt.Sprintf(
			"an image with 16 bits per color may have at most %d million pixels; save it with 8 bits",
			maxDecodedBytes/8/1_000_000,
		))
	}
	return Header{Width: int(width), Height: int(height)}, nil
}

var errProfile = invalid("the PNG has another color profile; convert it to sRGB and export it again")

// The colors that sRGB calls red, green and blue, as an ICC profile stores them.
var sRGBPrimaries = map[string][3]float64{
	"rXYZ": {0.4361, 0.2225, 0.0139},
	"gXYZ": {0.3851, 0.7169, 0.0971},
	"bXYZ": {0.1431, 0.0606, 0.7139},
}

// checkProfile compares the primaries, because the name of a profile can be anything.
func checkProfile(body []byte) error {
	name := bytes.IndexByte(body, 0)
	if name < 0 || len(body) < name+2 {
		return errProfile
	}
	reader, err := zlib.NewReader(bytes.NewReader(body[name+2:]))
	if err != nil {
		return errProfile
	}
	profile, err := io.ReadAll(io.LimitReader(reader, maxProfileBytes))
	if err != nil || len(profile) < 132 {
		return errProfile
	}
	found := 0
	count := min(int64(binary.BigEndian.Uint32(profile[128:])), 200)
	for index := range count {
		entry := 132 + index*12
		if entry+12 > int64(len(profile)) {
			return errProfile
		}
		want, ok := sRGBPrimaries[string(profile[entry:entry+4])]
		if !ok {
			continue
		}
		offset := int64(binary.BigEndian.Uint32(profile[entry+4:]))
		if offset+20 > int64(len(profile)) {
			return errProfile
		}
		for axis, value := range want {
			fixed := int32(binary.BigEndian.Uint32(profile[offset+8+int64(axis)*4:]))
			if math.Abs(float64(fixed)/65536-value) > 0.003 {
				return errProfile
			}
		}
		found++
	}
	if found != len(sRGBPrimaries) {
		return errProfile
	}
	return nil
}

// DecodeDesign expects a file that passed InspectPNG.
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
	pixelsPerMeter := uint32(math.Round(PrintDPI / mmPerInch * 1000))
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
	return &domain.InvalidError{Message: message}
}
