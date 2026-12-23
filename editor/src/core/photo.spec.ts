import { describe, expect, it } from "vitest";
import { imageLayer, type ImageLayer } from "./document";
import { healPixels, similarPlace } from "./heal";
import { minCut } from "./min-cut";
import type { Pixels } from "./pixels";
import { flatWarp, hasPixels, isFlat, withPixels } from "./settings";
import { findSubject, subjectMask } from "./subject";
import {
  WARPS,
  fromPart,
  moveControl,
  readyWarp,
  stretchOf,
  toPart,
  unwarpPoint,
  warpPixels,
  warpPoint,
} from "./warp";

function picture(width: number, height: number, color: (x: number, y: number) => number[]): Pixels {
  const data = new Uint8ClampedArray(width * height * 4);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const [red, green, blue, alpha = 255] = color(x, y);
      data.set([red, green, blue, alpha], (y * width + x) * 4);
    }
  }
  return { data, width, height };
}
const at = ({ data, width }: Pixels, x: number, y: number) =>
  Array.from(data.subarray((y * width + x) * 4, (y * width + x) * 4 + 4));
// The same noise each time.
const noise = (x: number, y: number) => ((x * 7919 + y * 104_729) % 17) - 8;

describe("Warp", () => {
  const box = { x: 100, y: 80, width: 60, height: 40, rotation: 30 };

  it("leaves a layer alone when no point was moved", () => {
    const point = warpPoint(flatWarp, { x: 0.2, y: 0.7 });
    expect(point.x).toBeCloseTo(0.2);
    expect(point.y).toBeCloseTo(0.7);
    expect(hasPixels(withPixels(imageLayer("design", "Badge", box), { warp: flatWarp }))).toBe(
      false,
    );
    for (const kind of WARPS) expect(isFlat(readyWarp(kind, 0))).toBe(true);
  });

  it("finds where a bent point comes from", () => {
    for (const kind of WARPS) {
      for (const bend of [-0.6, 0.6]) {
        const warp = readyWarp(kind, bend);
        for (const from of [
          { x: 0.1, y: 0.1 },
          { x: 0.5, y: 0.9 },
          { x: 0.8, y: 0.3 },
        ]) {
          const back = unwarpPoint(warp, warpPoint(warp, from));
          expect(back.x).toBeCloseTo(from.x, 3);
          expect(back.y).toBeCloseTo(from.y, 3);
        }
      }
    }
  });

  it("goes between a turned, mirrored and cropped layer and the place", () => {
    const layer: ImageLayer = {
      ...imageLayer("design", "Badge", box),
      flipX: true,
      crop: { left: 0.2, top: 0, right: 0.1, bottom: 0.3 },
      warp: readyWarp("flag", 0.5),
    };
    const back = toPart(layer, fromPart(layer, { x: 0.4, y: 0.5 }));
    expect(back.x).toBeCloseTo(0.4, 4);
    expect(back.y).toBeCloseTo(0.5, 4);
  });

  it("moves a corner with its handles, and stays in the limits of the server", () => {
    const corner = moveControl(flatWarp, 0, { x: -0.1, y: 0 });
    expect(corner[0]).toBeCloseTo(-0.1);
    expect(corner[2]).toBeCloseTo(1 / 3 - 0.1, 3);
    expect(corner[4]).toBeCloseTo(2 / 3, 3);
    expect(Math.min(...moveControl(flatWarp, 0, { x: -9, y: -9 }))).toBe(-1);
    expect(stretchOf(corner)).toEqual({ x: 1.1, y: 1 });
    expect(stretchOf(undefined)).toEqual({ x: 1, y: 1 });
  });

  it("draws the same pixels without a bend, and no gaps with one", () => {
    const from = picture(40, 30, (x, y) => [x * 6, y * 8, 90]);
    const into = picture(44, 34, () => [0, 0, 0, 0]);
    warpPixels(from, flatWarp, into, { left: 2, top: 2 });
    for (const [x, y] of [
      [0, 0],
      [39, 29],
      [17, 8],
    ]) {
      at(into, x + 2, y + 2).forEach((value, channel) =>
        expect(Math.abs(value - at(from, x, y)[channel])).toBeLessThanOrEqual(1),
      );
    }
    expect(at(into, 0, 0)[3]).toBe(0);

    const large = picture(120, 90, () => [0, 0, 0, 0]);
    warpPixels(from, readyWarp("arc", 0.7), large, { left: 40, top: 30 });
    for (let y = 0; y < 90; y++) {
      const row = Array.from({ length: 120 }, (_, x) => at(large, x, y)[3]);
      const seen = row.flatMap((alpha, x) => (alpha > 250 ? [x] : []));
      // Around the bend a row may leave the layer once and come back.
      const gaps = seen.filter((x, index) => index > 0 && x - seen[index - 1] > 1).length;
      expect(gaps).toBeLessThanOrEqual(1);
    }
  });
});

