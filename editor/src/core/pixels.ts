// Work on the pixels themselves, without a canvas. Colors are RGBA that is not multiplied with
// alpha, as in ImageData.
import {
  adjustFast,
  averageFast,
  blurPixelsFast,
  growFast,
  refineFast,
  shadeFast,
  wandFast,
} from "./kernels";
import type { Adjust, WandStep } from "./settings";

export type Pixels = { data: Uint8ClampedArray<ArrayBuffer>; width: number; height: number };

const clamp = (value: number, low: number, high: number) => Math.min(Math.max(value, low), high);

export const channelsOf = (color: string): [number, number, number] => [
  parseInt(color.slice(1, 3), 16),
  parseInt(color.slice(3, 5), 16),
  parseInt(color.slice(5, 7), 16),
];

// ---- Colors.

// Levels, brightness, contrast and invert treat each channel alone.
function toneCurve({ black, white, gamma, brightness, contrast, invert }: Adjust): Float32Array {
  const slope = contrast >= 0 ? 1 / Math.max(1 - contrast / 100, 0.01) : 1 + contrast / 100;
  return Float32Array.from({ length: 256 }, (_, value) => {
    let out = clamp((value - black) / (white - black), 0, 1) ** (1 / gamma);
    // Towards white or black, so that both stay in reach.
    const amount = brightness / 100;
    out = amount >= 0 ? out + (1 - out) * amount : out * (1 + amount);
    out = clamp((out - 0.5) * slope + 0.5, 0, 1);
    return (invert ? 1 - out : out) * 255;
  });
}

// The same matrices as the CSS filters `hue-rotate` and `saturate`.
function colorMatrix({ hue, saturation }: Adjust): number[] {
  const s = 1 + (saturation > 0 ? saturation / 50 : saturation / 100);
  const [r, g, b] = [0.213, 0.715, 0.072];
  const saturate = [
    [r + (1 - r) * s, g - g * s, b - b * s],
    [r - r * s, g + (1 - g) * s, b - b * s],
    [r - r * s, g - g * s, b + (1 - b) * s],
  ];
  const angle = (hue * Math.PI) / 180;
  const [cos, sin] = [Math.cos(angle), Math.sin(angle)];
  const turn = [
    [r + cos * (1 - r) - sin * r, g - cos * g - sin * g, b - cos * b + sin * (1 - b)],
    [r - cos * r + sin * 0.143, g + cos * (1 - g) + sin * 0.14, b - cos * b - sin * 0.283],
    [r - cos * r - sin * (1 - r), g - cos * g + sin * g, b + cos * (1 - b) + sin * b],
  ];
  return saturate.flatMap((row) =>
    [0, 1, 2].map((column) => row.reduce((sum, value, at) => sum + value * turn[at][column], 0)),
  );
}

export function adjustPixels(pixels: Pixels, adjust: Adjust) {
  const { data } = pixels;
  const curve = toneCurve(adjust);
  const matrix = colorMatrix(adjust);
  const amount = adjust.overlay?.amount ?? 0;
  const overlay = channelsOf(adjust.overlay?.color ?? "#000000");
  if (adjustFast(pixels, curve, Float32Array.from(matrix), overlay, amount)) return;
  const [m0, m1, m2, m3, m4, m5, m6, m7, m8] = matrix;
  const [red, green, blue] = overlay;
  for (let at = 0; at < data.length; at += 4) {
    if (data[at + 3] === 0) continue;
    const [r, g, b] = [curve[data[at]], curve[data[at + 1]], curve[data[at + 2]]];
    data[at] = clamp(m0 * r + m1 * g + m2 * b, 0, 255) * (1 - amount) + red * amount;
    data[at + 1] = clamp(m3 * r + m4 * g + m5 * b, 0, 255) * (1 - amount) + green * amount;
    data[at + 2] = clamp(m6 * r + m7 * g + m8 * b, 0, 255) * (1 - amount) + blue * amount;
  }
}

// ---- Blur.

// Lines beside each other are averaged together, because memory is read faster along its rows.
const LANES = 16;

