import { getRecordsByIds, listRecords, type ApiRecord } from "@metap/platform-ui";
import { all, chunks, oneOf, quoted } from "../jql";
import type { Asked, Settled } from "./settling";

const ID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
export const isId = (text: string) => ID.test(text);

/** How a piece of work is called in lists and messages. */
export const nameOf = (work: { title: string; customerName: string }) =>
  `${work.title} · ${work.customerName}`;

/** Reads the work for the steps of a settlement. */

export const WORK = "pod.fulfillments";
/** The most that one page of metap has, and the most that is shown. */
const PAGE = 100;
export const SHOWN = 500;
/** How many tracking numbers one question names. */
const NUMBERS_AT_ONCE = 25;

const COSTS_SOMETHING = "(fulfillmentCost > 0 OR shippingCost > 0)";

/** The steps of a settlement: the value of the record, the text, and what else must be true. */
export const STEPS = {
  pending: { label: "toCheck", only: oneOf("status", ["shipped", "cancelled"]) },
  disputed: { label: "disputed", only: undefined },
  reconciled: { label: "toPay", only: COSTS_SOMETHING },
  paid: { label: "paid", only: COSTS_SOMETHING },
} as const;
export type Step = keyof typeof STEPS;

export type Work = ApiRecord<Settled>;

/** The work of a partner in one step, up to a limit. */
export async function readStep(step: Step, partner: string, store?: string): Promise<Work[]> {
  const jql = all(
    `settlementStatus = ${quoted(step)}`,
    `partnerId = ${quoted(partner)}`,
    store && `storeId = ${quoted(store)}`,
    STEPS[step].only,
  );
  const work: Work[] = [];
  let cursor: string | null | undefined;
  do {
    const { data, page } = await listRecords<Settled>(WORK, { jql, limit: PAGE, cursor });
    work.push(...data);
    cursor = page?.nextCursor;
  } while (cursor && work.length < SHOWN);
  return work;
}

/** All work that the rows of an invoice name, by reference or tracking number. */
export async function findWork(rows: Asked[]): Promise<Work[]> {
  const ids = rows.map((row) => row.reference).filter((reference) => ID.test(reference));
  const numbers = rows.filter((row) => !row.reference).map((row) => row.trackingNumber);
  const found = await getRecordsByIds<Settled>(WORK, [...new Set(ids)]);
  for (const these of chunks([...new Set(numbers.filter(Boolean))], NUMBERS_AT_ONCE)) {
    const { data } = await listRecords<Settled>(WORK, {
      jql: oneOf("trackingNumber", these),
      limit: PAGE,
    });
    found.push(...data);
  }
  return found;
}
