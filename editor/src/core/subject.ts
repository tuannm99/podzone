// Finds the subject of a photo in a box around it (GrabCut, Rother and others, 2004). Then the
// colors of the photo decide about soft edges such as fur (guided filter, He and others, 2010).
import { NEIGHBORS, minCut } from './min-cut';
import { blurPlane, type Pixels } from './pixels';
import type { AreaStep } from './settings';

const SIDE = 240;
const MODELS = 5;
const ROUNDS = 3;
const GAMMA = 50;

type Area = AreaStep['area'];

// The average of the pixels in each larger pixel.
function reduce({ data, width, height }: Pixels, side: number) {
  const scale = Math.min(1, side / Math.max(width, height));
  const w = Math.max(1, Math.round(width * scale));
  const h = Math.max(1, Math.round(height * scale));
  const colors = new Float32Array(w * h * 3);
  const alpha = new Float32Array(w * h);
  for (let y = 0; y < h; y++) {
    const [top, bottom] = [Math.floor((y * height) / h), Math.ceil(((y + 1) * height) / h)];
    for (let x = 0; x < w; x++) {
      const [left, right] = [Math.floor((x * width) / w), Math.ceil(((x + 1) * width) / w)];
      const sum = [0, 0, 0, 0];
      for (let row = top; row < bottom; row++) {
        for (let column = left; column < right; column++) {
          const at = (row * width + column) * 4;
          for (let channel = 0; channel < 4; channel++) sum[channel] += data[at + channel];
        }
      }
      const count = (bottom - top) * (right - left);
      for (let channel = 0; channel < 3; channel++) {
        colors[(y * w + x) * 3 + channel] = sum[channel] / count;
      }
      alpha[y * w + x] = sum[3] / count;
    }
  }
  return { colors, alpha, width: w, height: h };
}

// ---- Colors that belong together, as clouds.

type Cloud = { share: number; mean: number[]; inverse: number[]; determinant: number };

function cloudOf(colors: Float32Array, members: number[], total: number): Cloud {
  const mean = [0, 0, 0];
  for (const at of members) for (let c = 0; c < 3; c++) mean[c] += colors[at * 3 + c];
  for (let c = 0; c < 3; c++) mean[c] /= members.length;
  // The upper half of the covariance. A bit is added, as a flat color has none.
  let [rr, rg, rb, gg, gb, bb] = [0, 0, 0, 0, 0, 0];
  for (const at of members) {
    const r = colors[at * 3] - mean[0];
    const g = colors[at * 3 + 1] - mean[1];
    const b = colors[at * 3 + 2] - mean[2];
    rr += r * r;
    rg += r * g;
    rb += r * b;
    gg += g * g;
    gb += g * b;
    bb += b * b;
  }
  [rr, rg, rb, gg, gb, bb] = [rr, rg, rb, gg, gb, bb].map((value) => value / members.length);
  const inverse = invert([rr + 4, rg, rb, gg + 4, gb, bb + 4]);
  return { share: members.length / total, mean, ...inverse };
}

// Of a symmetric matrix with three rows, given by its upper half.
function invert([a, b, c, d, e, f]: number[]) {
  const [x, y, z] = [d * f - e * e, c * e - b * f, b * e - c * d];
  const determinant = a * x + b * y + c * z;
  const half = [x, y, z, a * f - c * c, b * c - a * e, a * d - b * b];
  return { inverse: half.map((value) => value / determinant), determinant };
}

function unlikely({ share, mean, inverse, determinant }: Cloud, colors: Float32Array, at: number) {
  const r = colors[at * 3] - mean[0];
  const g = colors[at * 3 + 1] - mean[1];
  const b = colors[at * 3 + 2] - mean[2];
  const [a, ab, ac, bb, bc, cc] = inverse;
  const distance = a * r * r + bb * g * g + cc * b * b + 2 * (ab * r * g + ac * r * b + bc * g * b);
  return -Math.log(share) + 0.5 * (Math.log(determinant) + distance);
}

function nearest(clouds: Cloud[], colors: Float32Array, at: number): [number, number] {
  let [best, least] = [0, Infinity];
  clouds.forEach((cloud, index) => {
    const value = unlikely(cloud, colors, at);
    if (value < least) [best, least] = [index, value];
  });
  return [best, least];
}