// `radius` can have a fraction: the outermost values count partly, so that small changes are seen.
function averageLines(
  values: Float32Array,
  buffer: Float32Array,
  { start, step, length, lanes }: { start: number; step: number; length: number; lanes: number },
  radius: number,
  open: boolean,
) {
  const whole = Math.floor(radius);
  const part = radius - whole;
  const size = 2 * radius + 1;
  // What is around the line is 0.
  const pad = (whole + 1) * lanes;
  buffer.fill(0, 0, pad);
  buffer.fill(0, pad + length * lanes, 2 * pad + length * lanes);
  for (let at = 0; at < length; at++) {
    const [from, to] = [start + at * step, pad + at * lanes];
    for (let lane = 0; lane < lanes; lane++) buffer[to + lane] = values[from + lane];
  }
  const sums = new Float64Array(lanes);
  for (let at = 1; at <= 2 * whole + 1; at++) {
    for (let lane = 0; lane < lanes; lane++) sums[lane] += buffer[at * lanes + lane];
  }
  for (let at = 0; at < length; at++) {
    const count = open
      ? Math.min(at + whole, length - 1) - Math.max(at - whole, 0) + 1 + 2 * part
      : size;
    const [before, after, to] = [at * lanes, at * lanes + 2 * pad, start + at * step];
    for (let lane = 0; lane < lanes; lane++) {
      const next = buffer[after + lane];
      const value = (sums[lane] + part * (buffer[before + lane] + next)) / count;
      values[to + lane] = value;
      sums[lane] += next - buffer[before + lanes + lane];
    }
  }
}

// The average of the square around each value, again and again. Around the plane is 0, or nothing
// when it is `open`.
export function averagePlane(
  values: Float32Array,
  width: number,
  height: number,
  radius: number,
  { rounds = 1, open = false } = {},
) {
  if (averageFast(values, width, height, radius, rounds, open)) return;
  const pad = 2 * (Math.floor(radius) + 1);
  const buffer = new Float32Array(Math.max(width + pad, (height + pad) * LANES));
  for (let time = 0; time < rounds; time++) {
    for (let y = 0; y < height; y++) {
      const line = { start: y * width, step: 1, length: width, lanes: 1 };
      averageLines(values, buffer, line, radius, open);
    }
    for (let x = 0; x < width; x += LANES) {
      const lanes = Math.min(LANES, width - x);
      averageLines(values, buffer, { start: x, step: width, length: height, lanes }, radius, open);
    }
  }
}

// Three averages one after another look like a Gaussian blur.
export function blurPlane(values: Float32Array, width: number, height: number, sigma: number) {
  if (sigma <= 0.05) return;
  // The variance of three averages of size 2r + 1 is ((2r + 1)² - 1) / 4.
  const radius = (Math.sqrt(4 * sigma * sigma + 1) - 1) / 2;
  averagePlane(values, width, height, radius, { rounds: 3 });
}

export function alphaOf({ data, width, height }: Pixels): Float32Array {
  const out = new Float32Array(width * height);
  for (let at = 0; at < out.length; at++) out[at] = data[at * 4 + 3];
  return out;
}

export function blurPixels(pixels: Pixels, sigma: number) {
  if (blurPixelsFast(pixels, sigma)) return;
  const { data, width, height } = pixels;
  const alpha = alphaOf(pixels);
  const colors = [0, 1, 2].map((channel) => {
    // Multiplied with alpha, or the color of empty pixels would show.
    const plane = new Float32Array(alpha.length);
    for (let at = 0; at < plane.length; at++) {
      plane[at] = (data[at * 4 + channel] * alpha[at]) / 255;
    }
    blurPlane(plane, width, height, sigma);
    return plane;
  });
  blurPlane(alpha, width, height, sigma);
  const [red, green, blue] = colors;
  for (let at = 0; at < alpha.length; at++) {
    const share = alpha[at] > 0 ? 255 / alpha[at] : 0;
    data[at * 4] = red[at] * share;
    data[at * 4 + 1] = green[at] * share;
    data[at * 4 + 2] = blue[at] * share;
    data[at * 4 + 3] = alpha[at];
  }
}

