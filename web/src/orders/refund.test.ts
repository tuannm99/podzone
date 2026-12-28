import { expect, test } from "vitest";
import { dayOf, dayText, openOf } from "./refund";

test("what is open has the decimals of money", () => {
  expect(openOf({ refund: "0.3", refunded: "0.1" })).toBe(0.2);
  expect(openOf({ refund: 41, refunded: null })).toBe(41);
  expect(openOf({ refund: 250000, refunded: 250000 })).toBe(0);
});

test("a day stays that day", () => {
  expect(dayOf(new Date(2026, 0, 5, 23, 59))).toBe("2026-01-05");
  expect(dayText("2026-12-28", "en-US")).toBe("Dec 28, 2026");
});
