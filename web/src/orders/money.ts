/** An amount as metap sends it. It is unknown when it is absent. */
export type Amount = number | string | null | undefined;

export function formatMoney(amount: Amount, currency: string, locale: string): string {
  if (amount === null || amount === undefined || amount === "") return "—";
  return new Intl.NumberFormat(locale, { style: "currency", currency }).format(Number(amount));
}
