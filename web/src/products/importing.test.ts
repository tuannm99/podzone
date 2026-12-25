import { toCsv } from "@metap/platform-ui";
import { expect, test } from "vitest";
import { EXAMPLE, missingVariants, readProducts, textOf, type FileProduct } from "./importing";

const read = (file: string, kind = "") => {
  const products = readProducts(file, kind);
  if (typeof products === "string") throw new Error(products);
  return products;
};
const problems = (product: FileProduct) => product.problems.map((one) => `${one.kind} ${one.what}`);

test("the example is right", () => {
  const [tee, mug] = read(toCsv(EXAMPLE));
  expect(tee).toMatchObject({ row: 2, title: "Vintage Tee", productType: "t-shirt", problems: [] });
  expect(tee!.variants).toEqual([
    { sku: "TEE-WHITE-M", color: "White", size: "M", retailPrice: 22, baseCost: 7.5 },
    { sku: "TEE-WHITE-L", color: "White", size: "L", retailPrice: 22, baseCost: 7.5 },
  ]);
  expect(mug).toMatchObject({ row: 4, problems: [] });
});

const SHOPIFY =
  "Handle,Title,Body (HTML),Type,Option1 Name,Option1 Value,Option2 Name,Option2 Value,Variant SKU,Variant Price,Image Src\n";

test("an export of Shopify has the title once, rows of pictures, and names for its options", () => {
  const [tee, mug] = read(
    SHOPIFY +
      'tee,Tee,"<p>Soft &amp; warm</p><p>Cotton</p>",Shirts,Size,M,Color,Red,t-1,20,a.png\n' +
      "tee,,,,,L,,Red,t-2,21,b.png\n" +
      "tee,,,,,,,,,,c.png\n" +
      "mug,Mug,,,Title,Default Title,,,,9.5,\n",
    "Mug",
  );
  expect(tee).toMatchObject({ description: "Soft & warm\nCotton", productType: "shirts" });
  expect(tee!.variants.map((one) => [one.sku, one.color, one.size])).toEqual([
    ["T-1", "Red", "M"],
    ["T-2", "Red", "L"],
  ]);
  expect(tee!.problems).toEqual([]);
  expect(mug).toMatchObject({ productType: "mug", problems: [] });
  expect(mug!.variants).toEqual([
    { sku: "", color: "", size: "", retailPrice: 9.5, baseCost: null },
  ]);
});

test("the new headings of Shopify", () => {
  const [tee] = read(
    "Title,URL handle,Description,Type,SKU,Option1 name,Option1 value,Price,Cost per item,Product image URL\n" +
      "Tee,tee,<p>Soft</p>,Shirts,t-1,Color,Red,20,7,a.png\n" +
      ",tee,,,t-2,,Blue,21,7,\n",
  );
  expect(tee).toMatchObject({ title: "Tee", description: "Soft", problems: [] });
  expect(tee!.variants).toEqual([
    { sku: "T-1", color: "Red", size: "", retailPrice: 20, baseCost: 7 },
    { sku: "T-2", color: "Blue", size: "", retailPrice: 21, baseCost: 7 },
  ]);
});

test("an option that is no color and no size is named", () => {
  const [tee] = read(SHOPIFY + "t,Tee,,x,Fabric,Wool,,,A,1,\nt,,,,,Silk,,,B,1,\n");
  expect(problems(tee!)).toEqual(["option Fabric"]);
});

test("what is wrong is said for each product", () => {
  const [a, b] = read("title,sku,color,price\nTee,x,Red,abc\nTee,x,red,5\n,y,,1\n");
  expect(problems(a!)).toEqual(["missing product_type", "badNumber abc", "twice red", "twice X"]);
  expect(problems(b!)).toEqual(["missing title", "missing product_type"]);
  expect(readProducts("name,city\nKim,Hue\n", "")).toBe("notProducts");
});

test("only variants that are missing are made, each with a SKU of its own", () => {
  const [tee] = read(
    "title,type,sku,color,size\nTee,x,A,Red,M\nTee,x,,Red,L\nTee,x,,Blue,L\nTee,x,TEE-RED-L,Pink,\n",
  );
  const missing = missingVariants(tee!, [{ sku: "OLD", color: "red", size: "m" }]);
  expect(missing.map((one) => one.sku)).toEqual(["TEE-RED-L-2", "TEE-BLUE-L", "TEE-RED-L"]);
  expect(missingVariants(tee!, tee!.variants)).toEqual([]);
});

test("the words of a description stay, and its marks go", () => {
  expect(textOf('<ul><li>One</li>\n<li>Two&nbsp;<b>3</b></li></ul><script src="x"></script>')).toBe(
    "One\nTwo 3",
  );
});