function learn(colors: Float32Array, members: number[], groups: (at: number) => number): Cloud[] {
  const lists = Array.from({ length: MODELS }, (): number[] => []);
  for (const at of members) lists[groups(at)].push(at);
  return lists
    .filter((list) => list.length > 0)
    .map((list) => cloudOf(colors, list, members.length));
}

// Starts with the colors that are the farthest from each other, so it always finds the same.
function firstClouds(colors: Float32Array, members: number[]): Cloud[] {
  const away = (at: number, center: number[]) =>
    (colors[at * 3] - center[0]) ** 2 +
    (colors[at * 3 + 1] - center[1]) ** 2 +
    (colors[at * 3 + 2] - center[2]) ** 2;
  const colorOf = (at: number) => Array.from(colors.subarray(at * 3, at * 3 + 3));
  const centers = [cloudOf(colors, members, members.length).mean];
  const some = members.filter((_, index) => index % 7 === 0);
  while (centers.length < MODELS) {
    let [far, most] = [some[0], -1];
    for (const at of some) {
      const distance = Math.min(...centers.map((center) => away(at, center)));
      if (distance > most) [far, most] = [at, distance];
    }
    centers.push(colorOf(far));
  }
  const closest = (at: number) => {
    let [best, least] = [0, Infinity];
    centers.forEach((center, index) => {
      const distance = away(at, center);
      if (distance < least) [best, least] = [index, distance];
    });
    return best;
  };
  for (let round = 0; round < 6; round++) {
    const sums = centers.map(() => [0, 0, 0, 0]);
    for (const at of members) {
      const sum = sums[closest(at)];
      for (let c = 0; c < 3; c++) sum[c] += colors[at * 3 + c];
      sum[3]++;
    }
    sums.forEach((sum, index) => {
      if (sum[3] > 0) centers[index] = sum.slice(0, 3).map((value) => value / sum[3]);
    });
  }
  return learn(colors, members, closest);
}

// ---- The cut.

// Pixels that look alike are expensive to separate.
function linksOf(colors: Float32Array, width: number, height: number): Float32Array {
  const links = new Float32Array(width * height * NEIGHBORS.length);
  const each = (visit: (at: number, difference: number, length: number) => void) => {
    for (let y = 0; y < height; y++) {
      for (let x = 0; x < width; x++) {
        NEIGHBORS.forEach(([dx, dy], index) => {
          const [column, row] = [x + dx, y + dy];
          if (column < 0 || row < 0 || column >= width || row >= height) return;
          const [at, other] = [(y * width + x) * 3, (row * width + column) * 3];
          let difference = 0;
          for (let c = 0; c < 3; c++) difference += (colors[at + c] - colors[other + c]) ** 2;
          visit((y * width + x) * NEIGHBORS.length + index, difference, Math.hypot(dx, dy));
        });
      }
    }
  };
  let [sum, count] = [0, 0];
  each((_, difference) => {
    sum += difference;
    count++;
  });
  const beta = sum > 0 ? count / (2 * sum) : 0;
  each((at, difference, length) => {
    links[at] = (GAMMA / length) * Math.exp(-beta * difference);
  });
  return links;
}

// Leaves out small parts, and fills small holes.
function clean(region: Uint8Array, width: number, height: number) {
  const seen = new Uint8Array(region.length);
  const parts: { value: number; members: number[] }[] = [];
  for (let start = 0; start < region.length; start++) {
    if (seen[start]) continue;
    const value = region[start];
    const members = [start];
    seen[start] = 1;
    for (const at of members) {
      const x = at % width;
      const others = [x > 0 ? at - 1 : -1, x < width - 1 ? at + 1 : -1, at - width, at + width];
      for (const other of others) {
        if (other < 0 || other >= region.length || seen[other] || region[other] !== value) continue;
        seen[other] = 1;
        members.push(other);
      }
    }
    parts.push({ value, members });
  }
  const largest = Math.max(0, ...parts.filter((p) => p.value).map((p) => p.members.length));
  for (const { value, members } of parts) {
    const least = value ? largest * 0.05 : width * height * 0.0008;
    if (members.length < least) for (const at of members) region[at] = value ? 0 : 1;
  }
}

