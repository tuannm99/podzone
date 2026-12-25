import { describe, expect, it } from "vitest";
import { bend, fabricOf } from "./bend";
import type { Pixels } from "./pixels";

const RED = [255, 0, 0, 255];
const CLEAR = [0, 0, 0, 0];
const row = (...pixels: number[][]): Pixels => ({
  width: pixels.length,
  height: 1,
  data: new Uint8ClampedArray(pixels.flat()),
});
const pixelsOf = (data: Uint8ClampedArray) =>
  Array.from({ length: data.length / 4 }, (_, index) => [...data.slice(index * 4, index * 4 + 4)]);
const WHITE = (width: number, height = 1): Pixels => ({
  width,
  height,
  data: new Uint8ClampedArray(width * height * 4).fill(255),
});
const map = (...reds: number[]) => row(...reds.map((red) => [red, 128, 128, 255]));

const print = (
  design: Pixels,
  map: Pixels,
  reach: number,
  shading = WHITE(map.width, map.height),
) => bend(design, fabricOf(map, shading, WHITE(map.width, map.height)), reach);

describe("bend", () => {
  it("leaves the design alone where the map is neutral", () => {
    const design = row(CLEAR, RED, [10, 20, 30, 128]);
    expect(print(design, map(128, 128, 128), 2)).toEqual(design.data);
  });

  it("takes the color from where the map points", () => {
    const design = row(CLEAR, CLEAR, RED, CLEAR);
    const moved = print(design, map(255, 255, 255, 255), 2);
    expect(pixelsOf(moved)).toEqual([RED, CLEAR, CLEAR, CLEAR]);
    const back = print(design, map(1, 1, 1, 1), 1);
    expect(pixelsOf(back)).toEqual([CLEAR, CLEAR, CLEAR, RED]);
  });

  it("moves up and down with green", () => {
    const design = { width: 1, height: 2, data: new Uint8ClampedArray([...CLEAR, ...RED]) };
    const down = [128, 255, 128, 255];
    const shifts = { ...design, data: new Uint8ClampedArray([...down, ...down]) };
    expect(pixelsOf(print(design, shifts, 1))).toEqual([RED, CLEAR]);
  });

  it("keeps the color of soft edges", () => {
    const [edge] = pixelsOf(print(row(CLEAR, RED), map(255, 128), 0.5));
    expect(edge).toEqual([255, 0, 0, 128]);
  });

  it("darkens the color in a shadow, but not how much it covers", () => {
    const design = row([200, 100, 50, 128]);
    const shadow = row([51, 51, 51, 255]);
    const [pixel] = pixelsOf(print(design, map(128), 1, shadow));
    expect(pixel).toEqual([40, 20, 10, 128]);
  });

  it("prints only where the mask is", () => {
    const mask = row(CLEAR, [0, 0, 0, 51], [0, 0, 0, 255]);
    const fabric = fabricOf(map(128, 128, 128), WHITE(3), mask);
    const pixels = pixelsOf(bend(row(RED, RED, RED), fabric, 1));
    expect(pixels).toEqual([CLEAR, [255, 0, 0, 51], RED]);
  });
});
