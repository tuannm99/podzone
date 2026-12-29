import { invokeAction } from "@metap/platform-ui";
import { expect, test, vi } from "vitest";
import { dayOf, dayText, openOf, payBackMany, sumsOf } from "./refund";

vi.mock("@metap/platform-ui", () => ({ invokeAction: vi.fn() }));

test("what is open has the decimals of money", () => {
  expect(openOf({ refund: "0.3", refunded: "0.1" })).toBe(0.2);
  expect(openOf({ refund: 41, refunded: null })).toBe(41);
  expect(openOf({ refund: 250000, refunded: 250000 })).toBe(0);
});

test("a day stays that day", () => {
  expect(dayOf(new Date(2026, 0, 5, 23, 59))).toBe("2026-01-05");
  expect(dayText("2026-12-28", "en-US")).toBe("Dec 28, 2026");
});

test("sums are for each currency", () => {
  const usd = { currency: "USD", refund: "0.1", refunded: null };
  const vnd = { currency: "VND", refund: 90000, refunded: 40000 };
  expect(sumsOf([usd, vnd, { ...usd, refund: "0.2" }])).toEqual([
    { currency: "USD", open: 0.3 },
    { currency: "VND", open: 50000 },
  ]);
});

test("many are sent in parts, and what was refused is collected", async () => {
  const debts = Array.from({ length: 205 }, (_, index) => ({
    id: String(index),
    name: `order ${index}`,
    owing: { currency: "USD", refund: 20, refunded: 5 },
  }));
  const parts: number[] = [];
  vi.mocked(invokeAction).mockImplementation(async (_entity, _action, options) => {
    const input = options?.input as { orders: { id: string; amount: string }[] };
    expect(input).toMatchObject({ paidOn: "2026-12-29", quiet: true });
    expect(input.orders[0]!.amount).toBe("15");
    parts.push(input.orders.length);
    return { orders: input.orders.map(({ id }) => ({ id, error: id === "150" ? "changed" : "" })) };
  });
  const done: number[] = [];
  const refused = await payBackMany(
    debts,
    { paidOn: "2026-12-29", reference: "", quiet: true },
    (number) => done.push(number),
  );
  expect(parts).toEqual([100, 100, 5]);
  expect(done).toEqual([100, 200, 205]);
  expect(refused).toEqual([{ id: "150", name: "order 150", message: "changed" }]);
});
