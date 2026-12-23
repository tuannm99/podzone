import { describe, expect, it } from "vitest";
import { newShape } from "./art";
import { shapeLayer, type ShapeLayer } from "./document";
import {
  boundsOfNodes,
  corner,
  flatten,
  isSmooth,
  moveNode,
  nodesInPlace,
  pulled,
  splitAt,
  toggleNode,
  withNodes,
  type Node,
} from "./path";

const area = { x: 150, y: 200, width: 300, height: 400, rotation: 0 };
const blank = (): ShapeLayer => shapeLayer(newShape("path", "#000000"), "Path", area);
const near = (a: Node[], b: Node[]) =>
  a.forEach((node, index) => {
    for (const part of ["at", "before", "after"] as const) {
      expect(node[part].x).toBeCloseTo(b[index][part].x, 2);
      expect(node[part].y).toBeCloseTo(b[index][part].y, 2);
    }
  });

describe("Paths of the pen", () => {
  const wave = [
    corner({ x: 50, y: 60 }),
    pulled({ x: 100, y: 90 }, { x: 130, y: 60 }),
    corner({ x: 160, y: 80 }),
  ];

  it("fit into their box with the whole line", () => {
    const base = blank();
    base.shape.border = { width: 4, color: "#000000" };
    const layer = withNodes(base, wave, false);
    const bounds = boundsOfNodes(wave, false);
    expect(layer.width).toBeCloseTo(bounds.right - bounds.left + 4);
    expect(layer.height).toBeCloseTo(bounds.bottom - bounds.top + 4);
    near(nodesInPlace(layer), wave);
  });

  it("stay where they are when a turned one gets another point", () => {
    const turned = { ...withNodes(blank(), wave, true), rotation: 40, flipX: true };
    const nodes = nodesInPlace(turned);
    nodes[2] = corner({ x: 180, y: 140 });
    near(nodesInPlace(withNodes(turned, nodes, true)), nodes);
  });

  it("can be a straight line without a height", () => {
    const line = [corner({ x: 10, y: 20 }), corner({ x: 60, y: 20 })];
    const base = blank();
    base.shape.border = { width: 0.5, color: "#000000" };
    const layer = withNodes(base, line, false);
    expect(layer.height).toBe(1);
    near(nodesInPlace(layer), line);
  });

  it("keep handles opposite until they are moved alone", () => {
    const node = pulled({ x: 0, y: 0 }, { x: 10, y: 0 });
    const turned = moveNode(node, "after", { x: 0, y: 20 }, false);
    expect(turned.before.y).toBeCloseTo(-10);
    expect(isSmooth(turned)).toBe(true);
    expect(isSmooth(moveNode(node, "after", { x: 0, y: 20 }, true))).toBe(false);
    expect(isSmooth(toggleNode([node, corner({ x: 9, y: 9 })], 0, false))).toBe(false);
    expect(
      isSmooth(
        toggleNode(
          wave.map(({ at }) => corner(at)),
          1,
          false,
        ),
      ),
    ).toBe(true);
  });

  it("look the same after a point was added", () => {
    const more = splitAt(wave, false, { x: 72, y: 62 }, 20)!;
    expect(more).toHaveLength(4);
    const [before, after] = [wave, more].map((nodes) => boundsOfNodes(nodes, false));
    expect(after.top).toBeCloseTo(before.top);
    expect(after.bottom).toBeCloseTo(before.bottom);
    expect(splitAt(wave, false, { x: 0, y: 300 }, 5)).toBeUndefined();
  });

  it("become points for a mask", () => {
    const square = [corner({ x: 0, y: 0 }), corner({ x: 9, y: 0 }), corner({ x: 9, y: 9 })];
    expect(flatten(square, true)).toEqual([0, 0, 9, 0, 9, 9, 0, 0]);
    expect(flatten(wave, false).length).toBeGreaterThan(60);
  });
});
