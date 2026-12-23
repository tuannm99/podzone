import { describe, expect, it } from "vitest";
import {
  align,
  change,
  copies,
  distribute,
  drop,
  duplicate,
  flip,
  group,
  moveBy,
  remove,
  reorder,
  scaleBy,
  turnBy,
  ungroup,
} from "./commands";
import {
  allLayers,
  emptyDocument,
  findLayer,
  imageLayer,
  isLocked,
  plainImage,
  selectedRoots,
  tooLarge,
  visibleArt,
  withPlace,
  type Box,
  type ImageLayer,
  type Layer,
  type Place,
} from "./document";
import {
  contains,
  corners,
  coverage,
  dpiOf,
  fitBox,
  normalDegrees,
  pointOf,
  resizeBox,
  tidy,
  turnTowards,
} from "./geometry";
import { current, go, push, startHistory } from "./history";
import { encodePng, type Strip } from "./png";
import { printSize } from "./print";
import { snap, targetsOf } from "./snapping";

const AREA = { width: 300, height: 400 };

function layer(id: string, box: Partial<Box> = {}): ImageLayer {
  const whole = { x: 150, y: 200, width: 100, height: 50, rotation: 0, ...box };
  return { ...imageLayer("d-" + id, id, whole), id };
}
const placeWith = (...layers: Layer[]): Place => ({ layers, guides: [] });
const image = (place: Place, id: string) => findLayer(place.layers, id) as ImageLayer;
const order = (place: Place): string =>
  place.layers
    .map((l) => (l.type === "group" ? `(${order({ layers: l.layers, guides: [] })})` : l.id))
    .join(" ");

function grouped(place: Place, ...ids: string[]) {
  const made = group(place, ids)!;
  return { place: change(made.place, [made.id], { name: "g" }), id: made.id };
}

describe("layers", () => {
  const abc = placeWith(layer("a"), layer("b"), layer("c"));

  it("groups in the place of the topmost layer, and takes groups apart", () => {
    const { place, id } = grouped(abc, "c", "a");
    expect(order(place)).toBe("b (a c)");
    expect(selectedRoots(place.layers, ["a", id]).map((l) => l.id)).toEqual([id]);
    const apart = ungroup(place, [id]);
    expect(order(apart.place)).toBe("b a c");
    expect(apart.ids).toEqual(["a", "c"]);
    expect(order(abc)).toBe("a b c");
  });

  it("changes the order one step at a time or to an end", () => {
    expect(order(reorder(abc, ["a"], 1))).toBe("b a c");
    expect(order(reorder(abc, ["a", "b"], 1))).toBe("c a b");
    expect(order(reorder(abc, ["b", "c"], 1))).toBe("a b c");
    expect(order(reorder(abc, ["b", "c"], -1))).toBe("b c a");
    expect(order(reorder(abc, ["a"], "front"))).toBe("b c a");
    expect(order(reorder(abc, ["c"], "back"))).toBe("c a b");
  });

  it("drops a layer below another, into a group, or on top", () => {
    const { place, id } = grouped(abc, "a", "b");
    expect(order(drop(place, "c", { below: "b" }))).toBe("(a c b)");
    expect(order(drop(place, "c", { into: id }))).toBe("(a b c)");
    expect(order(drop(place, "a", "top"))).toBe("(b) c a");
    expect(drop(place, id, { below: "b" })).toBe(place);
    expect(drop(place, id, { into: id })).toBe(place);
  });

  it("duplicates with new ids directly above", () => {
    const { place, id } = grouped(abc, "a", "b");
    const twice = duplicate(place, [id]);
    expect(twice.place.layers).toHaveLength(3);
    const ids = allLayers(twice.place.layers).map((l) => l.id);
    expect(new Set(ids).size).toBe(ids.length);
    expect(twice.place.layers[1].id).toBe(twice.ids[0]);
  });

  it("removes layers inside groups", () => {
    const { place } = grouped(abc, "a", "b");
    expect(order(remove(place, ["a"]))).toBe("(b) c");
  });

  it("knows what is locked and what is visible", () => {
    const { place, id } = grouped(abc, "a", "b");
    const locked = change(place, ["a"], { locked: true });
    expect(isLocked(locked.layers, id)).toBe(true);
    expect(isLocked(locked.layers, "b")).toBe(false);
    expect(isLocked(change(place, [id], { locked: true }).layers, "b")).toBe(true);
    const hidden = change(place, [id], { hidden: true });
    expect(visibleArt(hidden.layers).map((l) => l.id)).toEqual(["c"]);
  });

  it("finds documents that the server refuses", () => {
    const many = placeWith(...Array.from({ length: 101 }, (_, i) => layer(String(i))));
    expect(tooLarge(withPlace(emptyDocument, "front", many))).toContain("100");
    let deep = placeWith(layer("x"));
    for (let level = 0; level < 5; level++) deep = group(deep, [deep.layers[0].id])!.place;
    expect(tooLarge(withPlace(emptyDocument, "front", deep))).toContain("nested");
    expect(tooLarge(withPlace(emptyDocument, "front", abc))).toBe("");
  });

  it("knows a picture that is printed from its original file", () => {
    const size = () => ({ width: 1000, height: 500 });
    const one = placeWith(layer("a"));
    expect(plainImage(one, size)?.id).toBe("a");
    expect(plainImage(change(abc, ["a", "c"], { hidden: true }), size)?.id).toBe("b");
    expect(plainImage(abc, size)).toBeUndefined();
    expect(plainImage(change(one, ["a"], { opacity: 0.5 }), size)).toBeUndefined();
    expect(plainImage(change(one, ["a"], { blend: "multiply" }), size)).toBeUndefined();
    expect(plainImage(flip(one, ["a"], "x", AREA), size)).toBeUndefined();
    expect(plainImage(placeWith(layer("a", { height: 60 })), size)).toBeUndefined();
  });
});

