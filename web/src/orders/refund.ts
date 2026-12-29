import { invokeAction, type Amount } from "@metap/platform-ui";
import { chunks } from "../jql";

export const REFUNDS = "pod.refunds";

/** What an order says about the money that goes back to the buyer. */
export type Owing = {
  currency: string;
  refund?: Amount;
  refunded?: Amount;
  refundStatus?: "owed" | "paid" | null;
};

/** What is still to pay back. The server takes no more decimals than the currency has. */
export const openOf = ({ refund, refunded }: Pick<Owing, "refund" | "refunded">) =>
  Math.round((Number(refund ?? 0) - Number(refunded ?? 0)) * 100) / 100;

/** The day where the reader is, as the bank writes it. */
export function dayOf(now: Date): string {
  const two = (number: number) => String(number).padStart(2, "0");
  return `${now.getFullYear()}-${two(now.getMonth() + 1)}-${two(now.getDate())}`;
}

/** A day of the server in the words of the reader. It has no hour, so no time zone may move it. */
export const dayText = (day: string, locale: string, month: "short" | "long" = "short") =>
  new Date(`${day.slice(0, 10)}T00:00:00Z`).toLocaleDateString(locale, {
    day: "numeric",
    month,
    year: "numeric",
    timeZone: "UTC",
  });

/** The most orders that the server takes in one request. */
const AT_ONCE = 100;

/** An order that still owes money. */
export type Debt = { id: string; name: string; owing: Owing };
export type Refused = { id: string; name: string; message: string };

/** Notes that all of these were paid, part by part, and says which were refused. */
export async function payBackMany(
  debts: Debt[],
  payment: { paidOn: string; reference: string; quiet?: boolean },
  onDone: (number: number) => void = () => {},
): Promise<Refused[]> {
  const names = new Map(debts.map(({ id, name }) => [id, name]));
  const refused: Refused[] = [];
  let done = 0;
  for (const part of chunks(debts, AT_ONCE)) {
    const { orders } = await invokeAction<{ orders: { id: string; error: string }[] }>(
      "pod.orders",
      "payBackMany",
      {
        input: {
          ...payment,
          orders: part.map(({ id, owing }) => ({ id, amount: String(openOf(owing)) })),
        },
      },
    );
    for (const { id, error } of orders)
      if (error) refused.push({ id, name: names.get(id) ?? id, message: error });
    done += part.length;
    onDone(done);
  }
  return refused;
}

/** What is open in each currency. */
export function sumsOf(owings: Owing[]): { currency: string; open: number }[] {
  const sums = new Map<string, number>();
  for (const owing of owings)
    sums.set(owing.currency, (sums.get(owing.currency) ?? 0) + Math.round(openOf(owing) * 100));
  return [...sums].map(([currency, cents]) => ({ currency, open: cents / 100 }));
}

/** The first moment of a day where the reader is. */
export const startOf = (day: string) => new Date(`${day}T00:00:00`).toISOString();
