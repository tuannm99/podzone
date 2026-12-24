package picture

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"image"
	"image/draw"
	"image/png"
	"io"
)

const (
	// A row is in memory as a whole.
	maxSide = 50_000
	// Its rows are spread over the whole file, so it is decoded at once.
	maxInterlacedPixels = 25_000_000
	// No chunk that we look into is larger.
	maxChunkBytes = maxProfileBytes

	typeGray      = 0
	typeRGB       = 2
	typePalette   = 3
	typeGrayAlpha = 4
	typeRGBA      = 6
)

// Reader reads a PNG row by row, so the memory it needs does not depend on the size of the file.
type Reader struct {
	// Size is that of the picture.
	Size image.Point
	// Alpha tells whether a part of it may be transparent.
	Alpha bool

	source *source
	head   header
	// palette has premultiplied colors.
	palette [256][4]byte
	// key is the color that is transparent, if hasKey.
	key    [3]uint16
	hasKey bool

	data        *dataReader
	pixels      io.ReadCloser
	row, before []byte
	next        int
	// whole is an interlaced picture.
	whole *image.RGBA
}

type header struct {
	width, height    int
	depth, colorType byte
	interlaced       bool
}

func (h header) channels() int {
	switch h.colorType {
	case typeRGB:
		return 3
	case typeGrayAlpha:
		return 2
	case typeRGBA:
		return 4
	default:
		return 1
	}
}

func (h header) bits() int { return h.channels() * int(h.depth) }

// source remembers why it could not be read. That is no fault of the file.
type source struct {
	file io.Reader
	err  error
}

func (s *source) Read(out []byte) (int, error) {
	n, err := s.file.Read(out)
	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}
	return n, err
}

// NewReader checks everything before the pixels. A file that we do not print is a *design.InvalidError.
func NewReader(file io.Reader) (*Reader, error) {
	r := &Reader{source: &source{file: file}}
	if err := r.readHead(); err != nil {
		return nil, r.reason(err)
	}
	return r, nil
}

// reason hides what is wrong with a file, but not that it could not be read.
func (r *Reader) reason(err error) error {
	if err == nil {
		return nil
	}
	if r.source.err != nil {
		return r.source.err
	}
	if isInvalid(err) {
		return err
	}
	return errDamaged
}

type chunk struct {
	kind   string
	length uint32
}

// nextChunk reads the begin of a chunk. sum takes what its checksum covers.
func nextChunk(from io.Reader, sum hash.Hash32) (chunk, error) {
	var head [8]byte
	if _, err := io.ReadFull(from, head[:]); err != nil {
		return chunk{}, errDamaged
	}
	sum.Reset()
	_, _ = sum.Write(head[4:])
	return chunk{kind: string(head[4:]), length: binary.BigEndian.Uint32(head[:4])}, nil
}

func checkSum(from io.Reader, sum hash.Hash32) error {
	var want [4]byte
	if _, err := io.ReadFull(from, want[:]); err != nil || binary.BigEndian.Uint32(want[:]) != sum.Sum32() {
		return errDamaged
	}
	return nil
}

func skip(from io.Reader, of chunk, sum hash.Hash32) error {
	if _, err := io.CopyN(sum, from, int64(of.length)); err != nil {
		return errDamaged
	}
	return checkSum(from, sum)
}

