package picture

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math/rand/v2"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

func headOf(width, height uint32, depth byte) []byte {
	body := binary.BigEndian.AppendUint32(nil, width)
	body = binary.BigEndian.AppendUint32(body, height)
	return append(body, depth, 6, 0, 0, 0)
}

type piece struct {
	kind string
	body []byte
}

func pngOf(pieces ...piece) []byte {
	out := bytes.NewBuffer(bytes.Clone(pngSignature))
	for _, one := range pieces {
		writeChunk(out, one.kind, one.body)
	}
	return out.Bytes()
}

func profile(t *testing.T, primaries map[string][3]float64) []byte {
	t.Helper()
	raw := make([]byte, 128)
	raw = binary.BigEndian.AppendUint32(raw, uint32(len(primaries)))
	offset := uint32(len(raw) + 12*len(primaries))
	var values []byte
	for tag, xyz := range primaries {
		raw = append(raw, tag...)
		raw = binary.BigEndian.AppendUint32(raw, offset+uint32(len(values)))
		raw = binary.BigEndian.AppendUint32(raw, 20)
		values = append(values, "XYZ \x00\x00\x00\x00"...)
		for _, value := range xyz {
			values = binary.BigEndian.AppendUint32(values, uint32(int32(value*65536)))
		}
	}
	var packed bytes.Buffer
	writer := zlib.NewWriter(&packed)
	_, err := writer.Write(append(raw, values...))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return append([]byte("sRGB IEC61966-2.1\x00\x00"), packed.Bytes()...)
}

func TestTheHeadOfAFile(t *testing.T) {
	t.Parallel()
	small := piece{"IHDR", headOf(10, 20, 8)}
	data := piece{"IDAT", []byte{1}}
	adobe := profile(t, map[string][3]float64{
		"rXYZ": {0.6097, 0.3111, 0.0195}, "gXYZ": {0.2053, 0.6257, 0.0609}, "bXYZ": {0.1492, 0.0632, 0.7446},
	})
	offset := piece{"iCCP", nil}
	bomb := profile(t, sRGBPrimaries)
	offset.body = bomb[:len(bomb)/2]

	for name, test := range map[string]struct {
		file   []byte
		reason string
	}{
		"plain":           {pngOf(small, data), ""},
		"sRGB":            {pngOf(small, piece{"sRGB", []byte{0}}, data), ""},
		"sRGB profile":    {pngOf(small, piece{"iCCP", profile(t, sRGBPrimaries)}, data), ""},
		"usual gamma":     {pngOf(small, piece{"gAMA", []byte{0, 0, 0xb1, 0x8f}}, data), ""},
		"largest":         {pngOf(piece{"IHDR", headOf(10_000, 10_000, 8)}, data), ""},
		"JPEG":            {[]byte("\xff\xd8\xff\xe0 a photo"), "not a PNG"},
		"empty":           {nil, "not a PNG"},
		"cut off":         {pngOf(small, data)[:40], "damaged"},
		"no pixels":       {pngOf(small), "damaged"},
		"no header":       {pngOf(data), "damaged"},
		"too wide":        {pngOf(piece{"IHDR", headOf(90_000, 1, 8)}, data), "50000 pixels"},
		"huge dimensions": {pngOf(piece{"IHDR", headOf(60_000, 60_000, 1)}, data), "million pixels"},
		"overflow":        {pngOf(piece{"IHDR", headOf(1<<31, 1<<31, 8)}, data), "million pixels"},
		"interlaced":      {pngOf(piece{"IHDR", append(headOf(10_000, 6_000, 8)[:12], 1)}, data), "interlac"},
		"unknown depth":   {pngOf(piece{"IHDR", headOf(10, 10, 4)}, data), "damaged"},
		"changed":         {bytes.Replace(pngOf(small, data), []byte{0, 20, 8}, []byte{0, 21, 8}, 1), "damaged"},
		"Adobe RGB":       {pngOf(small, piece{"iCCP", adobe}, data), "color profile"},
		"broken profile":  {pngOf(small, offset, data), "color profile"},
		"Display P3":      {pngOf(small, piece{"cICP", []byte{12, 13, 0, 1}}, data), "color profile"},
		"linear gamma":    {pngOf(small, piece{"gAMA", []byte{0, 1, 0x86, 0xa0}}, data), "color profile"},
	} {
		_, err := NewReader(bytes.NewReader(test.file))
		if test.reason == "" {
			require.NoError(t, err, name)
			continue
		}
		var invalid *design.InvalidError
		if assert.ErrorAs(t, err, &invalid, name) {
			assert.Contains(t, invalid.Message, test.reason, name)
		}
	}
}

