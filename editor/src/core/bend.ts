// Moves the design along the folds of the fabric and puts it in their shadow, like Mockup in
// internal/podzone/media/render/render.go.

import { sampleInto, type Pixels } from "./pixels";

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
  const out = new Uint8ClampedArray(width * height * 4);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const at = y * width + x;
      const fromX = x + shifts.x[at] + margin;
      const fromY = y + shifts.y[at] + margin;
      sampleInto(flat, fromX, fromY, shading.data[at * 4] / 255, out, at * 4);
    }
  }
  return out;
}