function cut(photo: ReturnType<typeof reduce>, area: Area): Uint8Array {
  const { colors, alpha, width, height } = photo;
  const total = width * height;
  // What is outside of the box, or cannot be seen, is certainly not the subject.
  const outside = new Uint8Array(total);
  for (let at = 0; at < total; at++) {
    const x = ((at % width) + 0.5) / width;
    const y = (Math.floor(at / width) + 0.5) / height;
    const inside =
      x >= area.x && y >= area.y && x <= area.x + area.width && y <= area.y + area.height;
    outside[at] = inside && alpha[at] >= 16 ? 0 : 1;
  }
  let region: Uint8Array = outside.map((value) => 1 - value);
  const membersOf = (value: number) =>
    Array.from(region.keys()).filter((at) => region[at] === value);
  if (membersOf(0).length < MODELS || membersOf(1).length < MODELS) return region;
  let sides = [1, 0].map((value) => firstClouds(colors, membersOf(value)));
  const links = linksOf(colors, width, height);
  for (let round = 0; round < ROUNDS; round++) {
    const [subject, background] = sides;
    const terminal = new Float32Array(total);
    for (let at = 0; at < total; at++) {
      terminal[at] = outside[at]
        ? -10 * GAMMA
        : nearest(background, colors, at)[1] - nearest(subject, colors, at)[1];
    }
    region = minCut(width, height, terminal, links.slice());
    const counts = [membersOf(1), membersOf(0)];
    if (counts.some((members) => members.length < MODELS)) break;
    sides = sides.map((clouds, side) =>
      learn(colors, counts[side], (at) => nearest(clouds, colors, at)[0]),
    );
  }
  clean(region, width, height);
  return region;
}

// ---- Soft edges.

// The average of the square around each pixel.
function average(plane: Float32Array, width: number, height: number, radius: number) {
  const out = new Float32Array(plane.length);
  const line = (start: number, step: number, length: number, from: Float32Array) => {
    let sum = 0;
    for (let at = 0; at < Math.min(radius, length); at++) sum += from[start + at * step];
    for (let at = 0; at < length; at++) {
      if (at + radius < length) sum += from[start + (at + radius) * step];
      if (at - radius - 1 >= 0) sum -= from[start + (at - radius - 1) * step];
      const count = Math.min(at + radius, length - 1) - Math.max(at - radius, 0) + 1;
      out[start + at * step] = sum / count;
    }
  };
  for (let y = 0; y < height; y++) line(y * width, 1, width, plane);
  const across = out.slice();
  for (let x = 0; x < width; x++) line(x, width, height, across);
  return out;
}

// Between the pixels of a plane, `x` and `y` are in its pixels.
function between(plane: Float32Array, width: number, height: number, x: number, y: number) {
  const u = Math.min(Math.max(x, 0), width - 1);
  const v = Math.min(Math.max(y, 0), height - 1);
  const [left, top] = [Math.floor(u), Math.floor(v)];
  const right = left + 1 < width ? left + 1 : left;
  const below = (top + 1 < height ? top + 1 : top) * width;
  const [across, down] = [u - left, v - top];
  const above = top * width;
  return (
    (plane[above + left] * (1 - across) + plane[above + right] * across) * (1 - down) +
    (plane[below + left] * (1 - across) + plane[below + right] * across) * down
  );
}

export type Subject = {
  width: number;
  height: number;
  // The transparency is a sum of the colors, times the first three planes, plus the fourth.
  factors: Float32Array[];
  // 1 is certainly the subject and 0 certainly not. The factors decide between.
  region: Float32Array;
  // The colors of the subject, also a little outside of it.
  colors: Float32Array[];
};

