// Moves the design along the folds of the fabric and puts it in their shadow, like Mockup in
// internal/podzone/media/render/render.go.

// ImageData, or anything like it.
export type Pixels = { width: number; height: number; data: Uint8ClampedArray };

// How far to the right and down each pixel looks for its color.
export type Shifts = { width: number; height: number; x: Float32Array; y: Float32Array };

// `reach` is the longest way that the map can describe, in pixels of the map.
export function readShifts(map: Pixels, reach: number): Shifts {
  const { width, height, data } = map;
  const x = new Float32Array(width * height);
  const y = new Float32Array(width * height);
  for (let index = 0; index < x.length; index++) {
    x[index] = ((data[index * 4] - 128) / 127) * reach;
    y[index] = ((data[index * 4 + 1] - 128) / 127) * reach;
  }
  return { width, height, x, y };
}

// The shading is gray, and white leaves the color as it is. It has the size of the shifts; the
// flat design has `margin` more pixels on each side, which may move into the picture.
export function bend(
  flat: Pixels,
  shifts: Shifts,
  shading: Pixels,
  margin = 0,
): Uint8ClampedArray<ArrayBuffer> {
  const { width, height } = shifts;
  const { width: flatWidth, height: flatHeight, data } = flat;
  const out = new Uint8ClampedArray(width * height * 4);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const at = y * width + x;
      const fromX = x + shifts.x[at] + margin;
      const fromY = y + shifts.y[at] + margin;
      const left = Math.floor(fromX);
      const top = Math.floor(fromY);
      let [red, green, blue, alpha] = [0, 0, 0, 0];
      for (let corner = 0; corner < 4; corner++) {
        const cornerX = left + (corner & 1);
        const cornerY = top + (corner >> 1);
        if (cornerX < 0 || cornerY < 0 || cornerX >= flatWidth || cornerY >= flatHeight) {
          continue;
        }
        const source = (cornerY * flatWidth + cornerX) * 4;
        // Clear pixels have no color, so colors count as much as they cover.
        const ink =
          data[source + 3] * (1 - Math.abs(fromX - cornerX)) * (1 - Math.abs(fromY - cornerY));
        red += data[source] * ink;
        green += data[source + 1] * ink;
        blue += data[source + 2] * ink;
        alpha += ink;
      }
      if (alpha === 0) continue;
      const light = shading.data[at * 4] / 255 / alpha;
      out[at * 4] = red * light;
      out[at * 4 + 1] = green * light;
      out[at * 4 + 2] = blue * light;
      out[at * 4 + 3] = alpha;
    }
  }
  return out;
}