describe("transforms", () => {
  it("moves, scales and turns a group as a whole", () => {
    const { place, id } = grouped(
      placeWith(layer("a", { x: 100, y: 100 }), layer("b", { x: 200, y: 100 })),
      "a",
      "b",
    );
    expect(image(moveBy(place, [id], { x: 5, y: -5 }, AREA), "b")).toMatchObject({ x: 205, y: 95 });
    const scaled = scaleBy(place, [id], { x: 100, y: 100 }, 0.5, AREA);
    expect(image(scaled, "b")).toMatchObject({ x: 150, y: 100, width: 50, height: 25 });
    const turned = turnBy(place, [id], { x: 150, y: 100 }, 90, AREA);
    expect(image(turned, "a")).toMatchObject({ x: 150, y: 50, rotation: 90 });
    expect(image(turned, "b")).toMatchObject({ x: 150, y: 150, rotation: 90 });
  });

  it("mirrors the selection, and twice is nothing", () => {
    const place = placeWith(layer("a", { x: 100, rotation: 30 }), layer("b", { x: 200 }));
    const once = flip(place, ["a", "b"], "x", AREA);
    expect(image(once, "a")).toMatchObject({ rotation: -30, flipX: true });
    expect(image(once, "a").x).toBeGreaterThan(image(once, "b").x);
    const twice = flip(once, ["a", "b"], "x", AREA);
    expect(image(twice, "a").x).toBeCloseTo(100, 1);
    expect(image(twice, "a")).toMatchObject({ rotation: 30, flipX: false });
  });

  it("aligns one layer with the print area and several with each other", () => {
    const place = placeWith(layer("a", { x: 100 }), layer("b", { x: 180, width: 40 }));
    expect(image(align(place, ["a"], "left", AREA), "a").x).toBe(50);
    expect(image(align(place, ["a"], "bottom", AREA), "a").y).toBe(375);
    const both = align(place, ["a", "b"], "right", AREA);
    expect([image(both, "a").x, image(both, "b").x]).toEqual([150, 180]);
  });

  it("distributes with equal gaps", () => {
    const at = (id: string, x: number, width: number) => layer(id, { x, width });
    const place = placeWith(at("c", 250, 100), at("a", 20, 20), at("b", 60, 40));
    const even = distribute(place, ["a", "b", "c"], "x", AREA);
    expect(image(even, "a").x).toBe(20);
    expect(image(even, "c").x).toBe(250);
    // 30 to 200 has room for 40 and two gaps of 65.
    expect(image(even, "b").x).toBe(115);
  });

  it("copies to another place around its center", () => {
    const small = { width: 100, height: 100 };
    const [copy] = copies(placeWith(layer("a", { x: 160, y: 200 })), ["a"], AREA, small);
    expect(copy).toMatchObject({ x: 60, y: 50, width: 100 });
    expect(copy.id).not.toBe("a");
  });

  it("keeps numbers that the server accepts", () => {
    const wide = { x: 5000, y: 0, width: 2400, height: 1200, rotation: 540 };
    expect(tidy(wide, AREA)).toEqual({ x: 600, y: 0, width: 1200, height: 600, rotation: 180 });
    const tiny = { x: 0, y: 0, width: 0.5, height: 0.25, rotation: 0 };
    expect(tidy(tiny, AREA)).toMatchObject({ width: 2, height: 1 });
  });
});

