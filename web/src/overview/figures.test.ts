import { expect, test } from "vitest";
import { countOf, daysOf, incomeOf, inTrouble, lateWork, startOf } from "./figures";

const now = new Date("2026-03-02T10:00:00Z");

test("income leaves out what goes back to the buyers", () => {
  expect(
    incomeOf([
      { group: "EUR", count: 1, sum_total: 10, sum_refund: null, sum_margin: null },
      { group: "USD", count: 3, sum_total: 100, sum_refund: 40, sum_margin: 12.5 },
    ]),
  ).toEqual([
    { currency: "USD", orders: 3, income: 60, margin: 12.5 },
    { currency: "EUR", orders: 1, income: 10, margin: 0 },
  ]);
});

test("a day without an order is there too", () => {
  const rows = [{ bucket: "2026-02-28T00:00:00+00:00", count: 4 }];
  expect(daysOf(rows, 3, now)).toEqual([
    { day: "2026-02-28", orders: 4 },
    { day: "2026-03-01", orders: 0 },
    { day: "2026-03-02", orders: 0 },
  ]);
  expect(startOf(3, now)).toBe("2026-02-28T00:00:00Z");
});

test("groups that do not exist count zero", () => {
  expect(countOf(undefined, "queued")).toBe(0);
  expect(countOf([{ group: "queued", count: 2 }], "queued")).toBe(2);
});

test("late work is asked for in one store or in all", () => {
  expect(lateWork(undefined, now)).toMatch(/^shipBy < "2026-03-02T10:00:00.000Z" AND status/);
  expect(lateWork("s1", now)).toMatch(/^storeId = "s1" AND shipBy/);
});

test("the partner with the most trouble comes first, and work without a partner is left out", () => {
  const late = [
    { group: "a", count: 1 },
    { group: null, count: 9 },
    { group: "b", count: 2 },
    { group: "b", count: 1 },
  ];
  expect(
    inTrouble(late, [
      { group: "c", count: 2 },
      { group: "a", count: 1 },
    ]),
  ).toEqual([
    { id: "b", late: 3, issues: 0 },
    { id: "a", late: 1, issues: 1 },
    { id: "c", late: 0, issues: 2 },
  ]);
});
