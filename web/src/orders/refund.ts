import type { Amount } from "@metap/platform-ui";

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