describe("geometry", () => {
  const box = { x: 100, y: 100, width: 100, height: 50, rotation: 0 };
  const plain = { free: false, centered: false };

  it("resizes from a corner in proportion, and freely on request", () => {
    const pointer = { x: 250, y: 175 };
    const scaled = resizeBox(box, { x: 1, y: 1 }, pointer, plain);
    expect(scaled).toMatchObject({ width: 200, height: 100, x: 150, y: 125 });
    const free = resizeBox(box, { x: 1, y: 1 }, { x: 250, y: 95 }, { ...plain, free: true });
    expect(free).toMatchObject({ width: 200, height: 20 });
    const centered = resizeBox(box, { x: 1, y: 0 }, { x: 200, y: 0 }, { ...plain, centered: true });
    expect(centered).toMatchObject({ width: 200, height: 50, x: 100 });
  });

  it("keeps the opposite corner of a turned box", () => {
    const turned = { ...box, rotation: 37 };
    const before = pointOf(turned, 1, 1);
    const after = resizeBox(turned, { x: -1, y: -1 }, { x: 0, y: 10 }, plain);
    expect(pointOf(after, 1, 1).x).toBeCloseTo(before.x, 6);
    expect(pointOf(after, 1, 1).y).toBeCloseTo(before.y, 6);
    const crossed = resizeBox(turned, { x: -1, y: 0 }, { x: 500, y: 500 }, plain);
    expect(crossed.width).toBe(1);
  });

  it("knows what is inside", () => {
    const turned = { ...box, rotation: 90 };
    expect(contains(turned, { x: 100, y: 145 })).toBe(true);
    expect(contains(turned, { x: 145, y: 100 })).toBe(false);
    expect(corners(turned)[0].x).toBeCloseTo(125);
    expect(coverage({ ...box, x: -51 }, AREA)).toBe("outside");
    expect(coverage({ ...box, x: 40 }, AREA)).toBe("cut");
    expect(coverage(box, AREA)).toBe("inside");
  });

  it("fits, measures and turns", () => {
    expect(fitBox({ width: 100, height: 100 }, AREA)).toMatchObject({ width: 300, height: 300 });
    expect(fitBox({ width: 100, height: 400 }, AREA)).toMatchObject({ width: 100, height: 400 });
    expect(dpiOf({ width: 25.4, height: 50.8 }, { width: 300, height: 300 })).toBeCloseTo(150);
    expect(normalDegrees(-180)).toBe(180);
    expect(turnTowards({ x: 0, y: 0 }, { x: 10, y: 0.1 })).toBe(90);
    expect(printSize({ width: 304.8, height: 406.4 })).toEqual({ width: 3600, height: 4800 });
  });
});

