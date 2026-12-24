package picture

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"io"
)

const dataChunkBytes = 64 << 10

// writer writes a PNG row by row.
type writer struct {
	to          io.Writer
	alpha       bool
	pixels      *zlib.Writer
	data        bytes.Buffer
	row, before []byte
	filtered    []byte
}

func writeChunk(to *bytes.Buffer, kind string, body []byte) {
	to.Write(binary.BigEndian.AppendUint32(nil, uint32(len(body))))
	start := to.Len()
	to.WriteString(kind)
	to.Write(body)
	to.Write(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(to.Bytes()[start:])))
}

func newWriter(to io.Writer, size image.Point, alpha bool) (*writer, error) {
	w := &writer{to: to, alpha: alpha}
	channels, colorType := 3, byte(typeRGB)
	if alpha {
		channels, colorType = 4, typeRGBA
	}
	body := binary.BigEndian.AppendUint32(nil, uint32(size.X))
	body = binary.BigEndian.AppendUint32(body, uint32(size.Y))
	head := bytes.NewBuffer(bytes.Clone(pngSignature))
	writeChunk(head, "IHDR", append(body, 8, colorType, 0, 0, 0))
	writeChunk(head, "sRGB", []byte{0})
	if _, err := to.Write(head.Bytes()); err != nil {
		return nil, err
	}
	w.row, w.before = make([]byte, size.X*channels), make([]byte, size.X*channels)
	w.filtered = make([]byte, size.X*channels+1)
	var err error
	w.pixels, err = zlib.NewWriterLevel(&w.data, zlib.BestSpeed)
	return w, err
}

// write takes a row like Reader.Next makes it.
func (w *writer) write(pixels []byte) error {
	step := 3
	if w.alpha {
		step = 4
		for at := 0; at < len(pixels); at += 4 {
			from, to := pixels[at:at+4:at+4], w.row[at:at+4:at+4]
			switch alpha := uint32(from[3]); alpha {
			case 0, 255:
				copy(to, from)
			default:
				// Like color.NRGBAModel.
				for channel := range 3 {
					to[channel] = byte(uint32(from[channel]) * 0x101 * 0xffff / (alpha * 0x101) >> 8)
				}
				to[3] = from[3]
			}
		}
	} else {
		for x := range len(pixels) / 4 {
			copy(w.row[x*3:x*3+3], pixels[x*4:])
		}
	}
	w.filtered[0] = 4
	filtered := w.filtered[1:]
	for at, value := range w.row {
		if at < step {
			filtered[at] = value - w.before[at]
			continue
		}
		filtered[at] = value - paeth(w.row[at-step], w.before[at], w.before[at-step])
	}
	w.row, w.before = w.before, w.row
	if _, err := w.pixels.Write(w.filtered); err != nil {
		return err
	}
	return w.send(dataChunkBytes)
}

// send writes a chunk when it has enough bytes.
func (w *writer) send(least int) error {
	if w.data.Len() < least {
		return nil
	}
	var out bytes.Buffer
	writeChunk(&out, "IDAT", w.data.Bytes())
	w.data.Reset()
	_, err := w.to.Write(out.Bytes())
	return err
}

func (w *writer) close() error {
	if err := w.pixels.Close(); err != nil {
		return err
	}
	if err := w.send(1); err != nil {
		return err
	}
	var end bytes.Buffer
	writeChunk(&end, "IEND", nil)
	_, err := w.to.Write(end.Bytes())
	return err
}