// The color between four pixels, times `light`. There is nothing around the picture.
export function sampleInto(
  { data, width, height }: Pixels,
  x: number,
  y: number,
  light: number,
  out: Uint8ClampedArray,
  to: number,
) {
  const [column, row] = [Math.floor(x), Math.floor(y)];
  const [right, below] = [x - column, y - row];
  let first = (row * width + column) * 4;
  let second = first + 4;
  let third = first + width * 4;
  let fourth = third + 4;
  // Clear pixels have no color, so colors count as much as they cover.
  let a = (1 - right) * (1 - below);
  let b = right * (1 - below);
  let c = (1 - right) * below;
  let d = right * below;
  if (column < 0 || row < 0 || column + 1 >= width || row + 1 >= height) {
    const [isLeft, isRight] = [column >= 0 && column < width, column >= -1 && column + 1 < width];
    const [isTop, isBelow] = [row >= 0 && row < height, row >= -1 && row + 1 < height];
    if (!isLeft || !isTop) a = first = 0;
    if (!isRight || !isTop) b = second = 0;
    if (!isLeft || !isBelow) c = third = 0;
    if (!isRight || !isBelow) d = fourth = 0;
  }
  a *= data[first + 3];
  b *= data[second + 3];
  c *= data[third + 3];
  d *= data[fourth + 3];
  const alpha = a + b + c + d;
  out[to + 3] = alpha;
  if (alpha <= 0) return;
  const share = light / alpha;
  out[to] = (data[first] * a + data[second] * b + data[third] * c + data[fourth] * d) * share;
  out[to + 1] =
    (data[first + 1] * a + data[second + 1] * b + data[third + 1] * c + data[fourth + 1] * d) *
    share;
  out[to + 2] =
    (data[first + 2] * a + data[second + 2] * b + data[third + 2] * c + data[fourth + 2] * d) *
    share;
}

// Fills everything with one color that has the given alpha, after a blur.
export function shade(
  into: Pixels,
  alpha: Float32Array,
  color: [number, number, number],
  settings: { blur: number; strength: number; opacity: number },
) {
  if (shadeFast(into, alpha, color, settings)) return;
  const { data, width, height } = into;
  const { blur, strength, opacity } = settings;
  const plane = alpha.slice();
  blurPlane(plane, width, height, blur);
  const [red, green, blue] = color;
  for (let at = 0; at < plane.length; at++) {
    data[at * 4] = red;
    data[at * 4 + 1] = green;
    data[at * 4 + 2] = blue;
    data[at * 4 + 3] = Math.min(255, plane[at] * strength) * opacity;
  }
}

// ---- Outline.

// Everything that is at most `radius` away from something that is seen. It measures real distances
// (Felzenszwalb and Huttenlocher), so that corners are round.
export function grow(alpha: Float32Array, width: number, height: number, radius: number) {
  const out = new Float32Array(width * height);
  if (growFast(alpha, width, height, radius, out)) return out;
  const FAR = 1e10;
  const squares = new Float64Array(width * height);
  for (let x = 0; x < width; x++) {
    let distance = FAR;
    for (let y = 0; y < height; y++) {
      distance = alpha[y * width + x] >= 128 ? 0 : distance + 1;
      squares[y * width + x] = distance;
    }
    distance = FAR;
    for (let y = height - 1; y >= 0; y--) {
      distance = alpha[y * width + x] >= 128 ? 0 : distance + 1;
      squares[y * width + x] = Math.min(squares[y * width + x], distance) ** 2;
    }
  }
  const row = new Float64Array(width);
  // The parabolas that are the lowest somewhere, and where each of them begins to be.
  const lowest = new Int32Array(width);
  const starts = new Float64Array(width + 1);
  for (let y = 0; y < height; y++) {
    row.set(squares.subarray(y * width, (y + 1) * width));
    let count = 0;
    starts[0] = -Infinity;
    for (let x = 1; x < width; x++) {
      const meet = () => {
        const other = lowest[count];
        return (row[x] + x * x - row[other] - other * other) / (2 * (x - other));
      };
      let at = meet();
      while (at <= starts[count]) {
        count--;
        at = meet();
      }
      count++;
      lowest[count] = x;
      starts[count] = at;
    }
    starts[count + 1] = Infinity;
    for (let x = 0, at = 0; x < width; x++) {
      while (starts[at + 1] < x) at++;
      const distance = Math.sqrt((x - lowest[at]) ** 2 + row[lowest[at]]);
      out[y * width + x] = Math.max(
        alpha[y * width + x],
        clamp(radius + 0.5 - distance, 0, 1) * 255,
      );
    }
  }
  return out;
}

