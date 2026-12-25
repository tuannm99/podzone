// The loops over pixels in Rust, from `kernels/`. Each returns undefined or false when the TypeScript has
// to do the work: before the file is loaded, in an old browser, and when memory is full.
import type { Pixels } from "./pixels";
import type { AreaStep } from "./settings";
import type { Subject } from "./subject";

type Kernels = {
  memory: WebAssembly.Memory;
  take(bytes: number): number;
  give(at: number, bytes: number): void;
  average(
    values: number,
    width: number,
    height: number,
    radius: number,
    rounds: number,
    open: number,
  ): void;
  paeth(rows: number, above: number, length: number, height: number, out: number): void;
  find_subject(
    data: number,
    width: number,
    height: number,
    left: number,
    top: number,
    right: number,
    bottom: number,
    out: number,
  ): void;
  bend(
    flat: number,
    flatWidth: number,
    flatHeight: number,
    map: number,
    width: number,
    height: number,
    shifts: number,
    margin: number,
    out: number,
  ): void;
  adjust(
    data: number,
    count: number,
    curve: number,
    matrix: number,
    red: number,
    green: number,
    blue: number,
    amount: number,
  ): void;
  warp(
    from: number,
    fromWidth: number,
    fromHeight: number,
    nodes: number,
    cells: number,
    out: number,
    width: number,
    height: number,
  ): void;
  blur_pixels(data: number, width: number, height: number, sigma: number): void;
  shade(
    alpha: number,
    width: number,
    height: number,
    sigma: number,
    strength: number,
    red: number,
    green: number,
    blue: number,
    opacity: number,
    out: number,
  ): void;
  grow(alpha: number, width: number, height: number, radius: number): void;
  wand_region(
    data: number,
    width: number,
    height: number,
    start: number,
    tolerance: number,
    everywhere: number,
    out: number,
  ): void;
  refine_region(
    data: number,
    width: number,
    height: number,
    region: number,
    wide: number,
    high: number,
    color: number,
    tolerance: number,
    taken: number,
    patch: number,
  ): void;
  heal_pixels(target: number, source: number, mask: number, width: number, height: number): void;
  similar_place(
    data: number,
    mask: number,
    width: number,
    height: number,
    size: number,
    out: number,
  ): number;
  subject_mask(
    data: number,
    width: number,
    height: number,
    planes: number,
    wide: number,
    high: number,
    taken: number,
    patch: number,
  ): void;
};

let kernels: Kernels | undefined;

export async function useKernels(file: BufferSource) {
  const { instance } = await WebAssembly.instantiate(file);
  kernels = instance.exports as Kernels;
}

export function stopKernels() {
  kernels = undefined;
}

type Room = {
  // Returns where the bytes are.
  put(data: ArrayBufferView): number;
  empty(bytes: number): number;
  read(at: number, into: ArrayBufferView): void;
};

const bytesOf = (data: ArrayBufferView) =>
  new Uint8Array(data.buffer, data.byteOffset, data.byteLength);

function use(work: (kernels: Kernels, room: Room) => void): boolean {
  const own = kernels;
  if (!own) return false;
  const taken: [number, number][] = [];
  const empty = (bytes: number) => {
    const at = own.take(bytes);
    taken.push([at, bytes]);
    return at;
  };
  try {
    work(own, {
      empty,
      put(data) {
        const at = empty(data.byteLength);
        // The buffer is a new one after each time that the memory has grown.
        new Uint8Array(own.memory.buffer).set(bytesOf(data), at);
        return at;
      },
      read: (at, into) => bytesOf(into).set(new Uint8Array(own.memory.buffer, at, into.byteLength)),
    });
    for (const [at, bytes] of taken) own.give(at, bytes);
    return true;
  } catch {
    // Its memory cannot be trusted any more.
    stopKernels();
    return false;
  }
}

export const averageFast = (
  values: Float32Array,
  width: number,
  height: number,
  radius: number,
  rounds: number,
  open: boolean,
): boolean =>
  use((kernels, room) => {
    const at = room.put(values);
    kernels.average(at, width, height, radius, rounds, open ? 1 : 0);
    room.read(at, values);
  });

export const paethFast = (
  out: Uint8Array,
  rows: Uint8ClampedArray,
  above: Uint8ClampedArray | undefined,
  length: number,
): boolean =>
  use((kernels, room) => {
    const [from, before] = [room.put(rows), above ? room.put(above) : 0];
    const to = room.empty(out.length);
    kernels.paeth(from, before, length, rows.length / length, to);
    room.read(to, out);
  });

export function findSubjectFast(
  { data, width, height }: Pixels,
  area: AreaStep["area"],
): Subject | undefined {
  const planes = Array.from({ length: 8 }, () => new Float32Array(width * height));
  const [red, green, blue, rest, region, ...colors] = planes;
  const found = use((kernels, room) => {
    const from = room.put(data);
    const size = planes[0].byteLength;
    const to = room.empty(size * planes.length);
    const [right, bottom] = [area.x + area.width, area.y + area.height];
    kernels.find_subject(from, width, height, area.x, area.y, right, bottom, to);
    planes.forEach((plane, index) => room.read(to + index * size, plane));
  });
  return found ? { width, height, factors: [red, green, blue, rest], region, colors } : undefined;
}

