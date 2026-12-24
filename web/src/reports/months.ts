import type { AggregateRow } from "@metap/platform-ui";

/** The numbers of the reports, counted from the rows that the server groups. A month is one in UTC. */

export type Month = { month: string; orders: number; income: number; margin: number };

const monthAt = (now: Date, back: number) =>
  new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - back, 1)).toISOString().slice(0, 7);

/** The first moment of the first of the last months. This month is the last one. */
export const sinceMonth = (months: number, now: Date) => `${monthAt(now, months - 1)}-01T00:00:00Z`;

/** The currencies of the orders. The one of most orders comes first. */
export function currenciesOf(rows: AggregateRow[]): string[] {
  const orders = new Map<string, number>();
  for (const row of rows) {
    const currency = String(row.group);
    orders.set(currency, (orders.get(currency) ?? 0) + Number(row.count ?? 0));
  }
  return [...orders].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(([name]) => name);
}

/** One entry for each month, also for those without an order. Nothing is converted. */
export function monthsOf(
  rows: AggregateRow[],
  currency: string | undefined,
  months: number,
  now: Date,
): Month[] {
  const found = new Map(
    rows
      .filter((row) => row.group === currency)
      .map((row) => [String(row.bucket).slice(0, 7), row]),
  );
  return Array.from({ length: months }, (_, index) => {
    const month = monthAt(now, months - 1 - index);
    const row = found.get(month);
    return {
      month,
      orders: Number(row?.count ?? 0),
      income: Number(row?.sum_total ?? 0) - Number(row?.sum_refund ?? 0),
      margin: Number(row?.sum_margin ?? 0),
    };
  });
}

export type PartnerWork = {
  id: string;
  work: number;
  shipped: number;
  /** Undefined while nothing was shipped. */
  daysToShip?: number;
  late: number;
  issues: number;
};

/** Work without a partner is left out. */
export function partnersOf(rows: AggregateRow[]): PartnerWork[] {
  return rows
    .filter((row) => row.group)
    .map((row) => ({
      id: String(row.group),
      work: Number(row.count ?? 0),
      shipped: Number(row.count_daysToShip ?? 0),
      daysToShip:
        row.avg_daysToShip === null || row.avg_daysToShip === undefined
          ? undefined
          : Number(row.avg_daysToShip),
      late: Number(row.count_daysLate ?? 0),
      issues: Number(row.count_issueType ?? 0),
    }));
}
