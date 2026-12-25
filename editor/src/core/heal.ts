// Copies one part of a picture over another one, so that the light and color around it stay
// (PZEP-0028). Both parts and the mask have the same size.
import { healFast, similarFast } from "./kernels";
import type { Pixels } from "./pixels";

type Plane = { values: Float32Array; known: Float32Array; width: number; height: number };

// Half the size, only from what is known.
function smaller({ values, known, width, height }: Plane): Plane {
  const [w, h] = [Math.ceil(width / 2), Math.ceil(height / 2)];
  const out = { values: new Float32Array(w * h), known: new Float32Array(w * h) };
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      let [sum, count] = [0, 0];
      for (let row = y * 2; row < Math.min(y * 2 + 2, height); row++) {
        for (let column = x * 2; column < Math.min(x * 2 + 2, width); column++) {
          sum += values[row * width + column] * known[row * width + column];
          count += known[row * width + column];
        }
      }
      if (count > 0) {
        out.values[y * w + x] = sum / count;
        out.known[y * w + x] = 1;
      }
    }
  }
  return { ...out, width: w, height: h };
}

// Fills what is not known smoothly from its edges.
function fill(plane: Plane) {
  const { values, known, width, height } = plane;
  const unknown: number[] = [];
  known.forEach((value, at) => !value && unknown.push(at));
  if (unknown.length === 0 || unknown.length === known.length) return;
  if (width > 1 || height > 1) {
    const coarse = smaller(plane);
    fill(coarse);
    for (const at of unknown) {
      const [x, y] = [at % width, Math.floor(at / width)];
      // Between the middles of the larger pixels.
      const u = Math.min(Math.max((x + 0.5) / 2 - 0.5, 0), coarse.width - 1);
      const v = Math.min(Math.max((y + 0.5) / 2 - 0.5, 0), coarse.height - 1);
      const [left, top] = [Math.floor(u), Math.floor(v)];
      const [right, bottom] = [
        Math.min(left + 1, coarse.width - 1),
        Math.min(top + 1, coarse.height - 1),
      ];
      const value = (column: number, row: number) => coarse.values[row * coarse.width + column];
      const above = value(left, top) * (1 - u + left) + value(right, top) * (u - left);
      const below = value(left, bottom) * (1 - u + left) + value(right, bottom) * (u - left);
      values[at] = above * (1 - v + top) + below * (v - top);
    }
  }
  for (let time = 0; time < 12; time++) {
    for (const at of unknown) {
      const x = at % width;
      let [sum, count] = [0, 0];
      if (x > 0) [sum, count] = [sum + values[at - 1], count + 1];
      if (x < width - 1) [sum, count] = [sum + values[at + 1], count + 1];
      if (at >= width) [sum, count] = [sum + values[at - width], count + 1];
      if (at + width < values.length) [sum, count] = [sum + values[at + width], count + 1];
      values[at] = sum / count;
    }
  }
}

// `mask` is from 0 to 255. Changes `target`.
export function healPixels(target: Pixels, source: Pixels, mask: Float32Array) {
  if (healFast(target, source, mask)) return;
  const { data, width, height } = target;
  for (let channel = 0; channel < 3; channel++) {
    const values = new Float32Array(mask.length);
    const known = new Float32Array(mask.length);
    for (let at = 0; at < mask.length; at++) {
      if (mask[at] > 0 || data[at * 4 + 3] < 128 || source.data[at * 4 + 3] < 128) continue;
      known[at] = 1;
      values[at] = data[at * 4 + channel] - source.data[at * 4 + channel];
    }
    fill({ values, known, width, height });
    for (let at = 0; at < mask.length; at++) {
      const share = ((mask[at] / 255) * source.data[at * 4 + 3]) / 255;
      if (share === 0) continue;
      const healed = source.data[at * 4 + channel] + values[at];
      data[at * 4 + channel] = data[at * 4 + channel] * (1 - share) + healed * share;
    }
  }
}

// ---- Where to copy from, when nobody says it.

// The place near the line whose surroundings look the most like those of the line. `mask` covers
// the whole sample. Returns the shift in pixels.
export function similarPlace(sample: Pixels, mask: Float32Array, size: number) {
  const found = similarFast(sample, mask, size);
  if (found !== undefined) return found ?? undefined;
  const { data, width, height } = sample;
  let [left, top, right, bottom] = [width, height, 0, 0];
  for (let at = 0; at < mask.length; at++) {
    if (mask[at] === 0) continue;
    const [x, y] = [at % width, Math.floor(at / width)];
    left = Math.min(left, x);
    right = Math.max(right, x);
    top = Math.min(top, y);
    bottom = Math.max(bottom, y);
  }
  if (right < left) return undefined;
  // A ring around the line, and what is in it for how even the other place is.
  const ring = Math.max(2, Math.round(size * 0.3));
  const box = {
    left: Math.max(0, left - ring),
    top: Math.max(0, top - ring),
    right: Math.min(width - 1, right + ring),
    bottom: Math.min(height - 1, bottom + ring),
  };
  const around: number[] = [];
  const inside: number[] = [];
  const pixels = (box.right - box.left + 1) * (box.bottom - box.top + 1);
  const step = Math.max(1, Math.floor(Math.sqrt(pixels / 900)));
  for (let y = box.top; y <= box.bottom; y += step) {
    for (let x = box.left; x <= box.right; x += step) {
      const at = y * width + x;
      if (data[at * 4 + 3] >= 128) (mask[at] > 0 ? inside : around).push(at);
    }
  }
  if (around.length === 0) return undefined;
  // How different the place is that is this far away. Smaller is better.
  const scoreOf = (x: number, y: number): number => {
    const outside =
      box.left + x < 0 || box.right + x >= width || box.top + y < 0 || box.bottom + y >= height;
    if (outside) return Infinity;
    const move = y * width + x;
    const usable = (at: number) => mask[at + move] === 0 && data[(at + move) * 4 + 3] >= 128;
    if (!inside.every(usable) || !around.every(usable)) return Infinity;
    const sums = [0, 0, 0];
    let difference = 0;
    for (const at of around) {
      for (let c = 0; c < 3; c++) {
        const value = data[(at + move) * 4 + c] - data[at * 4 + c];
        sums[c] += value;
        difference += value * value;
      }
    }
    // Another light counts less than another pattern, because healing takes the light away.
    const light = sums.reduce((sum, value) => sum + (value * value) / around.length, 0);
    return (difference - light * 0.8) / around.length;
  };

  let best: { x: number; y: number } | undefined;
  let least = Infinity;
  const attempt = (x: number, y: number) => {
    const score = scoreOf(x, y);
    if (score < least) [best, least] = [{ x, y }, score];
  };
  const reach = (length: number) => Math.min(length, size * 3) + ring;
  const [wide, high] = [reach(right - left + 1), reach(bottom - top + 1)];
  for (let turn = 0; turn < 32; turn++) {
    const angle = (turn / 32) * 2 * Math.PI;
    for (const far of [1.1, 1.4, 1.9, 2.6, 3.5]) {
      attempt(Math.round(Math.cos(angle) * far * wide), Math.round(Math.sin(angle) * far * high));
    }
  }
  // Then closer, so that lines go on where they were.
  for (let by = Math.max(1, Math.round(size / 4)); by > 0; by >>= 1) {
    if (!best) break;
    const { x, y }: { x: number; y: number } = best;
    for (let row = -2; row <= 2; row++) {
      for (let column = -2; column <= 2; column++) attempt(x + column * by, y + row * by);
    }
  }
  return best;
}
