import { describe, expect, it } from "vitest";
import { cropTo } from "./commands";
import {
  contentMatrix,
  imageLayer,
  paintLayer,
  plainImage,
  visibleArt,
  withClips,
  type ImageLayer,
  type Place,
} from "./document";
import { apply, applyInverse } from "./geometry";
import {
  adjustPixels,
  blurPixels,
  blurPlane,
  distanceTo,
  grow,
  refineRegion,
  simplify,
  wandRegion,
  type Pixels,
} from "./pixels";
import { noAdjust, noEffects, withPixels, type Adjust } from "./settings";

type Color = [number, number, number, number];
const WHITE: Color = [255, 255, 255, 255];
const RED: Color = [200, 0, 0, 255];

function picture(width: number, height: number, colorAt: (x: number, y: number) => Color): Pixels {
  const data = new Uint8ClampedArray(width * height * 4);
  for (let at = 0; at < width * height; at++) {
    data.set(colorAt(at % width, Math.floor(at / width)), at * 4);
  }
  return { data, width, height };
}

const colorOf = (pixels: Pixels, x: number, y: number) =>
  Array.from(pixels.data.slice((y * pixels.width + x) * 4, (y * pixels.width + x) * 4 + 4));

describe("colors", () => {
  const adjusted = (color: Color, settings: Partial<Adjust>) => {
    const pixels = picture(1, 1, () => color);
    adjustPixels(pixels, { ...noAdjust, ...settings });
    return colorOf(pixels, 0, 0);
  };

  it("stay the same without settings", () => {
    expect(adjusted([10, 120, 230, 128], {})).toEqual([10, 120, 230, 128]);
  });

  it("change like in other programs", () => {
    expect(adjusted([10, 120, 230, 255], { invert: true })).toEqual([245, 135, 25, 255]);
    expect(adjusted([10, 120, 230, 255], { brightness: 100 })).toEqual([255, 255, 255, 255]);
    expect(adjusted([10, 120, 230, 255], { contrast: -100 })).toEqual([128, 128, 128, 255]);
    expect(adjusted([60, 100, 200, 255], { black: 60, white: 200 })).toEqual([0, 73, 255, 255]);
    const [r, g, b] = adjusted([200, 40, 90, 255], { saturation: -100 });
    expect(r).toBe(g);
    expect(g).toBe(b);
    const overlay = { color: "#ff8000", amount: 1 };
    expect(adjusted([10, 120, 230, 77], { overlay })).toEqual([255, 128, 0, 77]);
    // A third of the circle turns red to green.
    const [red, green] = adjusted([200, 0, 0, 255], { hue: 120 });
    expect(green).toBeGreaterThan(red);
  });
});

describe("blur and outline", () => {
  it("keeps how much there is, and does not mix in the color of empty pixels", () => {
    const plane = new Float32Array(41 * 41);
    plane[20 * 41 + 20] = 255;
    blurPlane(plane, 41, 41, 3);
    expect(plane.reduce((sum, value) => sum + value, 0)).toBeCloseTo(255, 0);
    expect(plane[20 * 41 + 23]).toBeCloseTo(plane[23 * 41 + 20], 5);
    const pixels = picture(9, 15, (x) => (x < 4 ? RED : [0, 255, 0, 0]));
    blurPixels(pixels, 1);
    const [red, green, , alpha] = colorOf(pixels, 4, 7);
    expect([red, green]).toEqual([200, 0]);
    expect(alpha).toBeGreaterThan(20);
    expect(alpha).toBeLessThan(200);
  });

  it("grows round", () => {
    const alpha = new Float32Array(41 * 41);
    alpha[20 * 41 + 20] = 255;
    const grown = grow(alpha, 41, 41, 10);
    for (let y = 0; y < 41; y++) {
      for (let x = 0; x < 41; x++) {
        const distance = Math.hypot(x - 20, y - 20);
        const wanted = Math.min(Math.max(10.5 - distance, 0), 1) * 255;
        expect(grown[y * 41 + x]).toBeCloseTo(wanted, 1);
      }
    }
    expect(grow(new Float32Array(9), 3, 3, 1).every((value) => value === 0)).toBe(true);
  });
});

