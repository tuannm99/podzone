import { afterEach, describe, expect, it } from "vitest";
import { averageFast, findSubjectFast, paethFast, stopKernels, useKernels } from "./kernels";
import file from "./kernels.wasm?inline";
import { bend } from "./bend";
import { healPixels, similarPlace } from "./heal";
import {
  adjustPixels,
  averagePlane,
  blurPixels,
  blurPlane,
  grow,
  refineRegion,
  shade,
  wandRegion,
  type Pixels,
} from "./pixels";
import { warpPixels, readyWarp } from "./warp";
import { encodePng, type Strip } from "./png";
import { findSubject, subjectMask } from "./subject";

const start = async () => useKernels(await (await fetch(file)).arrayBuffer());

// The same each time.
function random(seed: number) {
  let state = seed;
  return () => (state = (state * 16_807) % 2_147_483_647) / 2_147_483_647;
}

// What the TypeScript gives, and then what Rust gives.
async function both<T>(work: () => T | Promise<T>): Promise<[T, T]> {
  stopKernels();
  const slow = await work();
  await start();
  return [slow, await work()];
}

const farthest = (one: ArrayLike<number>, other: ArrayLike<number>) => {
  expect(one.length).toBe(other.length);
  let most = 0;
  for (let at = 0; at < one.length; at++) most = Math.max(most, Math.abs(one[at] - other[at]));
  return most;
};

// Blots with soft edges on clear ground, with some noise.
function design(width: number, height: number, seed = 7): Pixels {
  const next = random(seed);
  const data = new Uint8ClampedArray(width * height * 4);
  for (let at = 0; at < width * height; at++) {
    const [x, y] = [at % width, Math.floor(at / width)];
    const wave = Math.sin(x / 9 + seed) + Math.cos(y / 7);
    data.set([x * 3 + next() * 20, y * 4, 200 - x, (wave + 0.6) * 300], at * 4);
  }
  return { data, width, height };
}
const copy = (pixels: Pixels): Pixels => ({ ...pixels, data: pixels.data.slice() });