func (r *Reader) readHead() error {
	signature := make([]byte, len(pngSignature))
	if _, err := io.ReadFull(r.source, signature); err != nil || !bytes.Equal(signature, pngSignature) {
		return invalid("the file is not a PNG")
	}
	sum := crc32.NewIEEE()
	// What the usual decoder needs of the head.
	head := bytes.NewBuffer(bytes.Clone(pngSignature))
	profileKnown, gamma := false, uint32(0)
	for first := true; ; first = false {
		of, err := nextChunk(r.source, sum)
		if err != nil {
			return err
		}
		if first != (of.kind == "IHDR") {
			return errDamaged
		}
		if of.kind == "IDAT" {
			// 1/2.2, which programs write for sRGB.
			if !profileKnown && gamma != 0 && (gamma < 45000 || gamma > 46000) {
				return errProfile
			}
			return r.start(of, sum, head)
		}
		switch of.kind {
		case "IHDR", "PLTE", "tRNS", "sRGB", "iCCP", "cICP", "gAMA":
		default:
			if err := skip(r.source, of, sum); err != nil {
				return err
			}
			continue
		}
		if of.length > maxChunkBytes {
			return errDamaged
		}
		body := make([]byte, of.length)
		if _, err := io.ReadFull(r.source, body); err != nil {
			return errDamaged
		}
		_, _ = sum.Write(body)
		if err := checkSum(r.source, sum); err != nil {
			return err
		}
		switch of.kind {
		case "IHDR":
			err = r.readHeader(body)
		case "PLTE":
			err = r.readPalette(body)
		case "tRNS":
			err = r.readTransparency(body)
		case "sRGB":
			profileKnown = true
		case "iCCP":
			profileKnown, err = true, checkProfile(body)
		case "cICP":
			// Color primaries of BT.709 with the sRGB curve.
			if len(body) != 4 || body[0] != 1 || body[1] != 13 {
				err = errProfile
			}
			profileKnown = true
		case "gAMA":
			if len(body) == 4 {
				gamma = binary.BigEndian.Uint32(body)
			}
		}
		if err != nil {
			return err
		}
		if of.kind == "IHDR" || of.kind == "PLTE" || of.kind == "tRNS" {
			writeChunk(head, of.kind, body)
		}
	}
}

func (r *Reader) readHeader(body []byte) error {
	if len(body) != 13 {
		return errDamaged
	}
	width, height := int64(binary.BigEndian.Uint32(body)), int64(binary.BigEndian.Uint32(body[4:]))
	if width == 0 || height == 0 || width > maxPixels || height > maxPixels || width*height > maxPixels {
		return invalid(fmt.Sprintf("the image may have at most %d million pixels", maxPixels/1_000_000))
	}
	if max(width, height) > maxSide {
		return invalid(fmt.Sprintf("a side of the image may have at most %d pixels", maxSide))
	}
	r.Size = image.Pt(int(width), int(height))
	r.head = header{
		width: r.Size.X, height: r.Size.Y, depth: body[8], colorType: body[9], interlaced: body[12] == 1,
	}
	r.Alpha = r.head.colorType == typeGrayAlpha || r.head.colorType == typeRGBA
	known := body[10] == 0 && body[11] == 0 && body[12] <= 1
	switch r.head.depth {
	case 1, 2, 4:
		known = known && (r.head.colorType == typeGray || r.head.colorType == typePalette)
	case 8:
		known = known && r.head.colorType <= typeRGBA && r.head.colorType != 1 && r.head.colorType != 5
	case 16:
		known = known && (r.head.colorType == typeGray || r.head.colorType == typeRGB || r.Alpha)
	default:
		known = false
	}
	if !known {
		return errDamaged
	}
	if r.head.interlaced && width*height > maxInterlacedPixels {
		return invalid(fmt.Sprintf(
			"an interlaced PNG may have at most %d million pixels; save it without interlacing",
			maxInterlacedPixels/1_000_000,
		))
	}
	return nil
}

func (r *Reader) readPalette(body []byte) error {
	if len(body)%3 != 0 || len(body) == 0 || len(body) > 256*3 {
		return errDamaged
	}
	for index := range r.palette {
		r.palette[index] = [4]byte{3: 255}
	}
	for index := range len(body) / 3 {
		r.palette[index] = [4]byte{body[index*3], body[index*3+1], body[index*3+2], 255}
	}
	return nil
}

func (r *Reader) readTransparency(body []byte) error {
	channels := r.head.channels()
	switch r.head.colorType {
	case typePalette:
		if len(body) > len(r.palette) {
			return errDamaged
		}
		for index, alpha := range body {
			one := &r.palette[index]
			premultiply(one[:], one[0], one[1], one[2], alpha)
		}
	case typeGray, typeRGB:
		if len(body) != 2*channels {
			return errDamaged
		}
		for channel := range channels {
			r.key[channel] = binary.BigEndian.Uint16(body[channel*2:])
		}
		r.hasKey = true
	default:
		return errDamaged
	}
	r.Alpha = true
	return nil
}

