import type { ApiRecord } from "@metap/platform-ui";
import { readAmount, readTable, toCsv } from "../csv";
import type { Amount } from "../orders/money";

/** Compares the invoice of a partner with our costs. */

export type Settled = {
  title: string;
  customerName: string;
  partnerId?: string | null;
  status: string;
  currency: string;
  fulfillmentCost?: Amount;
  shippingCost?: Amount;
  settlementStatus: string;
  settlementNotes?: string | null;
  trackingNumber?: string | null;
  shippedAt?: string | null;
};

type Costs = { fulfillmentCost: number; shippingCost: number };

/** What the partner asks for one work. */
export type Asked = Costs & {
  /** The line in the spreadsheet. */
  row: number;
  reference: string;
  trackingNumber: string;
  currency: string;
  /** Text that should be an amount and is not. */
  wrong?: string;
};

/** The rows of an invoice that ask for something, or null when it is another file. */
export function readInvoice(file: string): Asked[] | null {
  const { headings, rows } = readTable(file);
  const has = (heading: string) => headings.includes(heading);
  if (!(has("reference") || has("trackingnumber")) || !has("fulfillmentcost")) return null;
  return rows.flatMap((row) => {
    const reference = row.get("reference").toLowerCase();
    const trackingNumber = row.get("tracking_number");
    const costs = [row.get("fulfillment_cost"), row.get("shipping_cost")];
    if (costs.every((cost) => !cost)) return [];
    const [fulfillmentCost, shippingCost] = costs.map((cost) => (cost ? readAmount(cost) : 0));
    return {
      row: row.number,
      reference,
      trackingNumber,
      currency: row.get("currency").toUpperCase(),
      fulfillmentCost: fulfillmentCost ?? 0,
      shippingCost: shippingCost ?? 0,
      wrong: costs.find((cost) => cost && readAmount(cost) === null),
    };
  });
}

/** How a row of the invoice compares with the work. */
export type Verdict = "same" | "differs" | "otherCurrency" | "wrongAmount" | "repeated";

export type Matched = {
  /** By the id of the work. */
  asked: Map<string, { asked: Asked; verdict: Verdict }>;
  /** Rows for work that is not known, or not among the open ones. */
  strange: { asked: Asked; work?: ApiRecord<Settled> }[];
};

/** Finds the work for each row. `known` is all that the invoice may mean, and `open` what can be settled. */
export function match(
  rows: Asked[],
  known: ApiRecord<Settled>[],
  open: ReadonlySet<string>,
): Matched {
  const result: Matched = { asked: new Map(), strange: [] };
  for (const asked of rows) {
    const work = known.find((one) =>
      asked.reference
        ? one.id === asked.reference
        : asked.trackingNumber !== "" && one.data.trackingNumber === asked.trackingNumber,
    );
    if (!work || !open.has(work.id)) {
      result.strange.push({ asked, work });
      continue;
    }
    const before = result.asked.get(work.id);
    // Two rows for one work: nobody here can know which one is meant, or whether both are.
    if (before) before.verdict = "repeated";
    else result.asked.set(work.id, { asked, verdict: compare(asked, work.data) });
  }
  return result;
}

function compare(asked: Asked, work: Settled): Verdict {
  if (asked.wrong) return "wrongAmount";
  if (asked.currency && asked.currency !== work.currency) return "otherCurrency";
  const ours = costsOf(work);
  return ours &&
    ours.fulfillmentCost === asked.fulfillmentCost &&
    ours.shippingCost === asked.shippingCost
    ? "same"
    : "differs";
}

/** Our costs, or undefined when one is not known. */
export function costsOf(work: Settled): Costs | undefined {
  const { fulfillmentCost, shippingCost } = work;
  if (isUnknown(fulfillmentCost) || isUnknown(shippingCost)) return undefined;
  return { fulfillmentCost: Number(fulfillmentCost), shippingCost: Number(shippingCost) };
}

const isUnknown = (amount: Amount) => amount === null || amount === undefined || amount === "";

export const sumOf = (costs: Costs) => round(costs.fulfillmentCost + costs.shippingCost);

/** What the partner gets for some work, for each currency. Nothing is converted. */
export function totalsOf(work: Settled[]): { currency: string; total: number }[] {
  const totals = new Map<string, number>();
  for (const one of work) {
    const costs = costsOf(one);
    if (costs) totals.set(one.currency, (totals.get(one.currency) ?? 0) + sumOf(costs));
  }
  return [...totals]
    .map(([currency, total]) => ({ currency, total: round(total) }))
    .sort((a, b) => a.currency.localeCompare(b.currency));
}

// Amounts have four decimals at most. A sum of them must not show more.
const round = (amount: number) => Math.round(amount * 10_000) / 10_000;

/** The work as a file, to keep or to send to the partner. */
export function statementFile(work: ApiRecord<Settled>[]): string {
  return toCsv([
    [
      "reference",
      "product",
      "tracking_number",
      "shipped",
      "currency",
      "fulfillment_cost",
      "shipping_cost",
      "status",
      "notes",
    ],
    ...work.map(({ id, data }) => [
      id,
      data.title,
      data.trackingNumber ?? "",
      data.shippedAt?.slice(0, 10) ?? "",
      data.currency,
      String(data.fulfillmentCost ?? ""),
      String(data.shippingCost ?? ""),
      data.settlementStatus,
      data.settlementNotes ?? "",
    ]),
  ]);
}

/** Adds a line below the notes that are there. */
export function withNote(notes: string | null | undefined, line: string): string {
  return [notes, line].filter(Boolean).join("\n");
}