export function findSubject(sample: Pixels, area: Area): Subject {
  const { data, width, height } = sample;
  const total = width * height;
  const photo = reduce(sample, SIDE);
  const coarse = Float32Array.from(cut(photo, area));
  // The rough region in the size of the sample. Its steps are gone after a blur.
  const rough = new Float32Array(total);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      rough[y * width + x] = between(
        coarse,
        photo.width,
        photo.height,
        ((x + 0.5) * photo.width) / width - 0.5,
        ((y + 0.5) * photo.height) / height - 0.5,
      );
    }
  }
  const step = Math.max(1, width / photo.width);
  const radius = Math.max(2, Math.round(step * 2));
  const wide = average(rough, width, height, radius);
  const region = wide.map((value) => (value > 0.995 ? 1 : value < 0.005 ? 0 : 0.5));

  const planeOf = (value: (at: number) => number) =>
    average(
      Float32Array.from({ length: total }, (_, at) => value(at)),
      width,
      height,
      radius,
    );
  const light = [0, 1, 2].map((channel) =>
    Float32Array.from({ length: total }, (_, at) => data[at * 4 + channel] / 255),
  );
  const means = light.map((plane) => average(plane, width, height, radius));
  const both = light.map((plane) => planeOf((at) => plane[at] * rough[at]));
  const pairs = [
    [0, 0],
    [0, 1],
    [0, 2],
    [1, 1],
    [1, 2],
    [2, 2],
  ].map(([a, b]) => ({ a, b, mean: planeOf((at) => light[a][at] * light[b][at]) }));
  const factors = Array.from({ length: 4 }, () => new Float32Array(total));
  for (let at = 0; at < total; at++) {
    if (region[at] !== 0.5 && wide[at] !== 0 && wide[at] !== 1) continue;
    const spread = pairs.map(
      ({ a, b, mean }) => mean[at] - means[a][at] * means[b][at] + (a === b ? 2e-4 : 0),
    );
    const [rr, rg, rb, gg, gb, bb] = invert(spread).inverse;
    const [r, g, b] = both.map((plane, channel) => plane[at] - means[channel][at] * wide[at]);
    const own = [rr * r + rg * g + rb * b, rg * r + gg * g + gb * b, rb * r + gb * g + bb * b];
    let rest = wide[at];
    for (let channel = 0; channel < 3; channel++) {
      factors[channel][at] = own[channel];
      rest -= own[channel] * means[channel][at];
    }
    factors[3][at] = rest;
  }
  const smooth = factors.map((plane) => average(plane, width, height, radius));

  const sure = region.map((value) => (value === 1 ? 1 : 0));
  const weight = sure.slice();
  blurPlane(weight, width, height, radius);
  const colors = light.map((plane) => {
    const out = plane.map((value, at) => value * sure[at]);
    blurPlane(out, width, height, radius);
    return out.map((value, at) => (weight[at] > 1e-4 ? (value / weight[at]) * 255 : -1));
  });
  return { width, height, factors: smooth, region, colors };
}

// What is seen of a picture, which may be larger than the sample. The patch has the color of the
// subject where it is mixed with the background.
export function subjectMask(picture: Pixels, subject: Subject) {
  const { data, width, height } = picture;
  const taken = new Uint8ClampedArray(width * height);
  const patch = new Uint8ClampedArray(data.length);
  for (let y = 0; y < height; y++) {
    const v = ((y + 0.5) * subject.height) / height - 0.5;
    for (let x = 0; x < width; x++) {
      const u = ((x + 0.5) * subject.width) / width - 0.5;
      const at = y * width + x;
      const near =
        Math.min(Math.max(Math.round(v), 0), subject.height - 1) * subject.width +
        Math.min(Math.max(Math.round(u), 0), subject.width - 1);
      if (subject.region[near] !== 0.5) {
        taken[at] = subject.region[near] * 255;
        continue;
      }
      const value = (plane: Float32Array) => between(plane, subject.width, subject.height, u, v);
      let share = value(subject.factors[3]);
      for (let channel = 0; channel < 3; channel++) {
        share += (value(subject.factors[channel]) * data[at * 4 + channel]) / 255;
      }
      // Almost nothing and almost everything are noise.
      share = Math.min(Math.max((share - 0.15) / 0.7, 0), 1);
      taken[at] = share * 255;
      if (share < 0.02 || share > 0.98 || subject.colors[0][near] < 0) continue;
      for (let channel = 0; channel < 3; channel++) {
        // Less of the background in the color, the less there is of the subject.
        const own = data[at * 4 + channel];
        patch[at * 4 + channel] = own * share + subject.colors[channel][near] * (1 - share);
      }
      patch[at * 4 + 3] = 255;
    }
  }
  return { taken, patch };
}
