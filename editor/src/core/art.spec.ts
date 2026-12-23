import { describe, expect, it } from "vitest";
import { FONTS, newShape, newText, shapePath, withFont } from "./art";
import { scaleBy, setArt } from "./commands";
import { shapeLayer, textLayer, type Place } from "./document";
import { layoutText, lettersOf, type Measure } from "./text";

// Letters are 0.5 wide.
const measure: Measure = (text) => ({
  width: lettersOf(text).length * 0.5,
  ascent: 0.8,
  descent: 0.2,
});
const box = { x: 50, y: 50, width: 40, height: 20, rotation: 0 };

describe("text", () => {
  it("keeps Vietnamese letters whole, however they are written", () => {
    const word = "Tiếng Việt".normalize("NFD");
    expect(word.length).toBeGreaterThan(10);
    expect(lettersOf(word)).toHaveLength(10);
    const { glyphs } = layoutText({ ...newText("#000000"), content: word, arc: 90 }, measure);
    expect(glyphs.map(({ text }) => text).join("")).toBe("Tiếng Việt".normalize("NFC"));
  });

  it("places lines below each other", () => {
    const text = { ...newText("#000000"), content: "ab\nabcd", align: "right" as const };
    const { width, height, glyphs } = layoutText(text, measure);
    expect(width).toBe(2);
    expect(height).toBeCloseTo(2.4);
    // A line is one piece, so that the browser joins the letters of scripts.
    expect(glyphs.map(({ text, x }) => [text, x])).toEqual([
      ["ab", 0],
      ["abcd", -1],
    ]);
    expect(glyphs[1].y - glyphs[0].y).toBeCloseTo(1.2);
  });

  it("puts space only between letters", () => {
    const text = { ...newText("#000000"), content: "abc", letterSpacing: 0.2 };
    expect(layoutText(text, measure).width).toBeCloseTo(1.9);
  });

  it("bends lines up and down", () => {
    const at = (arc: number) =>
      layoutText({ ...newText("#000000"), content: "abcde", arc }, measure).glyphs;
    const [up, down] = [at(120), at(-120)];
    // The middle is the highest letter, or the lowest one.
    expect(up[2].y).toBeLessThan(up[0].y);
    expect(down[2].y).toBeGreaterThan(down[0].y);
    // The letters stay in order and turn with the circle.
    expect(up[0].x).toBeLessThan(up[4].x);
    expect(down[0].x).toBeLessThan(down[4].x);
    expect(up[0].angle).toBeCloseTo(-up[4].angle);
    expect(up[0].angle).toBeLessThan(0);
    expect(down[0].angle).toBeGreaterThan(0);
  });

  it("fits all letters in the box", () => {
    for (const arc of [-350, -90, 0, 45, 350]) {
      const text = { ...newText("#000000"), content: "one\nsecond line", arc };
      const { width, height, glyphs } = layoutText(text, measure);
      for (const glyph of glyphs) {
        const [cos, sin] = [Math.cos(glyph.angle), Math.sin(glyph.angle)];
        for (const [along, up] of [
          [-glyph.width / 2, -0.8],
          [glyph.width / 2, 0.2],
        ]) {
          const x = glyph.x + glyph.width / 2 + along * cos - up * sin;
          const y = glyph.y + along * sin + up * cos;
          expect(Math.abs(x)).toBeLessThanOrEqual(width / 2 + 1e-9);
          expect(Math.abs(y)).toBeLessThanOrEqual(height / 2 + 1e-9);
        }
      }
    }
  });

  it("takes a weight that the next font has", () => {
    const text = { ...newText("#000000"), weight: 900, italic: true };
    expect(withFont(text, "oswald")).toMatchObject({ font: "oswald", weight: 700, italic: false });
    expect(withFont(text, "lora")).toMatchObject({ weight: 700, italic: true });
    expect(new Set(FONTS.map(({ id }) => id)).size).toBe(FONTS.length);
  });
});

describe("shapes", () => {
  it("touch the edges of their box", () => {
    for (const kind of ["polygon", "star"] as const) {
      const points: [number, number][] = [];
      const context = {
        beginPath: () => undefined,
        closePath: () => undefined,
        lineTo: (x: number, y: number) => points.push([x, y]),
      } as unknown as CanvasRenderingContext2D;
      shapePath(context, { ...newShape(kind, "#000000"), points: 5 }, 40, 20);
      expect(points).toHaveLength(kind === "star" ? 10 : 5);
      expect(Math.max(...points.map(([x]) => x))).toBeCloseTo(20);
      expect(Math.min(...points.map(([x]) => x))).toBeCloseTo(-20);
      expect(Math.max(...points.map(([, y]) => y))).toBeCloseTo(10);
      expect(Math.min(...points.map(([, y]) => y))).toBeCloseTo(-10);
    }
  });
});

describe("commands", () => {
  it("treat text and shapes like pictures", () => {
    const text = textLayer(newText("#000000"), "text", box);
    const shape = shapeLayer(newShape("star", "#ff0000"), "star", box);
    const place: Place = { layers: [text, shape], guides: [] };
    const area = { width: 100, height: 100 };
    const scaled = scaleBy(place, [text.id, shape.id], { x: 50, y: 50 }, 2, area);
    expect(scaled.layers.map((layer) => "width" in layer && layer.width)).toEqual([80, 80]);
    const change = setArt(place, text.id, (layer) => ({ ...layer, name: "other" }), area);
    expect(change.layers.map(({ name }) => name)).toEqual(["other", "star"]);
  });
});
