import { expect, it } from "vitest";
import { shapeLayer, type Art } from "./document";
import { stillParts } from "./draw";

const box = { x: 0, y: 0, width: 1, height: 1, rotation: 0 };
const shape = { kind: "rectangle", color: "#000000" } as const;
const make = (clip = false): Art => ({ ...shapeLayer(shape as never, "Shape", box), clip }) as Art;

it("finds the layers that change between two drawings", () => {
  const [a, b, c, d] = [make(), make(), make(), make()];
  expect(stillParts([a, b, c, d], [a, b, c, d])).toBeUndefined();
  expect(stillParts([a, b, c, d], [a, { ...b }, c, d])).toEqual({ from: 1, to: 2 });
  expect(stillParts([a, b], [a, b, c])).toEqual({ from: 2, to: 3 });
  expect(stillParts([a, b, c], [a, c])).toBeUndefined();
});

it("keeps clipped layers with the one below them", () => {
  const [a, b, clipped, d] = [make(), make(), make(true), make()];
  expect(stillParts([a, b, clipped, d], [a, b, { ...clipped }, d])).toEqual({ from: 1, to: 3 });
  expect(stillParts([a, b, clipped, d], [a, { ...b }, clipped, d])).toEqual({ from: 1, to: 3 });
});