export const bendFast = (
  flat: Pixels,
  map: Pixels,
  shifts: Float32Array,
  margin: number,
  out: Uint8ClampedArray,
): boolean =>
  use((kernels, room) => {
    const [from, by, way] = [room.put(flat.data), room.put(map.data), room.put(shifts)];
    const to = room.empty(out.length);
    const { width, height } = map;
    kernels.bend(from, flat.width, flat.height, by, width, height, way, margin, to);
    room.read(to, out);
  });

export const adjustFast = (
  { data }: Pixels,
  curve: Float32Array,
  matrix: Float32Array,
  [red, green, blue]: [number, number, number],
  amount: number,
): boolean =>
  use((kernels, room) => {
    const [at, tones, colors] = [room.put(data), room.put(curve), room.put(matrix)];
    kernels.adjust(at, data.length / 4, tones, colors, red, green, blue, amount);
    room.read(at, data);
  });

export const warpFast = (
  from: Pixels,
  nodes: Float64Array,
  cells: number,
  { data, width, height }: Pixels,
): boolean =>
  use((kernels, room) => {
    const [at, corners, to] = [room.put(from.data), room.put(nodes), room.empty(data.length)];
    kernels.warp(at, from.width, from.height, corners, cells, to, width, height);
    room.read(to, data);
  });

export const blurPixelsFast = ({ data, width, height }: Pixels, sigma: number): boolean =>
  use((kernels, room) => {
    const at = room.put(data);
    kernels.blur_pixels(at, width, height, sigma);
    room.read(at, data);
  });

export const shadeFast = (
  { data, width, height }: Pixels,
  alpha: Float32Array,
  [red, green, blue]: [number, number, number],
  { blur, strength, opacity }: { blur: number; strength: number; opacity: number },
): boolean =>
  use((kernels, room) => {
    const [at, to] = [room.put(alpha), room.empty(data.length)];
    kernels.shade(at, width, height, blur, strength, red, green, blue, opacity, to);
    room.read(to, data);
  });

export const growFast = (
  alpha: Float32Array,
  width: number,
  height: number,
  radius: number,
  out: Float32Array,
): boolean =>
  use((kernels, room) => {
    const at = room.put(alpha);
    kernels.grow(at, width, height, radius);
    room.read(at, out);
  });

export const wandFast = (
  { data, width, height }: Pixels,
  start: number,
  { tolerance, everywhere }: { tolerance: number; everywhere: boolean },
  region: Uint8Array,
): boolean =>
  use((kernels, room) => {
    const [at, to] = [room.put(data), room.empty(region.length)];
    kernels.wand_region(at, width, height, start, tolerance, everywhere ? 1 : 0, to);
    room.read(to, region);
  });

export const refineFast = (
  { data, width, height }: Pixels,
  sample: { width: number; height: number },
  { region, color }: { region: Uint8Array; color: number[] },
  tolerance: number,
  taken: Uint8ClampedArray,
  patch: Uint8ClampedArray,
): boolean =>
  use((kernels, room) => {
    const [at, rough] = [room.put(data), room.put(region)];
    const [to, colors] = [room.empty(taken.length), room.empty(patch.length)];
    const [wide, high] = [sample.width, sample.height];
    const seed = new DataView(Uint8Array.from(color).buffer).getUint32(0, true);
    kernels.refine_region(at, width, height, rough, wide, high, seed, tolerance, to, colors);
    room.read(to, taken);
    room.read(colors, patch);
  });

export const healFast = (
  { data, width, height }: Pixels,
  source: Pixels,
  mask: Float32Array,
): boolean =>
  use((kernels, room) => {
    const [to, from, where] = [room.put(data), room.put(source.data), room.put(mask)];
    kernels.heal_pixels(to, from, where, width, height);
    room.read(to, data);
  });

/** Null when there is no such place. */
export function similarFast({ data, width, height }: Pixels, mask: Float32Array, size: number) {
  const place = new Int32Array(2);
  let found = 0;
  const done = use((kernels, room) => {
    const [at, where, to] = [room.put(data), room.put(mask), room.empty(place.byteLength)];
    found = kernels.similar_place(at, where, width, height, size, to);
    room.read(to, place);
  });
  if (!done) return undefined;
  return found ? { x: place[0], y: place[1] } : null;
}

export const subjectMaskFast = (
  { data, width, height }: Pixels,
  subject: Subject,
  taken: Uint8ClampedArray,
  patch: Uint8ClampedArray,
): boolean =>
  use((kernels, room) => {
    const { factors, region, colors } = subject;
    const size = region.byteLength;
    const planes = new Uint8Array(size * 8);
    [...factors, region, ...colors].forEach((plane, at) => planes.set(bytesOf(plane), at * size));
    const [at, from] = [room.put(data), room.put(planes)];
    const [to, edge] = [room.empty(taken.length), room.empty(patch.length)];
    kernels.subject_mask(at, width, height, from, subject.width, subject.height, to, edge);
    room.read(to, taken);
    room.read(edge, patch);
  });
