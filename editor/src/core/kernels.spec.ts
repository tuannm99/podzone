import { afterEach, describe, expect, it } from "vitest";
import { averageFast, findSubjectFast, paethFast, stopKernels, useKernels } from "./kernels";
import file from "./kernels.wasm?inline";
import { averagePlane, blurPlane, type Pixels } from "./pixels";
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

  it("give the work back when memory is full", async () => {
    await start();
    const rows = new Uint8ClampedArray(8);
    // More than a 32-bit address can have.
    const huge = { length: 2 ** 32 - 16 } as Uint8Array;
    expect(paethFast(huge, rows, undefined, 8)).toBe(false);
    expect(averageFast(new Float32Array(9), 3, 3, 1, 1, false)).toBe(false);
  });
});
