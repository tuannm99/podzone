import { describe, expect, it } from "vitest";
import {
  addView,
  cornersFor,
  hideSide,
  isUsable,
  removeSide,
  removeView,
  renameColor,
  showSide,
  slug,
  type Content,
} from "./product";

const start: Content = {
  colors: [
    { name: "White", hex: "#ffffff" },
    { name: "Black", hex: "#111111" },
  ],
  sides: [
    { name: "front", widthMm: 300, heightMm: 400, view: "" },
    { name: "back", widthMm: 300, heightMm: 400, view: "", overlaps: ["front"] },
  ],
  views: [],
};
const photo = { file: "a", shading: "s", displacement: "d" };

describe("a blank product", () => {
  it("makes names that designs can use", () => {
    expect(slug(" Tay áo Trái đẹp! ")).toBe("tay-ao-trai-dep");
    expect(slug("???")).toBe("");
  });

  it("puts the first place on the first photo, with its shape", () => {
    const one = addView(start, "IMG 01.jpg", photo);
    expect(one.views[0]).toMatchObject({ name: "img-01-jpg", base: "a", shading: "s" });
    expect(one.views[0]?.surfaces[0]).toMatchObject({ side: "front", displacement: "d" });
    expect(one.sides[0]?.view).toBe("img-01-jpg");
    const corners = cornersFor(start.sides[0]!);
    expect((corners[1].x - corners[0].x) / (corners[3].y - corners[0].y)).toBeCloseTo(0.75);
    expect(addView(one, "IMG 01.jpg", photo).views[1]?.name).toBe("img-01-jpg-2");
  });

  it("knows corners that make no place", () => {
    const [a, b, c, d] = cornersFor(start.sides[0]!);
    expect(isUsable([a, b, c, d])).toBe(true);
    expect(isUsable([b, a, c, d])).toBe(false);
    expect(isUsable([a, b, { x: 900, y: 700 }, d])).toBe(false);
  });

  it("finds another main photo when one goes", () => {
    let now = addView(start, "one", photo);
    now = showSide(addView(now, "two", photo), "two", "front");
    expect(removeView(now, "one").sides[0]?.view).toBe("two");
    expect(hideSide(now, "one", "front").sides[0]?.view).toBe("two");
    expect(removeView(removeView(now, "one"), "two").sides[0]?.view).toBe("");
  });

  it("leaves nothing behind of a place that goes", () => {
    const now = removeSide(addView(start, "one", photo), "front");
    expect(now.views[0]?.surfaces).toEqual([]);
    expect(now.sides).toEqual([
      { name: "back", widthMm: 300, heightMm: 400, view: "", overlaps: [] },
    ]);
  });

  it("keeps the photo of a color with a new name", () => {
    const now = addView(start, "one", photo);
    now.views[0]!.bases = { Black: "b" };
    expect(renameColor(now, 1, "Ink").views[0]?.bases).toEqual({ Ink: "b" });
    expect(renameColor(now, 0, "Snow").views[0]?.bases).toEqual({ Black: "b" });
  });
});