func encode(t *testing.T, source image.Image) []byte {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, png.Encode(&out, source))
	return out.Bytes()
}

func check(file []byte, work io.Writer) (*Reader, Preview, error) {
	r, err := NewReader(bytes.NewReader(file))
	if err != nil {
		return nil, Preview{}, err
	}
	preview, err := r.Check(work)
	return r, preview, err
}

func TestCheck(t *testing.T) {
	t.Parallel()
	palette := image.NewPaletted(image.Rect(0, 0, 4, 2), color.Palette{color.Transparent, color.White})
	palette.SetColorIndex(1, 1, 1)
	file := encode(t, palette)
	r, preview, err := check(file, nil)
	require.NoError(t, err)
	assert.Equal(t, image.Pt(4, 2), r.Size)
	assert.Equal(t, image.Pt(4, 2), preview.Size)
	decoded, err := png.Decode(bytes.NewReader(preview.PNG))
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, color.NRGBAModel.Convert(decoded.At(1, 1)))
	assert.Equal(t, color.NRGBA{}, color.NRGBAModel.Convert(decoded.At(0, 0)))

	_, preview, err = check(encode(t, image.NewNRGBA(image.Rect(0, 0, 4000, 1))), nil)
	require.NoError(t, err)
	assert.Equal(t, image.Pt(2000, 1), preview.Size)

	// Wherever it ends, and whatever changed.
	for size := range len(file) {
		_, _, err = check(file[:size], nil)
		var invalid *design.InvalidError
		require.ErrorAs(t, err, &invalid, size)
		changed := bytes.Clone(file)
		changed[size] ^= 1
		_, _, err = check(changed, nil)
		require.ErrorAs(t, err, &invalid, size)
	}
	broken := errors.New("the network broke")
	r, err = NewReader(io.MultiReader(bytes.NewReader(file[:len(file)-20]), iotest.ErrReader(broken)))
	require.NoError(t, err)
	_, err = r.Check(nil)
	require.ErrorIs(t, err, broken, "that is no fault of the file")
}

func pack(t *testing.T, rows []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	writer := zlib.NewWriter(&out)
	_, err := writer.Write(rows)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return out.Bytes()
}