// ---- The magic wand.

// How different two colors are, from 0 to 100. What cannot be seen has no color.
function difference(data: Uint8ClampedArray, at: number, seed: ArrayLike<number>): number {
  const [a, b] = [data[at + 3], seed[3]];
  const colors = Math.max(
    Math.abs(data[at] - seed[0]),
    Math.abs(data[at + 1] - seed[1]),
    Math.abs(data[at + 2] - seed[2]),
  );
  return (Math.max((colors * Math.min(a, b)) / 255, Math.abs(a - b)) / 255) * 100;
}

const seedOf = ({ data, width, height }: Pixels, { x, y }: WandStep["wand"]) => {
  const column = Math.min(Math.floor(x * width), width - 1);
  const row = Math.min(Math.floor(y * height), height - 1);
  const start = row * width + column;
  return { start, color: Array.from(data.slice(start * 4, start * 4 + 4)) };
};

// The pixels that the wand takes from a small copy of the picture. The editor and the print use
// the same copy, so they take the same.
export function wandRegion(sample: Pixels, wand: WandStep["wand"]) {
  const { data, width, height } = sample;
  const { start, color } = seedOf(sample, wand);
  const region = new Uint8Array(width * height);
  if (wandFast(sample, start, wand, region)) return { region, color };
  const alike = (at: number) => difference(data, at * 4, color) <= wand.tolerance;
  if (wand.everywhere) {
    for (let at = 0; at < region.length; at++) region[at] = alike(at) ? 1 : 0;
    return { region, color };
  }
  const waiting = [start];
  region[start] = 1;
  while (waiting.length > 0) {
    const at = waiting.pop()!;
    const x = at % width;
    for (const next of [x > 0 ? at - 1 : -1, x < width - 1 ? at + 1 : -1, at - width, at + width]) {
      if (next < 0 || next >= region.length || region[next] || !alike(next)) continue;
      region[next] = 1;
      waiting.push(next);
    }
  }
  return { region, color };
}

const EDGE = 2;

