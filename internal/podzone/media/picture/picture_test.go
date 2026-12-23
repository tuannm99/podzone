package picture

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

func header(width, height uint32, depth byte) []byte {
	body := binary.BigEndian.AppendUint32(nil, width)
	body = binary.BigEndian.AppendUint32(body, height)
	return append(body, depth, 6, 0, 0, 0)
}

type chunk struct {
	kind string
	body []byte
}

func pngOf(chunks ...chunk) []byte {
	out := bytes.Clone(pngSignature)
	for _, part := range chunks {
		out = binary.BigEndian.AppendUint32(out, uint32(len(part.body)))
		body := append([]byte(part.kind), part.body...)
		out = append(out, body...)
		out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(body))
	}
	return out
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

func TestInspect(t *testing.T) {
	t.Parallel()
	small := chunk{"IHDR", header(10, 20, 8)}
	data := chunk{"IDAT", []byte{1}}
	adobe := profile(t, map[string][3]float64{
		"rXYZ": {0.6097, 0.3111, 0.0195}, "gXYZ": {0.2053, 0.6257, 0.0609}, "bXYZ": {0.1492, 0.0632, 0.7446},
	})
	offset := chunk{"iCCP", nil}
	bomb := profile(t, sRGBPrimaries)
	offset.body = bomb[:len(bomb)/2]

	for name, test := range map[string]struct {
		file   []byte
		reason string
	}{
		"plain":           {pngOf(small, data), ""},
		"sRGB":            {pngOf(small, chunk{"sRGB", []byte{0}}, data), ""},
		"sRGB profile":    {pngOf(small, chunk{"iCCP", profile(t, sRGBPrimaries)}, data), ""},
		"usual gamma":     {pngOf(small, chunk{"gAMA", []byte{0, 0, 0xb1, 0x8f}}, data), ""},
		"largest":         {pngOf(chunk{"IHDR", header(10_000, 10_000, 8)}, data), ""},
		"JPEG":            {[]byte("\xff\xd8\xff\xe0 a photo"), "not a PNG"},
		"empty":           {nil, "not a PNG"},
		"cut off":         {pngOf(small, data)[:40], "damaged"},
		"no pixels":       {pngOf(small), "damaged"},
		"no header":       {pngOf(data), "damaged"},
		"wrong length":    {append(pngOf(small), 0xff, 0xff, 0xff, 0xff, 'I', 'D', 'A', 'T', 0, 0, 0, 0), "damaged"},
		"huge dimensions": {pngOf(chunk{"IHDR", header(60_000, 60_000, 1)}, data), "million pixels"},
		"overflow":        {pngOf(chunk{"IHDR", header(1<<31, 1<<31, 8)}, data), "million pixels"},
		"16 bits":         {pngOf(chunk{"IHDR", header(10_000, 6_000, 16)}, data), "16 bits"},
		"Adobe RGB":       {pngOf(small, chunk{"iCCP", adobe}, data), "color profile"},
		"broken profile":  {pngOf(small, offset, data), "color profile"},
		"Display P3":      {pngOf(small, chunk{"cICP", []byte{12, 13, 0, 1}}, data), "color profile"},
		"linear gamma":    {pngOf(small, chunk{"gAMA", []byte{0, 1, 0x86, 0xa0}}, data), "color profile"},
	} {
		_, err := inspect(test.file)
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

func TestCheck(t *testing.T) {
	t.Parallel()
	palette := image.NewPaletted(image.Rect(0, 0, 4, 2), color.Palette{color.Transparent, color.White})
	palette.SetColorIndex(1, 1, 1)
	file := encode(t, palette)
	size, preview, err := Check(file)
	require.NoError(t, err)
	assert.Equal(t, image.Pt(4, 2), size)
	assert.Equal(t, image.Pt(4, 2), preview.Size)
	decoded, err := png.Decode(bytes.NewReader(preview.PNG))
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, color.NRGBAModel.Convert(decoded.At(1, 1)))
	assert.Equal(t, color.NRGBA{}, color.NRGBAModel.Convert(decoded.At(0, 0)))

	size, preview, err = Check(encode(t, image.NewNRGBA(image.Rect(0, 0, 4000, 1))))
	require.NoError(t, err)
	assert.Equal(t, image.Pt(4000, 1), size)
	assert.Equal(t, image.Pt(2000, 1), preview.Size)

	_, _, err = Check(file[:len(file)-20])
	var invalid *design.InvalidError
	require.ErrorAs(t, err, &invalid)
}
