// Moves the design along the folds of the fabric and puts it in their shadow, like Mockup in
// internal/podzone/media/render/render.go.

import { bendFast } from "./kernels";
import { sampleInto, type Pixels } from "./pixels";

/**
 * What a print meets on the fabric. Red and green are how far to the right and down a pixel looks for its color,
 * blue is the light, where 255 leaves the color as it is, and alpha is how much is printed.
 */
export type Fabric = Pixels;

export function fabricOf(displacement: Pixels, shading: Pixels, mask: Pixels): Fabric {
  const { width, height } = displacement;
  const data = new Uint8ClampedArray(displacement.data);
  for (let at = 0; at < data.length; at += 4) {
    data[at + 2] = shading.data[at];
    data[at + 3] = mask.data[at + 3];
  }
  return { data, width, height };
}

// `reach` is the longest way that the fabric can describe, in pixels. The flat design has `margin` more
// pixels on each side, which may move into the picture.
export function bend(
  flat: Pixels,
  fabric: Fabric,
  reach: number,
  margin = 0,
): Uint8ClampedArray<ArrayBuffer> {
  const { data, width, height } = fabric;
  const out = new Uint8ClampedArray(width * height * 4);
  const shifts = Float32Array.from({ length: 256 }, (_, value) => ((value - 128) / 127) * reach);
  if (bendFast(flat, fabric, shifts, margin, out)) return out;
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const at = (y * width + x) * 4;
      if (data[at + 3] === 0) continue;
      const fromX = x + shifts[data[at]] + margin;
      const fromY = y + shifts[data[at + 1]] + margin;
      sampleInto(flat, fromX, fromY, data[at + 2] / 255, out, at);
      out[at + 3] = (out[at + 3] * data[at + 3]) / 255;
    }
  }
  return out;
}
