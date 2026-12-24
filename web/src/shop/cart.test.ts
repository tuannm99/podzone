import { expect, test } from "vitest";
import { EMPTY_BUYER } from "../orders/draft";
import { piecesOf, put, readCart, requestFor, toOrder, withQuantity, type CartLine } from "./cart";

const line = (variantId: string, quantity = 1): CartLine => ({
  variantId,
  productId: "p",
  title: "Tee",
  color: "White",
  size: "M",
  quantity,
});

test("the same variant is one line", () => {
  const lines = put(put(put([], line("a")), line("b", 2)), line("a", 3));
  expect(lines.map((one) => [one.variantId, one.quantity])).toEqual([
    ["a", 4],
    ["b", 2],
  ]);
  expect(piecesOf(lines)).toBe(6);
  expect(put(lines, line("a", 99))[0]?.quantity).toBe(100);
  expect(put([], line("a", 101))[0]?.quantity).toBe(100);
  expect(withQuantity(lines, "a", 0).map((one) => one.variantId)).toEqual(["b"]);
});

test("a cart that nobody can read is empty", () => {
  expect(readCart(null)).toEqual([]);
  expect(readCart("{")).toEqual([]);
  expect(readCart('{"a":1}')).toEqual([]);
  const good = line("a");
  const bad = [null, { variantId: 1, quantity: 1 }, { variantId: "b", quantity: 0.5 }];
  expect(readCart(JSON.stringify([good, ...bad]))).toEqual([good]);
});

test("the same order keeps the id of its request", () => {
  let made = 0;
  const newId = () => `id-${++made}`;
  const order = toOrder("tee", [line("a", 2)], { ...EMPTY_BUYER, city: "Austin" }, "45.00");
  expect(order.lines).toEqual([{ variantId: "a", quantity: 2 }]);
  const first = requestFor(undefined, order, newId);
  expect(requestFor(first, { ...order }, newId).id).toBe("id-1");
  expect(requestFor(first, { ...order, total: "46.00" }, newId).id).toBe("id-2");
});
