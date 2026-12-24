// The slow loops in Rust, from `kernels/`. Each returns undefined or false when the TypeScript has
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