describe("The loops in Rust", () => {
  afterEach(stopKernels);

  it("are used once they are loaded", async () => {
    const plane = new Float32Array(9);
    expect(averageFast(plane, 3, 3, 1, 1, false)).toBe(false);
    await start();
    expect(averageFast(plane, 3, 3, 1, 1, false)).toBe(true);
  });

  it("blur like the TypeScript, in any size", async () => {
    for (const [width, height, sigma] of [
      [1, 1, 2],
      [5, 3, 9],
      [16, 4, 1.3],
      [37, 22, 0.4],
      [130, 71, 12.7],
    ]) {
      const next = random(width);
      const plane = Float32Array.from({ length: width * height }, () => next() * 255);
      const [slow, fast] = await both(() => {
        const out = plane.slice();
        blurPlane(out, width, height, sigma);
        return out;
      });
      expect(farthest(slow, fast)).toBeLessThan(0.01);
      const [open, openFast] = await both(() => {
        const out = plane.slice();
        averagePlane(out, width, height, 4, { open: true });
        return out;
      });
      expect(farthest(open, openFast)).toBeLessThan(0.01);
      // An average stays between the values.
      const flat = plane.fill(7);
      averagePlane(flat, width, height, 4, { open: true });
      expect(farthest(flat, new Float32Array(flat.length).fill(7))).toBeLessThan(0.001);
    }
  });

  it("find the same subject", async () => {
    const [width, height] = [320, 210];
    const next = random(5);
    const photo: Pixels = { data: new Uint8ClampedArray(width * height * 4), width, height };
    for (let at = 0; at < width * height; at++) {
      const [x, y] = [at % width, Math.floor(at / width)];
      const inside = Math.hypot(x - 170, (y - 100) * 1.4) < 70 + 6 * Math.sin(x / 5);
      const grain = next() * 30;
      const color = inside ? [190, 70 + x / 8, 50] : [80 + x / 6, 120, 160 - y / 4];
      photo.data.set([...color.map((value) => value + grain), 255], at * 4);
    }
    const area = { x: 0.2, y: 0.1, width: 0.65, height: 0.8 };
    const [slow, fast] = await both(() => findSubject(photo, area));
    expect(findSubjectFast(photo, area)).toEqual(fast);
    expect(farthest(slow.region, fast.region)).toBe(0);
    const [one, other] = [subjectMask(photo, slow), subjectMask(photo, fast)];
    expect(farthest(one.taken, other.taken)).toBeLessThanOrEqual(1);
    expect(farthest(one.patch, other.patch)).toBeLessThanOrEqual(1);
  });

  it("write the same PNG", async () => {
    const [width, height] = [29, 8];
    const next = random(3);
    const strip = (rows: number): Strip => ({
      width,
      height: rows,
      data: Uint8ClampedArray.from({ length: width * rows * 4 }, () => next() * 256),
    });
    const strips = [strip(3), strip(5)];
    const [slow, fast] = await both(
      async () => new Uint8Array(await (await encodePng(width, height, 300, strips)).arrayBuffer()),
    );
    expect(fast).toEqual(slow);
  });

  it("bend a design onto the fabric", async () => {
    const [flat, map] = [design(74, 61), design(60, 47, 3)];
    const [slow, fast] = await both(() => bend(flat, map, 6.5, 7));
    expect(farthest(slow, fast)).toBeLessThanOrEqual(1);
    expect(slow.some((value) => value > 0)).toBe(true);
  });

  it("change colors", async () => {
    const overlay = { color: "#3366cc", amount: 0.3 };
    const rest = { black: 10, white: 230, gamma: 1.4, brightness: 12, contrast: 20 };
    const adjust = { ...rest, invert: false, hue: 40, saturation: 30, overlay };
    const [slow, fast] = await both(() => {
      const pixels = design(50, 40);
      adjustPixels(pixels, adjust);
      return pixels.data;
    });
    expect(farthest(slow, fast)).toBeLessThanOrEqual(1);
    expect(slow).not.toEqual(design(50, 40).data);
  });

  it("blur a layer and warp it", async () => {
    const [soft, softFast] = await both(() => {
      const pixels = design(70, 40);
      blurPixels(pixels, 2.5);
      return pixels;
    });
    // A color that hardly covers anything is rounded from nearly nothing.
    const seen = ({ data }: Pixels) => data.map((value, at) => (data[at | 3] > 8 ? value : 0));
    expect(farthest(seen(soft), seen(softFast))).toBeLessThanOrEqual(1);
    const [bent, bentFast] = await both(() => {
      const into = { data: new Uint8ClampedArray(90 * 60 * 4), width: 90, height: 60 };
      warpPixels(design(70, 40), readyWarp("arc", 0.5), into, { left: 10, top: 10 });
      return into.data;
    });
    expect(farthest(bent, bentFast)).toBeLessThanOrEqual(1);
    expect(bent.some((value) => value > 0)).toBe(true);
  });

  it("make outlines and shadows", async () => {
    const { data, width, height } = design(80, 50);
    const alpha = Float32Array.from({ length: width * height }, (_, at) => data[at * 4 + 3]);
    const [line, lineFast] = await both(() => grow(alpha, width, height, 4.3));
    expect(farthest(line, lineFast)).toBeLessThan(0.01);
    const [empty, emptyFast] = await both(() => grow(new Float32Array(20), 5, 4, 2));
    expect(emptyFast).toEqual(empty);
    const [shadow, shadowFast] = await both(() => {
      const into = { data: new Uint8ClampedArray(data.length), width, height };
      shade(into, alpha, [10, 200, 30], { blur: 3, strength: 2, opacity: 0.6 });
      return into.data;
    });
    expect(farthest(shadow, shadowFast)).toBeLessThanOrEqual(1);
  });

  it("take the same with the wand", async () => {
    const [sample, picture] = [design(40, 30), design(80, 60)];
    for (const everywhere of [false, true]) {
      const wand = { x: 0.3, y: 0.4, tolerance: 25, everywhere };
      const [slow, fast] = await both(() => {
        const found = wandRegion(sample, wand);
        return { found, ...refineRegion(picture, sample, found, 25) };
      });
      expect(fast).toEqual(slow);
      expect(slow.found.region.some((value) => value === 1)).toBe(true);
    }
  });

  it("heal the same", async () => {
    const solid = design(120, 90);
    for (let at = 3; at < solid.data.length; at += 4) solid.data[at] = 255;
    const mask = Float32Array.from({ length: 120 * 90 }, (_, at) => {
      const away = Math.hypot((at % 120) - 60, Math.floor(at / 120) - 45);
      return Math.min(255, Math.max(0, (9 - away) * 100));
    });
    const [place, placeFast] = await both(() => similarPlace(solid, mask, 12));
    expect(place).toBeDefined();
    expect(placeFast).toEqual(place);
    expect(
      (
        await both(() =>
          similarPlace(
            solid,
            mask.map(() => 0),
            12,
          ),
        )
      )[1],
    ).toBeUndefined();
    const [slow, fast] = await both(() => {
      const target = copy(solid);
      healPixels(target, design(120, 90, 2), mask);
      return target.data;
    });
    expect(farthest(slow, fast)).toBeLessThanOrEqual(1);
    expect(slow).not.toEqual(solid.data);
  });

  it("give the work back when memory is full", async () => {
    await start();
    const rows = new Uint8ClampedArray(8);
    // More than a 32-bit address can have.
    const huge = { length: 2 ** 32 - 16 } as Uint8Array;
    expect(paethFast(huge, rows, undefined, 8)).toBe(false);
    expect(averageFast(new Float32Array(9), 3, 3, 1, 1, false)).toBe(false);
  });
});