describe("Heal", () => {
  it("takes the pattern from elsewhere and keeps the light", () => {
    // Darker to the right, with a red spot.
    const light = (x: number) => 200 - x * 2;
    const isSpot = (x: number, y: number) => Math.hypot(x - 45, y - 20) < 5;
    const whole = picture(60, 40, (x, y) =>
      isSpot(x, y) ? [255, 0, 0] : [light(x), light(x), light(x)],
    );
    const source = picture(60, 40, (x) => [light(x - 25), light(x - 25), light(x - 25)]);
    const mask = Float32Array.from({ length: 60 * 40 }, (_, index) =>
      Math.hypot((index % 60) - 45, Math.floor(index / 60) - 20) < 7 ? 255 : 0,
    );
    healPixels(whole, source, mask);
    for (const x of [41, 45, 49]) {
      for (const value of at(whole, x, 20).slice(0, 3)) {
        expect(Math.abs(value - light(x))).toBeLessThanOrEqual(3);
      }
    }
    expect(at(whole, 10, 10)).toEqual([180, 180, 180, 255]);
  });

  it("finds a place that looks like what is around the line", () => {
    // Stripes, with a spot on a light one.
    const sample = picture(120, 120, (x, y) => {
      if (Math.hypot(x - 60, y - 60) < 4) return [255, 0, 0];
      const value = Math.floor(y / 12) % 2 ? 60 : 220;
      return [value, value, value];
    });
    const mask = Float32Array.from({ length: 120 * 120 }, (_, index) =>
      Math.hypot((index % 120) - 60, Math.floor(index / 120) - 60) < 6 ? 255 : 0,
    );
    const found = similarPlace(sample, mask, 12)!;
    expect(found).toBeDefined();
    // Along the stripes, or whole pairs of them away.
    const off = ((found.y % 24) + 24) % 24;
    expect(Math.min(off, 24 - off)).toBeLessThanOrEqual(2);
  });
});

describe("Subject", () => {
  it("cuts where it is the cheapest", () => {
    // Three pixels: the middle one is closer to the left one.
    const links = new Float32Array(3 * 8);
    links[0 * 8] = links[1 * 8 + 1] = 5;
    links[1 * 8] = links[2 * 8 + 1] = 1;
    expect(Array.from(minCut(3, 1, new Float32Array([9, -0.5, -9]), links))).toEqual([1, 1, 0]);
  });

  it("agrees with every other way to cut a small picture", () => {
    let seed = 7;
    const random = () => (seed = (seed * 16_807) % 2_147_483_647) / 2_147_483_647;
    const steps = [1, 0, 0, 1, 1, 1, -1, 1];
    for (let round = 0; round < 30; round++) {
      const terminal = Float32Array.from({ length: 12 }, () => random() * 10 - 5);
      const links = new Float32Array(12 * 8);
      const pairs: [number, number, number][] = [];
      for (let node = 0; node < 12; node++) {
        for (let side = 0; side < 4; side++) {
          const x = (node % 4) + steps[side * 2];
          const y = Math.floor(node / 4) + steps[side * 2 + 1];
          if (x < 0 || x > 3 || y > 2) continue;
          const cost = random() * 4;
          links[node * 8 + side * 2] = links[(y * 4 + x) * 8 + side * 2 + 1] = cost;
          pairs.push([node, y * 4 + x, cost]);
        }
      }
      const costOf = (side: (node: number) => number) =>
        terminal.reduce(
          (sum, value, node) => sum + (side(node) ? Math.max(-value, 0) : Math.max(value, 0)),
          0,
        ) + pairs.reduce((sum, [a, b, cost]) => sum + (side(a) === side(b) ? 0 : cost), 0);
      let least = Infinity;
      for (let way = 0; way < 4096; way++) {
        least = Math.min(
          least,
          costOf((node) => (way >> node) & 1),
        );
      }
      const found = minCut(4, 3, terminal.slice(), links.slice());
      expect(costOf((node) => found[node])).toBeCloseTo(least, 3);
    }
  });

  it("finds what a photo shows, and does not need its box to be exact", () => {
    const isBall = (x: number, y: number) => Math.hypot(x - 80, y - 60) < 30;
    const photo = picture(160, 120, (x, y) => {
      const grain = noise(x, y);
      if (isBall(x, y)) return [200 + grain, 60 + grain, 40 + grain];
      return [90 + grain + x / 8, 120 + grain, 150 + grain - y / 8];
    });
    const subject = findSubject(photo, { x: 0.15, y: 0.1, width: 0.7, height: 0.8 });
    const { taken, patch } = subjectMask(photo, subject);
    let wrong = 0;
    for (let y = 0; y < 120; y++) {
      for (let x = 0; x < 160; x++) {
        const far = Math.abs(Math.hypot(x - 80, y - 60) - 30) > 2;
        if (far && taken[y * 160 + x] > 128 !== isBall(x, y)) wrong++;
      }
    }
    expect(wrong).toBeLessThan(20);
    expect(patch.length).toBe(photo.data.length);
    // The same for a picture with more pixels, as in the print.
    const large = picture(320, 240, (x, y) => at(photo, x >> 1, y >> 1));
    const print = subjectMask(large, subject);
    expect(print.taken[120 * 320 + 160]).toBe(255);
    expect(print.taken[10 * 320 + 10]).toBe(0);
  });
});