func (r *Reader) start(first chunk, sum hash.Hash32, head *bytes.Buffer) error {
	if r.head.colorType == typePalette && r.palette == ([256][4]byte{}) {
		return errDamaged
	}
	if r.head.interlaced {
		// The usual decoder goes on from here, as if nothing had been read.
		begin := binary.BigEndian.AppendUint32(nil, first.length)
		begin = append(begin, first.kind...)
		decoded, err := png.Decode(io.MultiReader(head, bytes.NewReader(begin), r.source))
		if err != nil {
			return errDamaged
		}
		r.whole = image.NewRGBA(image.Rectangle{Max: r.Size})
		draw.Draw(r.whole, r.whole.Rect, decoded, decoded.Bounds().Min, draw.Src)
		return nil
	}
	r.data = &dataReader{from: r.source, left: first.length, sum: sum}
	length := (r.head.width*r.head.bits() + 7) / 8
	r.row, r.before = make([]byte, length+1), make([]byte, length+1)
	return nil
}

// dataReader joins the chunks with pixels.
type dataReader struct {
	from io.Reader
	left uint32
	sum  hash.Hash32
	// after is the first chunk behind them.
	after *chunk
}

func (d *dataReader) Read(out []byte) (int, error) {
	for d.left == 0 {
		if d.after != nil {
			return 0, io.EOF
		}
		if err := checkSum(d.from, d.sum); err != nil {
			return 0, err
		}
		of, err := nextChunk(d.from, d.sum)
		if err != nil {
			return 0, err
		}
		if of.kind != "IDAT" {
			d.after = &of
			return 0, io.EOF
		}
		d.left = of.length
	}
	n, err := d.from.Read(out[:min(len(out), int(d.left))])
	_, _ = d.sum.Write(out[:n])
	d.left -= uint32(n)
	if n > 0 {
		return n, nil
	}
	if err != nil {
		err = errDamaged
	}
	return 0, err
}

// Next writes the next row into out, which has 4 bytes for each pixel: red, green, blue and alpha, with the
// colors multiplied by alpha. After the last row it returns io.EOF, once the rest of the file is checked too.
func (r *Reader) Next(out []byte) error {
	if r.next == r.Size.Y {
		if r.whole != nil {
			return io.EOF
		}
		if err := r.finish(); err != nil {
			return r.reason(err)
		}
		return io.EOF
	}
	if r.whole != nil {
		copy(out, r.whole.Pix[r.next*r.whole.Stride:][:r.Size.X*4])
		r.next++
		return nil
	}
	if r.pixels == nil {
		var err error
		if r.pixels, err = zlib.NewReader(r.data); err != nil {
			return r.reason(err)
		}
	}
	r.row, r.before = r.before, r.row
	if _, err := io.ReadFull(r.pixels, r.row); err != nil {
		return r.reason(err)
	}
	if err := unfilter(r.row, r.before[1:], max(1, r.head.bits()/8)); err != nil {
		return err
	}
	r.convert(out, r.row[1:])
	r.next++
	return nil
}

func (r *Reader) finish() error {
	// Nothing may be left, and the end has a checksum.
	if n, err := io.ReadFull(r.pixels, make([]byte, 1)); n != 0 || !errors.Is(err, io.EOF) {
		return errDamaged
	}
	if _, err := io.Copy(io.Discard, r.data); err != nil {
		return err
	}
	of := *r.data.after
	for of.kind != "IEND" {
		if err := skip(r.source, of, r.data.sum); err != nil {
			return err
		}
		var err error
		if of, err = nextChunk(r.source, r.data.sum); err != nil {
			return err
		}
	}
	return skip(r.source, of, r.data.sum)
}

// unfilter gets the bytes of a row back. Its first byte names the filter. step is the distance to the pixel
// on the left.
func unfilter(row, before []byte, step int) error {
	filter, row := row[0], row[1:]
	before = before[:len(row)]
	switch filter {
	case 0:
	case 1:
		for at := step; at < len(row); at++ {
			row[at] += row[at-step]
		}
	case 2:
		for at, above := range before {
			row[at] += above
		}
	case 3:
		for at := range min(step, len(row)) {
			row[at] += before[at] / 2
		}
		for at := step; at < len(row); at++ {
			row[at] += byte((int(row[at-step]) + int(before[at])) / 2)
		}
	case 4:
		for at := range min(step, len(row)) {
			row[at] += before[at]
		}
		for at := step; at < len(row); at++ {
			row[at] += paeth(row[at-step], before[at], before[at-step])
		}
	default:
		return errDamaged
	}
	return nil
}

func paeth(left, above, corner byte) byte {
	toLeft := int(above) - int(corner)
	toAbove := int(left) - int(corner)
	toCorner := abs(toLeft + toAbove)
	toLeft, toAbove = abs(toLeft), abs(toAbove)
	switch {
	case toLeft <= toAbove && toLeft <= toCorner:
		return left
	case toAbove <= toCorner:
		return above
	default:
		return corner
	}
}

