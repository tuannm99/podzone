package manage

import (
	"image"
	"image/color"
	"math"
)

const (
	// lightRadius hides the noise of a camera, and wideRadius is larger than a fold.
	lightRadius = 2
	wideRadius  = 160
	// dark keeps the noise of a black shirt from looking like folds.
	dark = 0.08
	// foldRadius is for slopes that a print follows, and steep is the change of light in a pixel that bends it the most.
	foldRadius = 8
	steep      = 0.01
)

// layersOf makes the shading and the folds of a photo, for people who have the photo alone. Where a place is darker
// than what is around it, there is a shadow, on a white shirt as on a black one. Where the light changes, there is a
// slope.
func layersOf(photo image.Image) (shading, folds image.Image) {
	size := photo.Bounds().Size()
	light := make([]float32, size.X*size.Y)
	for y := range size.Y {
		for x := range size.X {
			r, g, b, _ := photo.At(photo.Bounds().Min.X+x, photo.Bounds().Min.Y+y).RGBA()
			light[y*size.X+x] = (0.2126*float32(r) + 0.7152*float32(g) + 0.0722*float32(b)) / 0xffff
		}
	}
	near, wide := blur(light, size, lightRadius), blur(light, size, wideRadius)
	shadow := image.NewGray(image.Rectangle{Max: size})
	for index := range near {
		shadow.Pix[index] = toByte((near[index] + dark) / (wide[index] + dark) * 255)
	}
	smooth := blur(light, size, foldRadius)
	bend := image.NewNRGBA(image.Rectangle{Max: size})
	at := func(x, y int) float32 {
		return smooth[min(max(y, 0), size.Y-1)*size.X+min(max(x, 0), size.X-1)]
	}
	slope := func(change float32) uint8 { return toByte(128 + min(max(change/2/steep, -1), 1)*127) }
	for y := range size.Y {
		for x := range size.X {
			bend.SetNRGBA(x, y, color.NRGBA{
				R: slope(at(x+1, y) - at(x-1, y)), G: slope(at(x, y+1) - at(x, y-1)), B: 128, A: 255,
			})
		}
	}
	return shadow, bend
}

func toByte(value float32) uint8 { return uint8(math.Round(float64(min(max(value, 0), 255)))) }

// blur is three box blurs, which are close to a Gaussian one and take as long for any radius.
func blur(source []float32, size image.Point, radius int) []float32 {
	out := append([]float32(nil), source...)
	line := make([]float32, max(size.X, size.Y))
	for range 3 {
		for y := range size.Y {
			boxBlur(out[y*size.X:], line[:size.X], 1, radius)
		}
		for x := range size.X {
			boxBlur(out[x:], line[:size.Y], size.X, radius)
		}
	}
	return out
}

// boxBlur changes the values that are step apart. At the ends it takes the mean of what is there.
func boxBlur(values, line []float32, step, radius int) {
	for index := range line {
		line[index] = values[index*step]
	}
	var sum float64
	from, to := 0, 0
	for index := range line {
		for ; to < min(index+radius+1, len(line)); to++ {
			sum += float64(line[to])
		}
		for ; from < index-radius; from++ {
			sum -= float64(line[from])
		}
		values[index*step] = float32(sum / float64(to-from))
	}
}
