import { readCsv } from "@metap/platform-ui";
import { expect, test } from "vitest";
import { shopifyFile, type Listing } from "./exporting";
import { readProducts } from "./importing";

const tee: Listing = {
  id: "0a1b2c3d-0000",
  title: "Áo Mèo",
  description: 'Soft & "warm" <cotton>\nWash cold',
  productType: "t-shirt",
  variants: [
    { sku: "T-W-M", color: "White", size: "M", retailPrice: 22, baseCost: 7.5 },
    { sku: "T-B-M", color: "Black", size: "M", retailPrice: 24, baseCost: null },
  ],
  photos: ["White", "Black", "White"].map((color, at) => ({ color, url: `https://x/${at}.jpg` })),
};
const mug: Listing = {
  ...tee,
  id: "ffffffff-0000",
  title: "Mug",
  description: "",
  variants: [{ sku: "MUG", color: "", size: "", retailPrice: 9, baseCost: 3 }],
  photos: [],
};

test("an import here reads the same products", () => {
  const products = readProducts(shopifyFile([tee, mug]), "");
  if (typeof products === "string") throw new Error(products);
  for (const [index, { title, description, variants }] of [tee, mug].entries()) {
    expect(products[index]).toMatchObject({ title, description, variants, problems: [] });
  }
});

test("each photo has a row, and a variant has the first photo of its color", () => {
  const { rows } = readCsv(shopifyFile([tee, mug]));
  expect(rows.map((row) => row.get("Handle"))).toEqual([
    ...Array(3).fill("ao-meo-0a1b2c3d"),
    "mug-ffffffff",
  ]);
  expect(rows.map((row) => row.get("Image Src"))).toEqual([
    ...tee.photos.map((one) => one.url),
    "",
  ]);
  expect(rows.map((row) => row.get("Variant Image"))).toEqual([
    "https://x/0.jpg",
    "https://x/1.jpg",
    "",
    "",
  ]);
  expect(rows[0]!.get("Status")).toBe("draft");
  expect(rows[3]!.get("Option1 Name")).toBe("Title");
});
