import { formatAmount } from "@metap/platform-ui";
import { expect, test } from "vitest";
import { COUNTRIES, EMPTY_BUYER, toCompare, toPlace, totalOf, type OrderDraft } from "./draft";

const draft: OrderDraft = {
  storeId: "s1",
  pieces: { v1: 2, v2: null, v3: 0 },
  buyer: { ...EMPTY_BUYER, customerName: "Alex", country: "US" },
  shippingCharged: 5,
  discount: 3.5,
  tax: null,
  reference: "#7",
};

test("only variants with pieces are ordered", () => {
  const order = toPlace(draft, "r1");
  expect(order.lines).toEqual([{ variantId: "v1", quantity: 2 }]);
  expect(order).toMatchObject({
    requestId: "r1",
    reference: "#7",
    customerName: "Alex",
    country: "US",
    tax: 0,
  });
});

test("partners are compared once store, country and pieces are known", () => {
  expect(toCompare(draft)).toEqual({
    storeId: "s1",
    country: "US",
    lines: [{ variantId: "v1", quantity: 2 }],
    discount: 3.5,
  });
  expect(toCompare({ ...draft, storeId: null })).toBeNull();
  expect(toCompare({ ...draft, pieces: { v1: 0 } })).toBeNull();
  expect(toCompare({ ...draft, buyer: EMPTY_BUYER })).toBeNull();
});

test("the total is what the buyer pays", () => {
  expect(totalOf(40, draft)).toBe(41.5);
});

test("an amount that is not known is not zero", () => {
  expect(formatAmount(null, "en", "USD")).toBe("—");
  expect(formatAmount(0, "en", "USD")).toBe("$0.00");
  expect(formatAmount(1500, "en", "JPY")).toBe("¥1,500");
});

test("every country is there once", () => {
  expect(new Set(COUNTRIES).size).toBe(249);
  expect(COUNTRIES.length).toBe(249);
});
