// Package picture decides which uploaded files we accept. It has no input or output.
package picture

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"runtime"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

const (
	maxPixels = 100_000_000
	// Limits memory: 100 million pixels with 8 bits, half of that with 16 bits.
	maxDecodedBytes = 400_000_000
	// A real sRGB profile has a few kilobytes.
	maxProfileBytes = 4 << 20

	previewSize = 2000
)

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

type Preview struct {
	PNG  []byte
	Size image.Point
}

// Check returns the size of a PNG that we can print, and a copy that is small enough for a
// browser. Any other file is a *design.InvalidError.
func Check(data []byte) (image.Point, Preview, error) {
	header, err := inspect(data)
	if err != nil {
		return image.Point{}, Preview{}, err
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return image.Point{}, Preview{}, errDamaged
	}
	small := Shrink(decoded, previewSize)
	var encoded bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&encoded, small); err != nil {
		return image.Point{}, Preview{}, err
	}
	return header, Preview{PNG: encoded.Bytes(), Size: small.Rect.Size()}, nil
}

// Shrink copies an image so that no side is longer than longest. It never makes one larger.
func Shrink(source image.Image, longest int) *image.RGBA {
	bounds := source.Bounds()
	switch source.(type) {
	case *image.RGBA, *image.NRGBA:
	default:
		// The scaler is much slower with other types.
		converted := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
		draw.Draw(converted, converted.Rect, source, bounds.Min, draw.Src)
		source, bounds = converted, converted.Rect
	}
	scale := min(1, float64(longest)/float64(max(bounds.Dx(), bounds.Dy())))
	out := image.NewRGBA(image.Rect(
		0, 0,
		max(1, int(math.Round(float64(bounds.Dx())*scale))),
		max(1, int(math.Round(float64(bounds.Dy())*scale))),
	))
	matrix := f64.Aff3{
		float64(out.Rect.Dx()) / float64(bounds.Dx()), 0, 0,
		0, float64(out.Rect.Dy()) / float64(bounds.Dy()), 0,
	}
	bands := min(runtime.GOMAXPROCS(0), out.Rect.Dy())
	var group sync.WaitGroup
	for band := range bands {
		group.Go(func() {
			rows := image.Rect(0, band*out.Rect.Dy()/bands, out.Rect.Dx(), (band+1)*out.Rect.Dy()/bands)
			part, _ := out.SubImage(rows).(*image.RGBA)
			draw.BiLinear.Transform(part, matrix, source, bounds, draw.Src, nil)
		})
	}
	group.Wait()
	return out
}

// inspect checks what can be checked without decoding the pixels.
func inspect(data []byte) (image.Point, error) {
	if !bytes.HasPrefix(data, pngSignature) {
		return image.Point{}, invalid("the file is not a PNG")
	}
	var header image.Point
	profileKnown, gamma := false, uint32(0)
	rest := data[len(pngSignature):]
	for first := true; ; first = false {
		if len(rest) < 12 {
			return image.Point{}, errDamaged
		}
		length := int64(binary.BigEndian.Uint32(rest))
		kind := string(rest[4:8])
		if length > int64(len(rest)-12) {
			return image.Point{}, errDamaged
		}
		body := rest[8 : 8+length]
		rest = rest[12+length:]
		if first != (kind == "IHDR") {
			return image.Point{}, errDamaged
		}
		switch kind {
		case "IHDR":
			var err error
			if header, err = readHeader(body); err != nil {
				return image.Point{}, err
			}
		case "sRGB":
			profileKnown = true
		case "iCCP":
			if err := checkProfile(body); err != nil {
				return image.Point{}, err
			}
			profileKnown = true
		case "cICP":
			// Color primaries of BT.709 with the sRGB curve.
			if len(body) != 4 || body[0] != 1 || body[1] != 13 {
				return image.Point{}, errProfile
			}
			profileKnown = true
		case "gAMA":
			if len(body) == 4 {
				gamma = binary.BigEndian.Uint32(body)
			}
		case "IDAT":
			// 1/2.2, which programs write for sRGB.
			if !profileKnown && gamma != 0 && (gamma < 45000 || gamma > 46000) {
				return image.Point{}, errProfile
			}
			return header, nil
		}
	}
}

func readHeader(body []byte) (image.Point, error) {
	if len(body) != 13 {
		return image.Point{}, errDamaged
	}
	width, height := int64(binary.BigEndian.Uint32(body)), int64(binary.BigEndian.Uint32(body[4:]))
	if width == 0 || height == 0 || width > maxPixels || height > maxPixels || width*height > maxPixels {
		return image.Point{}, invalid(fmt.Sprintf("the image may have at most %d million pixels", maxPixels/1_000_000))
	}
	bytesPerPixel := int64(4)
	if body[8] == 16 {
		bytesPerPixel = 8
	}
	if width*height*bytesPerPixel > maxDecodedBytes {
		return image.Point{}, invalid(fmt.Sprintf(
			"an image with 16 bits per color may have at most %d million pixels; save it with 8 bits",
			maxDecodedBytes/8/1_000_000,
		))
	}
	return image.Pt(int(width), int(height)), nil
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

var errDamaged = invalid("the PNG is damaged or incomplete")

func invalid(message string) error {
	return &design.InvalidError{Message: message}
}
