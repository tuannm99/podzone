import { expect, test } from "vitest";
import { currenciesOf, monthsOf, partnersOf, sinceMonth } from "./months";

const now = new Date("2026-02-28T23:00:00Z");
const rows = [
  { bucket: "2025-12-01T00:00:00+00:00", group: "EUR", count: 1, sum_total: 9 },
  {
    bucket: "2025-12-01T00:00:00+00:00",
    group: "USD",
    count: 2,
    sum_total: 50,
    sum_refund: 20,
    sum_margin: 6,
  },
  { bucket: "2026-02-01T00:00:00+00:00", group: "USD", count: 1, sum_total: 10, sum_margin: null },
];

test("a month without an order is there too, and currencies stay apart", () => {
  expect(sinceMonth(3, now)).toBe("2025-12-01T00:00:00Z");
  expect(sinceMonth(12, now)).toBe("2025-03-01T00:00:00Z");
  expect(currenciesOf(rows)).toEqual(["USD", "EUR"]);
  expect(monthsOf(rows, "USD", 3, now)).toEqual([
    { month: "2025-12", orders: 2, income: 30, margin: 6 },
    { month: "2026-01", orders: 0, income: 0, margin: 0 },
    { month: "2026-02", orders: 1, income: 10, margin: 0 },
  ]);
  expect(currenciesOf([])).toEqual([]);
});

test("a partner that shipped nothing has no days, and blocked work has no partner", () => {
  expect(
    partnersOf([
      { group: null, count: 3 },
      { group: "p1", count: 2, count_daysToShip: 0, avg_daysToShip: null },
      { group: "p2", count: 4, count_daysToShip: 3, avg_daysToShip: 2.5, count_daysLate: 1 },
    ]),
  ).toEqual([
    { id: "p1", work: 2, shipped: 0, daysToShip: undefined, late: 0, issues: 0 },
    { id: "p2", work: 4, shipped: 3, daysToShip: 2.5, late: 1, issues: 0 },
  ]);
});
