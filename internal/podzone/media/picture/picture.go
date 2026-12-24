// Package picture decides which uploaded files we accept. It has no input or output.
package picture

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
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
	// A real sRGB profile has a few kilobytes.
	maxProfileBytes = 4 << 20

	previewSize = 2000
	workSize    = 6000
)

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

type Preview struct {
	PNG  []byte
	Size image.Point
}

// WorkSize is that of a copy that has enough pixels for nearly every print. ok is false for a picture that is
// not larger.
func WorkSize(size image.Point) (work image.Point, ok bool) {
	work = fit(size, workSize)
	return work, work != size
}

func fit(size image.Point, longest int) image.Point {
	scale := min(1, float64(longest)/float64(max(size.X, size.Y)))
	side := func(length int) int { return max(1, int(math.Round(float64(length)*scale))) }
	return image.Pt(side(size.X), side(size.Y))
}

// Check reads the whole file and returns a copy that is small enough for a browser. work takes the PNG with
// WorkSize, and is nil when there is none. A file that we cannot print is a *design.InvalidError.
func (r *Reader) Check(work io.Writer) (Preview, error) {
	small := image.NewRGBA(image.Rectangle{Max: fit(r.Size, previewSize)})
	rows := 0
	keep := func(row []byte) error {
		copy(small.Pix[rows*small.Stride:], row)
		rows++
		return nil
	}
	add, end := newShrinker(r.Size, small.Rect.Max, keep).add, func() error { return nil }
	if size, ok := WorkSize(r.Size); ok && work != nil {
		file, err := newWriter(work, size, r.Alpha)
		if err != nil {
			return Preview{}, err
		}
		// The preview is made from the work copy, which is quicker.
		preview := newShrinker(size, small.Rect.Max, keep)
		add, end = newShrinker(r.Size, size, func(row []byte) error {
			if err := file.write(row); err != nil {
				return err
			}
			return preview.add(row)
		}).add, file.close
	}
	row := make([]byte, r.Size.X*4)
	for {
		err := r.Next(row)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Preview{}, err
		}
		if err := add(row); err != nil {
			return Preview{}, err
		}
	}
	if err := end(); err != nil {
		return Preview{}, err
	}
	var encoded bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&encoded, small); err != nil {
		return Preview{}, err
	}
	return Preview{PNG: encoded.Bytes(), Size: small.Rect.Size()}, nil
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
	out := image.NewRGBA(image.Rectangle{Max: fit(bounds.Size(), longest)})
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

func isInvalid(err error) bool {
	var known *design.InvalidError
	return errors.As(err, &known)
}
