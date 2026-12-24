import { expect, test } from "vitest";
import { readTitles, variantsFor } from "./similar";

const pattern = [
  { color: "White", size: "M", baseCost: 5, retailPrice: 20 },
  { color: "White", size: "L", baseCost: null, retailPrice: 22 },
];

test("one title in each line", () => {
  expect(readTitles("Cat Tee\n\n  Dog Tee \r\nCat Tee\n")).toEqual(["Cat Tee", "Dog Tee"]);
});

test("the same colors, sizes and prices with SKUs of their own", async () => {
  expect(await variantsFor("Áo Mèo", pattern, [], async () => [])).toEqual([
    { ...pattern[0], sku: "AO-MEO-WHITE-M" },
    { ...pattern[1], sku: "AO-MEO-WHITE-L" },
  ]);
});

test("a SKU that another product has gets a number", async () => {
  const there = new Set(["CAT-WHITE-M", "CAT-WHITE-M-2"]);
  const made = await variantsFor("Cat", pattern, [], async (skus) =>
    skus.filter((sku) => there.has(sku)),
  );
  expect(made.map((one) => one.sku)).toEqual(["CAT-WHITE-M-3", "CAT-WHITE-L"]);
});

test("a second try only adds what is missing", async () => {
  const existing = [{ sku: "CAT-WHITE-M", color: "White", size: "M" }];
  const made = await variantsFor("Cat", pattern, existing, async () => []);
  expect(made.map((one) => one.sku)).toEqual(["CAT-WHITE-L"]);
});

test("a product without a color and a size", async () => {
  const plain = [{ color: "", size: "", baseCost: 4, retailPrice: 18 }];
  const made = await variantsFor("Camp Mug", plain, [], async (skus) =>
    skus.filter((sku) => sku === "CAMP-MUG"),
  );
  expect(made.map((one) => one.sku)).toEqual(["CAMP-MUG-2"]);
});
