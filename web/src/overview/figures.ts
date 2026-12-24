import type { AggregateRow } from "@metap/platform-ui";

/** The numbers of the overview, counted from the rows that the server groups. */

export type Income = { currency: string; orders: number; income: number; margin: number };

/** What came in for each currency, without what goes back to the buyers. Nothing is converted. */
export function incomeOf(rows: AggregateRow[]): Income[] {
  return rows
    .map((row) => ({
      currency: String(row.group),
      orders: Number(row.count ?? 0),
      income: Number(row.sum_total ?? 0) - Number(row.sum_refund ?? 0),
      margin: Number(row.sum_margin ?? 0),
    }))
    .sort((a, b) => b.orders - a.orders || a.currency.localeCompare(b.currency));
}

export type Day = { day: string; orders: number };

/** One entry for each of the last days, also for those without an order. A day is a day in UTC. */
export function daysOf(rows: AggregateRow[], days: number, now: Date): Day[] {
  const counted = new Map(rows.map((row) => [String(row.bucket).slice(0, 10), Number(row.count)]));
  return Array.from({ length: days }, (_, index) => {
    const date = new Date(now);
    date.setUTCDate(date.getUTCDate() - (days - 1 - index));
    const day = date.toISOString().slice(0, 10);
    return { day, orders: counted.get(day) ?? 0 };
  });
}

/** The first moment of the first of the last days, in UTC. */
export function startOf(days: number, now: Date): string {
  const date = new Date(now);
  date.setUTCDate(date.getUTCDate() - (days - 1));
  return `${date.toISOString().slice(0, 10)}T00:00:00Z`;
}

/** The number of records in one group. */
export function countOf(rows: AggregateRow[] | undefined, group: string): number {
  return Number(rows?.find((row) => row.group === group)?.count ?? 0);
}

/** A condition of the query language of metap for work that should have left already. */
export function lateWork(store: string | undefined, now: Date): string {
  const late = `shipBy < "${now.toISOString()}" AND status != "shipped" AND status != "cancelled"`;
  return store ? `storeId = "${store}" AND ${late}` : late;
}

export type Trouble = { id: string; late: number; issues: number };

/** Partners with late work or open issues, the most first. A partner may be in several rows. */
export function inTrouble(late: AggregateRow[], issues: AggregateRow[]): Trouble[] {
  const found = new Map<string, Trouble>();
  const add = (rows: AggregateRow[], what: "late" | "issues") => {
    for (const { group, count } of rows) {
      // Blocked work has no partner.
      if (!group) continue;
      const one = found.get(group) ?? { id: group, late: 0, issues: 0 };
      one[what] += Number(count ?? 0);
      found.set(group, one);
    }
  };
  add(late, "late");
  add(issues, "issues");
  return [...found.values()].sort(
    (a, b) => b.late + b.issues - (a.late + a.issues) || a.id.localeCompare(b.id),
  );
}