func abs(value int) int { return max(value, -value) }

func premultiply(out []byte, red, green, blue, alpha byte) {
	switch alpha {
	case 255:
		out[0], out[1], out[2], out[3] = red, green, blue, 255
	case 0:
		out[0], out[1], out[2], out[3] = 0, 0, 0, 0
	default:
		// Like color.NRGBA.
		wide := uint32(alpha) * 0x101
		out[0] = byte(uint32(red) * 0x101 * wide / 0xffff >> 8)
		out[1] = byte(uint32(green) * 0x101 * wide / 0xffff >> 8)
		out[2] = byte(uint32(blue) * 0x101 * wide / 0xffff >> 8)
		out[3] = alpha
	}
}

func (r *Reader) convert(out, row []byte) {
	out = out[:r.Size.X*4]
	if r.head.depth == 16 {
		r.convertWide(out, row)
		return
	}
	switch r.head.colorType {
	case typeRGBA:
		for at := 0; at < len(out); at += 4 {
			pixel := row[at : at+4 : at+4]
			premultiply(out[at:at+4:at+4], pixel[0], pixel[1], pixel[2], pixel[3])
		}
	case typeGrayAlpha:
		for x := range r.Size.X {
			gray := row[x*2]
			premultiply(out[x*4:x*4+4], gray, gray, gray, row[x*2+1])
		}
	case typeRGB:
		for x := range r.Size.X {
			pixel, to := row[x*3:x*3+3:x*3+3], out[x*4:x*4+4:x*4+4]
			to[0], to[1], to[2], to[3] = pixel[0], pixel[1], pixel[2], 255
			if r.hasKey && uint16(pixel[0]) == r.key[0] && uint16(pixel[1]) == r.key[1] &&
				uint16(pixel[2]) == r.key[2] {
				clear(to)
			}
		}
	default:
		depth := int(r.head.depth)
		most := 1<<depth - 1
		for x := range r.Size.X {
			value := int(row[x*depth/8]) >> (8 - depth - x*depth%8) & most
			to := out[x*4 : x*4+4 : x*4+4]
			if r.head.colorType == typePalette {
				copy(to, r.palette[value][:])
				continue
			}
			gray := byte(value * 255 / most)
			to[0], to[1], to[2], to[3] = gray, gray, gray, 255
			if r.hasKey && uint16(value) == r.key[0] {
				clear(to)
			}
		}
	}
}

func (r *Reader) convertWide(out, row []byte) {
	channels := r.head.channels()
	for x := range r.Size.X {
		var value [4]uint32
		for channel := range channels {
			value[channel] = uint32(binary.BigEndian.Uint16(row[(x*channels+channel)*2:]))
		}
		alpha := uint32(0xffff)
		switch r.head.colorType {
		case typeRGBA:
			alpha = value[3]
		case typeGrayAlpha:
			alpha = value[1]
		case typeGray, typeRGB:
			same := r.hasKey
			for channel := range channels {
				same = same && value[channel] == uint32(r.key[channel])
			}
			if same {
				alpha = 0
			}
		}
		if channels < 3 {
			value[1], value[2] = value[0], value[0]
		}
		for channel := range 3 {
			out[x*4+channel] = byte(value[channel] * alpha / 0xffff >> 8)
		}
		out[x*4+3] = byte(alpha >> 8)
	}
}

// ReadPart decodes a part of a picture that passed Check. The bounds of the result are those of the part in
// the whole picture, whose size it returns too. Memory is needed for the part only.
func ReadPart(file io.Reader, partOf func(size image.Point) image.Rectangle) (*image.RGBA, image.Point, error) {
	r, err := NewReader(file)
	if err != nil {
		return nil, image.Point{}, err
	}
	part := partOf(r.Size).Intersect(image.Rectangle{Max: r.Size})
	out := image.NewRGBA(part)
	row := make([]byte, r.Size.X*4)
	for y := range part.Max.Y {
		if err := r.Next(row); err != nil {
			return nil, image.Point{}, err
		}
		if y >= part.Min.Y {
			copy(out.Pix[(y-part.Min.Y)*out.Stride:][:part.Dx()*4], row[part.Min.X*4:])
		}
	}
	return out, r.Size, nil
}