// The same region in the pixels of a larger picture. At its edge the colors of the large picture
// decide. A pixel there that is a mix of both sides is taken partly. What is left of it should have
// the color of the object, or a light line would be around it: these pixels are in `patch`.
export function refineRegion(
  picture: Pixels,
  sample: { width: number; height: number },
  found: { region: Uint8Array; color: number[] },
  tolerance: number,
): { taken: Uint8ClampedArray<ArrayBuffer>; patch: Uint8ClampedArray<ArrayBuffer> } {
  const { data, width, height } = picture;
  const { region, color } = found;
  const taken = new Uint8ClampedArray(width * height);
  const patch = new Uint8ClampedArray(data.length);
  if (refineFast(picture, sample, found, tolerance, taken, patch)) return { taken, patch };
  // Which pixels of the copy have only taken neighbors (2), or at least one (1).
  const near = new Uint8Array(region.length);
  for (let y = 0; y < sample.height; y++) {
    for (let x = 0; x < sample.width; x++) {
      let count = 0;
      let all = 0;
      for (let row = Math.max(0, y - 1); row <= Math.min(sample.height - 1, y + 1); row++) {
        for (
          let column = Math.max(0, x - 1);
          column <= Math.min(sample.width - 1, x + 1);
          column++
        ) {
          count += region[row * sample.width + column];
          all++;
        }
      }
      near[y * sample.width + x] = count === all ? 2 : count > 0 ? 1 : 0;
    }
  }
  const columns = Uint32Array.from({ length: width }, (_, x) =>
    Math.min(sample.width - 1, Math.floor(((x + 0.5) * sample.width) / width)),
  );
  for (let y = 0; y < height; y++) {
    const row = Math.min(sample.height - 1, Math.floor(((y + 0.5) * sample.height) / height));
    for (let x = 0; x < width; x++) {
      const state = near[row * sample.width + columns[x]];
      const at = y * width + x;
      if (state === 2) taken[at] = 255;
      else if (state === 1 && difference(data, at * 4, color) <= tolerance) taken[at] = 255;
    }
  }
  const edges = taken.slice();
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const at = y * width + x;
      if (taken[at]) continue;
      const [left, right] = [Math.max(0, x - EDGE), Math.min(width - 1, x + EDGE)];
      const [top, bottom] = [Math.max(0, y - EDGE), Math.min(height - 1, y + EDGE)];
      if (!taken[at - x + left] && !taken[at - x + right] && !taken[top * width + x]) {
        if (!taken[bottom * width + x]) continue;
      }
      // The most different neighbor is what the object looks like.
      let most = 0;
      let object = at;
      for (let row = top; row <= bottom; row++) {
        for (let column = left; column <= right; column++) {
          const other = row * width + column;
          const unlike = taken[other] ? 0 : difference(data, other * 4, color);
          if (unlike > most) [most, object] = [unlike, other];
        }
      }
      const own = difference(data, at * 4, color);
      const share = most > 0 ? clamp(own / most, 0, 1) : 1;
      if (share >= 0.97) continue;
      edges[at] = (1 - share) * 255;
      patch.set(data.subarray(object * 4, object * 4 + 3), at * 4);
      patch[at * 4 + 3] = 255;
    }
  }
  return { taken: edges, patch };
}

// ---- Lines drawn by hand.

// Leaves out points that are less than `tolerance` away from the line without them (Douglas and
// Peucker). Points are x, y, x, y.
export function simplify(points: number[], tolerance: number): number[] {
  const count = points.length / 2;
  if (count < 3) return points;
  const kept = new Uint8Array(count);
  kept[0] = kept[count - 1] = 1;
  const parts: [number, number][] = [[0, count - 1]];
  while (parts.length > 0) {
    const [first, last] = parts.pop()!;
    const [x, y] = [points[first * 2], points[first * 2 + 1]];
    const [dx, dy] = [points[last * 2] - x, points[last * 2 + 1] - y];
    const square = dx * dx + dy * dy;
    let farthest = 0;
    let distance = tolerance;
    for (let at = first + 1; at < last; at++) {
      const [px, py] = [points[at * 2] - x, points[at * 2 + 1] - y];
      const along = square > 0 ? clamp((px * dx + py * dy) / square, 0, 1) : 0;
      const away = Math.hypot(px - along * dx, py - along * dy);
      if (away > distance) [farthest, distance] = [at, away];
    }
    if (farthest) {
      kept[farthest] = 1;
      parts.push([first, farthest], [farthest, last]);
    }
  }
  return points.filter((_, at) => kept[Math.floor(at / 2)]);
}

// The distance of a point from a line through points.
export function distanceTo(points: number[], x: number, y: number): number {
  let least = Math.hypot(points[0] - x, points[1] - y);
  for (let at = 2; at < points.length; at += 2) {
    const [ax, ay] = [points[at - 2], points[at - 1]];
    const [dx, dy] = [points[at] - ax, points[at + 1] - ay];
    const square = dx * dx + dy * dy;
    const along = square > 0 ? clamp(((x - ax) * dx + (y - ay) * dy) / square, 0, 1) : 0;
    least = Math.min(least, Math.hypot(ax + along * dx - x, ay + along * dy - y));
  }
  return least;
}