describe("magic wand", () => {
  // A red ring on white: the white in the middle does not touch that around it.
  const ring = (x: number, y: number, size: number): Color => {
    const distance = Math.hypot(x + 0.5 - size / 2, y + 0.5 - size / 2) / size;
    return distance > 0.15 && distance < 0.35 ? RED : WHITE;
  };
  const wand = { x: 0.01, y: 0.01, tolerance: 10, everywhere: false };

  it("takes what touches the point, or everything", () => {
    const sample = picture(50, 50, (x, y) => ring(x, y, 50));
    const { region } = wandRegion(sample, wand);
    expect(region[0]).toBe(1);
    expect(region[25 * 50 + 25]).toBe(0);
    expect(region[25 * 50 + 12]).toBe(0);
    const all = wandRegion(sample, { ...wand, everywhere: true }).region;
    expect(all[25 * 50 + 25]).toBe(1);
    expect(all[25 * 50 + 12]).toBe(0);
  });

  it("finds the same edge in a larger picture", () => {
    const sample = picture(50, 50, (x, y) => ring(x, y, 50));
    const large = picture(400, 400, (x, y) => ring(x, y, 400));
    const { taken } = refineRegion(large, sample, wandRegion(sample, wand), wand.tolerance);
    let wrong = 0;
    for (let y = 0; y < 400; y++) {
      for (let x = 0; x < 400; x++) {
        const outside = Math.hypot(x + 0.5 - 200, y + 0.5 - 200) / 400 >= 0.35;
        if (taken[y * 400 + x] !== (outside ? 255 : 0)) wrong++;
      }
    }
    expect(wrong).toBe(0);
  });

  it("takes mixed pixels partly and cleans their color", () => {
    // Red, a pixel that is half white, and white.
    const line = picture(12, 5, (x) => (x < 6 ? RED : x === 6 ? [228, 128, 128, 255] : WHITE));
    const found = wandRegion(line, { ...wand, x: 0.95, y: 0.5 });
    const { taken, patch } = refineRegion(line, line, found, wand.tolerance);
    const row = Array.from(taken.slice(24, 36));
    expect(row.slice(0, 6)).toEqual([0, 0, 0, 0, 0, 0]);
    expect(row[6]).toBeGreaterThan(110);
    expect(row[6]).toBeLessThan(145);
    expect(row.slice(7)).toEqual([255, 255, 255, 255, 255]);
    expect(Array.from(patch.slice((24 + 6) * 4, (24 + 7) * 4))).toEqual(RED);
  });
});

describe("lines", () => {
  it("keep their shape with fewer points", () => {
    const points = Array.from({ length: 200 }, (_, at) => [at / 10, Math.sin(at / 30) * 5]).flat();
    const simple = simplify(points, 0.1);
    expect(simple.length).toBeLessThan(points.length / 4);
    for (let at = 0; at < points.length; at += 2) {
      expect(distanceTo(simple, points[at], points[at + 1])).toBeLessThanOrEqual(0.1);
    }
    expect(simplify([1, 2], 1)).toEqual([1, 2]);
    expect(distanceTo([1, 2], 4, 6)).toBe(5);
  });
});

describe("layers with changed pixels", () => {
  const area = { width: 100, height: 100 };
  const box = { x: 40, y: 50, width: 40, height: 20, rotation: 30 };
  const layer: ImageLayer = { ...imageLayer("d", "cat", box), flipX: true };

  it("keep the rest of a picture where it is when they are cropped", () => {
    const place: Place = { layers: [layer], guides: [] };
    const crop = { left: 0.25, top: 0, right: 0, bottom: 0.5 };
    const cropped = cropTo(place, layer.id, crop, area).layers[0] as ImageLayer;
    expect(cropped).toMatchObject({ width: 30, height: 10, crop });
    for (const point of [
      { x: 0.25, y: 0 },
      { x: 1, y: 0.5 },
    ]) {
      const [before, after] = [layer, cropped].map((item) => apply(contentMatrix(item), point));
      expect(after.x).toBeCloseTo(before.x, 1);
      expect(after.y).toBeCloseTo(before.y, 1);
    }
    const back = cropTo(
      { ...place, layers: [cropped] },
      layer.id,
      { ...crop, left: 0, bottom: 0 },
      area,
    );
    expect(back.layers[0]).toMatchObject({ width: 40, height: 20 });
    expect(back.layers[0]).not.toHaveProperty("crop");
  });

  it("turn points of the place into parts of the layer", () => {
    const corner = applyInverse(contentMatrix({ ...layer, rotation: 0 }), { x: 60, y: 40 });
    // It is mirrored, so its left side is on the right.
    expect(corner.x).toBeCloseTo(0);
    expect(corner.y).toBeCloseTo(0);
  });

  it("are plain again without settings", () => {
    const plain = { ...layer, flipX: false, rotation: 0 };
    const sizeOf = () => ({ width: 400, height: 200 });
    const isPlain = (item: ImageLayer) => !!plainImage({ layers: [item], guides: [] }, sizeOf);
    expect(isPlain(plain)).toBe(true);
    const changed = withPixels(plain, { adjust: { ...noAdjust, invert: true } });
    expect(isPlain(changed)).toBe(false);
    expect(isPlain({ ...plain, clip: true })).toBe(false);
    const again = withPixels(changed, { adjust: noAdjust, effects: noEffects, mask: [] });
    expect(again).toEqual(plain);
    expect(isPlain(again)).toBe(true);
  });

  it("are hidden with the layer that they are clipped to", () => {
    const paint = paintLayer({ width: 1, height: 1, strokes: [] }, "paint", box);
    const clipped = { ...paint, clip: true };
    const base = { ...layer, id: "base" };
    const next = { ...layer, id: "next" };
    expect(withClips([base, clipped, next])).toEqual([
      { base, clips: [clipped] },
      { base: next, clips: [] },
    ]);
    expect(visibleArt([{ ...base, hidden: true }, clipped, next])).toEqual([next]);
    // Nothing is below it.
    expect(withClips([clipped, next]).map((item) => item.base)).toEqual([clipped, next]);
  });
});
