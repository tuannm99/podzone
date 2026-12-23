import { expect, it } from "vitest";
import { firstBlank } from "./StoreHome";

it("starts with the blank product that fits", () => {
  const blanks = [
    { id: "sweat", name: "Sweatshirt", productType: "Sweatshirt" },
    { id: "tee", name: "T-shirt", productType: "T-shirt" },
    { id: "mug", name: "Mug 11 oz", productType: "Mug" },
  ];
  expect(firstBlank(blanks, "t-shirt")).toBe("tee");
  expect(firstBlank(blanks, "Men's T-Shirt")).toBe("tee");
  expect(firstBlank(blanks, "Mug")).toBe("mug");
  expect(firstBlank(blanks, "Phone case")).toBe("sweat");
  expect(() => firstBlank([], "Mug")).toThrow("no blank product");
});
