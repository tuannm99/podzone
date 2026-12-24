import { expect, test } from "vitest";
import { distinct, inOrder, photosOf, pricesOf } from "./choice";

const photo = (color: string, view: string) => ({
  color,
  view,
  url: `${color}-${view}`,
  smallUrl: "",
});

test("a color shows its own photos, and all when it has none", () => {
  const photos = [photo("White", "front"), photo("Black", "front"), photo("White", "back")];
  expect(photosOf(photos, "white").map((one) => one.url)).toEqual(["White-front", "White-back"]);
  expect(photosOf(photos, "Red")).toHaveLength(3);
});

test("prices are compared as numbers", () => {
  const variants = [
    { color: "White", size: "S", price: "9.00" },
    { color: "White", size: "L", price: "10.00" },
    { color: "Black", size: "S", price: "30.00" },
  ];
  expect(pricesOf(variants, "white")).toEqual(["9.00", "10.00"]);
  expect(pricesOf(variants, "")).toEqual(["9.00", "30.00"]);
  expect(pricesOf([], "")).toBeUndefined();
  expect(distinct(["S", "", "L", "S"])).toEqual(["S", "L"]);
});

test("sizes go from small to large", () => {
  expect(inOrder(["L", "4XL", "2XL", "M", "xs", "XL", "S", "3XL"])).toEqual([
    "xs",
    "S",
    "M",
    "L",
    "XL",
    "2XL",
    "3XL",
    "4XL",
  ]);
  expect(inOrder(["15 oz", "A4", "11 oz", "M"])).toEqual(["M", "11 oz", "15 oz", "A4"]);
});
