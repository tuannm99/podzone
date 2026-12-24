package picture

import (
	"image"
	"math"
)

// share is how much pixels of the source, from first on, count for one pixel of the copy.
type share struct {
	first   int
	weights []float32
}

// shares weighs like draw.BiLinear, whose kernel is as wide as the copy is smaller.
func shares(from, to int) []share {
	scale := float64(from) / float64(to)
	reach := max(scale, 1)
	out := make([]share, to)
	for index := range out {
		center := (float64(index) + 0.5) * scale
		first := max(0, int(math.Floor(center-reach)))
		last := min(from, int(math.Ceil(center+reach)))
		sum, weights := 0.0, make([]float64, 0, last-first)
		for at := first; at < last; at++ {
			weight := max(0, 1-math.Abs(float64(at)+0.5-center)/reach)
			weights = append(weights, weight)
			sum += weight
		}
		out[index] = share{first: first, weights: make([]float32, len(weights))}
		for at, weight := range weights {
			out[index].weights[at] = float32(weight / sum)
		}
	}
	return out
}

// shrinker makes a smaller copy of a picture that comes row by row. It holds the rows of the copy that are
// not complete yet.
type shrinker struct {
	size          image.Point
	columns, rows []share
	at, done      int
	thin          []float32
	open          [][]float32
	out           []byte
	emit          func(row []byte) error
}

func newShrinker(from, to image.Point, emit func(row []byte) error) *shrinker {
	return &shrinker{
		size: to, columns: shares(from.X, to.X), rows: shares(from.Y, to.Y),
		thin: make([]float32, to.X*4), out: make([]byte, to.X*4), emit: emit,
	}
}

func (s *shrinker) add(row []byte) error {
	if len(s.columns)*4 == len(row) {
		for at, value := range row {
			s.thin[at] = float32(value)
		}
	} else {
		for x, column := range s.columns {
			var red, green, blue, alpha float32
			from := row[column.first*4:][:len(column.weights)*4]
			for index, weight := range column.weights {
				pixel := from[index*4 : index*4+4 : index*4+4]
				red += weight * float32(pixel[0])
				green += weight * float32(pixel[1])
				blue += weight * float32(pixel[2])
				alpha += weight * float32(pixel[3])
			}
			to := s.thin[x*4 : x*4+4 : x*4+4]
			to[0], to[1], to[2], to[3] = red, green, blue, alpha
		}
	}
	for index := s.done; index < len(s.rows) && s.rows[index].first <= s.at; index++ {
		if index-s.done == len(s.open) {
			s.open = append(s.open, make([]float32, s.size.X*4))
		}
		weights := s.rows[index].weights
		offset := s.at - s.rows[index].first
		if offset < len(weights) {
			weight, sums := weights[offset], s.open[index-s.done]
			for at, value := range s.thin {
				sums[at] += weight * value
			}
		}
	}
	s.at++
	for s.done < len(s.rows) && s.rows[s.done].first+len(s.rows[s.done].weights) <= s.at {
		sums := s.open[0]
		for at, sum := range sums {
			s.out[at] = byte(min(255, sum+0.5))
		}
		if err := s.emit(s.out); err != nil {
			return err
		}
		clear(sums)
		s.open = append(s.open[1:], sums)
		s.done++
	}
	return nil
}
