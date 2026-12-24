import { expect, test } from "vitest";
import { startOf } from "./again";

const product = (status: string) => ({
  productId: { id: "p1", data: { title: "Tee", currency: "USD", status } },
});
const line = (variantId: string, quantity: number) => ({
  data: { variantId, sku: variantId.toUpperCase(), quantity },
});

test("an order again has the buyer and what is still on sale", () => {
  const start = startOf(
    { storeId: "s1", customerName: "Kim", country: "US" },
    { addressLine1: "1 Main St", city: "Austin", region: null },
    [line("v1", 2), line("v2", 1), line("v3", 1), line("v4", 1)],
    [
      { id: "v1", data: { productId: "p1", status: "active" }, expanded: product("active") },
      { id: "v2", data: { productId: "p1", status: "archived" }, expanded: product("active") },
      { id: "v3", data: { productId: "p2", status: "active" }, expanded: product("draft") },
    ],
  );
  expect(start.draft.pieces).toEqual({ v1: 2 });
  expect(start.products.map((one) => one.id)).toEqual(["p1"]);
  expect(start.gone).toEqual(["V2", "V3", "V4"]);
  expect(start.draft.buyer).toMatchObject({
    customerName: "Kim",
    city: "Austin",
    region: "",
    email: "",
    country: "US",
  });
});

test("an order whose buyer was removed starts without one", () => {
  const start = startOf(
    { storeId: "s1", customerName: "-", country: "US" },
    { addressLine1: "-", city: "-", email: null },
    [],
    [],
  );
  expect(Object.values(start.draft.buyer).filter(Boolean)).toEqual(["US"]);
});