describe("snapping", () => {
  const place = { ...placeWith(layer("a", { x: 60 })), guides: [{ axis: "x" as const, at: 222 }] };
  const targets = targetsOf(place, AREA, new Set(["moving"]));
  const at = (left: number, top: number) => ({ left, top, right: left + 30, bottom: top + 30 });

  it("takes the nearest edge, center or guide", () => {
    expect(snap(at(223, 300), targets, 2, false)).toEqual({
      by: { x: -1, y: 0 },
      lines: [{ axis: "x", at: 222 }],
    });
    expect(snap(at(136, 1), targets, 2, false).by).toEqual({ x: -1, y: -1 });
    expect(snap(at(250, 300), targets, 2, false).lines).toEqual([]);
  });

  it("uses the grid when nothing else is near", () => {
    expect(snap(at(251, 300), targets, 2, true).by).toEqual({ x: -1, y: 0 });
  });
});

describe("history", () => {
  it("undoes, redoes and forgets what was undone", () => {
    let history = startHistory("Open", 0);
    history = push(history, "Move", 1);
    history = push(history, "Move", 2);
    expect(current(go(history, history.at - 1))).toBe(1);
    expect(go(history, 3)).toBe(history);
    history = push(go(history, 1), "Flip", 5);
    expect(history.steps.map((step) => step.value)).toEqual([0, 1, 5]);
  });

  it("joins steps of one movement, but never the first", () => {
    let history = push(startHistory("Move", 0), "Move", 1, true);
    history = push(history, "Move", 2, true);
    history = push(history, "Turn", 3, true);
    expect(history.steps.map((step) => step.value)).toEqual([0, 2, 3]);
  });
});

describe("PNG", () => {
  // Undoes the filter, so that this does not repeat the code under test.
  function unfilter(bytes: Uint8Array, width: number, height: number) {
    const out = new Uint8Array(width * height * 4);
    const line = width * 4;
    const get = (x: number, y: number) => (x < 0 || y < 0 ? 0 : out[y * line + x]);
    for (let y = 0; y < height; y++) {
      expect(bytes[y * (line + 1)]).toBe(4);
      for (let x = 0; x < line; x++) {
        const [a, b, c] = [get(x - 4, y), get(x, y - 1), get(x - 4, y - 1)];
        const p = a + b - c;
        const [pa, pb, pc] = [Math.abs(p - a), Math.abs(p - b), Math.abs(p - c)];
        const guess = pa <= pb && pa <= pc ? a : pb <= pc ? b : c;
        out[y * line + x] = bytes[y * (line + 1) + 1 + x] + guess;
      }
    }
    return out;
  }

  it("contains the pixels of all strips", async () => {
    const [width, height] = [7, 5];
    const pixels = Uint8ClampedArray.from({ length: width * height * 4 }, (_, i) => (i * 61) % 256);
    const strip = (from: number, to: number): Strip => ({
      width,
      height: to - from,
      data: pixels.slice(from * width * 4, to * width * 4),
    });
    const file = await encodePng(width, height, 300, [strip(0, 2), strip(2, 5)]);
    const bytes = new Uint8Array(await file.arrayBuffer());
    const view = new DataView(bytes.buffer);
    const chunks: Record<string, Uint8Array<ArrayBuffer>> = {};
    for (let at = 8; at < bytes.length; at += 12 + view.getUint32(at)) {
      const kind = String.fromCharCode(...bytes.subarray(at + 4, at + 8));
      const body = bytes.slice(at + 8, at + 8 + view.getUint32(at));
      chunks[kind] = Uint8Array.of(...(chunks[kind] ?? []), ...body);
    }
    expect(Object.keys(chunks)).toEqual(["IHDR", "sRGB", "pHYs", "IDAT", "IEND"]);
    expect([...chunks["IHDR"]]).toEqual([0, 0, 0, 7, 0, 0, 0, 5, 8, 6, 0, 0, 0]);
    // The checksum of an empty IEND is the same in every PNG.
    expect([...bytes.slice(-4)]).toEqual([0xae, 0x42, 0x60, 0x82]);
    const inflated = new DecompressionStream("deflate");
    const writer = inflated.writable.getWriter();
    void writer.write(chunks["IDAT"]).then(() => writer.close());
    const raw = new Uint8Array(await new Response(inflated.readable).arrayBuffer());
    expect([...unfilter(raw, width, height)]).toEqual([...pixels]);
  });
});
