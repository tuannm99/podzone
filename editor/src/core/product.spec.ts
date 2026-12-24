import { describe, expect, it } from "vitest";
import { partOf } from "./product";

describe("The part of the photo that a print can touch", () => {
  const corners = [
    { x: 100, y: 50 },
    { x: 300, y: 60 },
    { x: 290, y: 360 },
    { x: 90, y: 350 },
  ];
  const size = { width: 1000, height: 800 };

  it("goes around the place, the folds and one more pixel", () => {
    expect(partOf(corners, size, { scale: 1, x: 0, y: 0 }, 5)).toEqual({
      x: 84,
      y: 44,
      width: 306 - 84,
      height: 366 - 44,
    });
  });

  it("moves with the camera", () => {
    const part = partOf(corners, size, { scale: 0.5, x: 10, y: 20 }, 0);
    expect(part).toEqual({ x: 54, y: 44, width: 161 - 54, height: 201 - 44 });
  });

  it("ends at the edge of the canvas", () => {
    const near = partOf(corners, size, { scale: 10, x: -1500, y: -1000 }, 5);
    expect(near).toEqual({ x: 0, y: 0, width: 1000, height: 800 });
    const away = partOf(corners, size, { scale: 1, x: 5000, y: 0 }, 5);
    expect(away.width).toBe(0);
    expect(partOf(corners, size, { scale: 1, x: -5000, y: 0 }, 5).width).toBe(0);
  });
});
