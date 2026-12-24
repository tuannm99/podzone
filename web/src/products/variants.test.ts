import { expect, test } from "vitest";
import { newVariants, plainSku } from "./variants";

test("only new pairs, each with a SKU of its own", () => {
  const existing = [
    { color: "black", size: "m", sku: "TEE-BLACK-M" },
    { color: "Old", size: "", sku: "TEE-RED-M" },
  ];
  expect(newVariants("tee", ["Black", "Red"], ["M", "L"], existing)).toEqual([
    { color: "Black", size: "L", sku: "TEE-BLACK-L" },
    { color: "Red", size: "M", sku: "TEE-RED-M-2" },
    { color: "Red", size: "L", sku: "TEE-RED-L" },
  ]);
});

test("only colors, only sizes, or nothing", () => {
  expect(newVariants("Mug", ["White", "white"], [], []).map((one) => one.sku)).toEqual([
    "MUG-WHITE",
  ]);
  expect(newVariants("", [], ["11 oz"], []).map((one) => one.sku)).toEqual(["11-OZ"]);
  expect(newVariants("Mug", [], [], [])).toEqual([]);
});

test("a SKU has no accents, and is not too long", () => {
  expect(plainSku(" Áo thun Đỏ! ")).toBe("AO-THUN-DO");
  const long = newVariants("X".repeat(80), ["黒", "白"], [], []);
  expect(long.map((one) => one.sku)).toEqual(["X".repeat(64), `${"X".repeat(62)}-2`]);
});