// Every kind of PNG has the pixels that the usual decoder finds.
func TestRows(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewPCG(1, 2))
	area := image.Rect(0, 0, 37, 23)
	fill := func(pixels []byte) {
		for at := range pixels {
			// Neighbors are alike, so that every filter is used.
			pixels[at] = byte(at/3) + byte(random.IntN(9))
		}
	}
	files := map[string][]byte{}
	gray, gray16 := image.NewGray(area), image.NewGray16(area)
	rgba, rgba64 := image.NewNRGBA(area), image.NewNRGBA64(area)
	for _, pixels := range [][]byte{gray.Pix, gray16.Pix, rgba.Pix, rgba64.Pix} {
		fill(pixels)
	}
	files["gray"], files["gray 16"] = encode(t, gray), encode(t, gray16)
	files["rgba"], files["rgba 16"] = encode(t, rgba), encode(t, rgba64)
	for at := 3; at < len(rgba.Pix); at += 4 {
		rgba.Pix[at] = 255
		rgba64.Pix[at*2], rgba64.Pix[at*2+1] = 255, 255
	}
	files["rgb"] = encode(t, rgba)
	for at := 6; at < len(rgba64.Pix); at += 8 {
		rgba64.Pix[at], rgba64.Pix[at+1] = 255, 255
	}
	files["rgb 16"] = encode(t, rgba64)
	for _, colors := range []int{2, 4, 16, 256} {
		list := make(color.Palette, colors)
		for index := range list {
			list[index] = color.NRGBA{byte(index * 3), byte(index * 5), byte(index), byte(255 - index%3*90)}
		}
		paletted := image.NewPaletted(area, list)
		for at := range paletted.Pix {
			paletted.Pix[at] = byte(random.IntN(colors))
		}
		files[fmt.Sprintf("%d colors", colors)] = encode(t, paletted)
	}
	head := func(width, height uint32, depth, colorType, interlaced byte) piece {
		body := headOf(width, height, depth)
		body[9], body[12] = colorType, interlaced
		return piece{"IHDR", body}
	}
	files["gray with alpha"] = pngOf(head(2, 1, 8, 4, 0),
		piece{"IDAT", pack(t, []byte{0, 200, 100, 50, 255})}, piece{"IEND", nil})
	files["gray, clear color"] = pngOf(head(3, 1, 2, 0, 0), piece{"tRNS", []byte{0, 2}},
		piece{"IDAT", pack(t, []byte{0, 0b00_10_11_00})}, piece{"IEND", nil})
	files["rgb, clear color"] = pngOf(head(2, 1, 8, 2, 0), piece{"tRNS", []byte{0, 1, 0, 2, 0, 3}},
		piece{"IDAT", pack(t, []byte{0, 1, 2, 3, 1, 2, 4})}, piece{"IEND", nil})
	files["interlaced"] = pngOf(head(2, 1, 8, 0, 1), piece{"IDAT", pack(t, []byte{0, 90, 0, 170})}, piece{"IEND", nil})
	files["in small chunks"] = pngOf(head(2, 1, 8, 0, 0), piece{"tEXt", []byte("a")}, piece{"IDAT", nil},
		piece{"IDAT", pack(t, []byte{0, 90, 170})[:5]}, piece{"IDAT", pack(t, []byte{0, 90, 170})[5:]},
		piece{"tEXt", []byte("b")}, piece{"IEND", nil})

	for name, file := range files {
		decoded, err := png.Decode(bytes.NewReader(file))
		require.NoError(t, err, name)
		want := image.NewRGBA(decoded.Bounds())
		draw.Draw(want, want.Rect, decoded, image.Point{}, draw.Src)
		r, err := NewReader(iotest.OneByteReader(bytes.NewReader(file)))
		require.NoError(t, err, name)
		row := make([]byte, r.Size.X*4)
		for y := range r.Size.Y {
			require.NoError(t, r.Next(row), name)
			require.Equal(t, want.Pix[y*want.Stride:][:len(row)], row, "%s, row %d", name, y)
		}
		require.ErrorIs(t, r.Next(row), io.EOF, name)
		require.Equal(t, r.Alpha, !want.Opaque() || name == "rgba" || name == "rgba 16", name)

		part, size, err := ReadPart(bytes.NewReader(file), func(size image.Point) image.Rectangle {
			return image.Rect(1, 0, size.X+5, max(1, size.Y-1))
		})
		require.NoError(t, err, name)
		require.Equal(t, r.Size, size)
		require.Equal(t, want.SubImage(part.Rect).(*image.RGBA).Pix[:4], part.Pix[:4], name)
		require.Equal(t, want.RGBAAt(size.X-1, part.Rect.Max.Y-1), part.RGBAAt(size.X-1, part.Rect.Max.Y-1), name)
	}
}

// The copies are what the scaler for whole pictures makes.
func TestCopies(t *testing.T) {
	t.Parallel()
	for name, alpha := range map[string]bool{"opaque": false, "transparent": true} {
		source := image.NewNRGBA(image.Rect(0, 0, 7001, 900))
		for at := range len(source.Pix) / 4 {
			x, y := at%7001, at/7001
			source.Pix[at*4], source.Pix[at*4+1] = byte(x/5), byte(y+x/9)
			source.Pix[at*4+2], source.Pix[at*4+3] = byte(x*y/900), 255
			if alpha {
				source.Pix[at*4+3] = byte(x / 28)
			}
		}
		var work bytes.Buffer
		r, preview, err := check(encode(t, source), &work)
		require.NoError(t, err, name)
		require.Equal(t, alpha, r.Alpha, name)
		require.Equal(t, image.Pt(2000, 257), preview.Size)
		for longest, file := range map[int][]byte{6000: work.Bytes(), 2000: preview.PNG} {
			got, err := png.Decode(bytes.NewReader(file))
			require.NoError(t, err, name)
			whole, size, err := ReadPart(bytes.NewReader(file), func(size image.Point) image.Rectangle {
				return image.Rectangle{Max: size}
			})
			require.NoError(t, err, name)
			want := Shrink(source, longest)
			require.Equal(t, want.Rect.Size(), got.Bounds().Size(), name)
			require.Equal(t, want.Rect.Size(), size, name)
			// The preview is a copy of a copy.
			most, allowed := 0, map[int]int{6000: 2, 2000: 8}[longest]
			for at, value := range want.Pix {
				most = max(most, abs(int(value)-int(whole.Pix[at])))
			}
			require.LessOrEqual(t, most, allowed, "%s, %d", name, longest)
		}
	}
	_, ok := WorkSize(image.Pt(6000, 4000))
	require.False(t, ok)
}
