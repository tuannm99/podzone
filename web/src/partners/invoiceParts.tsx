import { useLocale, useNavigationAdapter } from "@metap/platform-ui";
import { SectionCard } from "@metap/ui";
import { formatMoney } from "../orders/money";
import { Value } from "../orders/parts";
import { useText } from "../useText";
import { nameOf } from "../many";
import { WORK, type Work } from "./steps";
import { costsOf, sumOf, type Asked, type Matched } from "./settling";

/** The sum of both costs, and the two below it. */
export function Amounts({
  costs,
  currency,
}: {
  costs: ReturnType<typeof costsOf>;
  currency: string;
}) {
  const { locale } = useLocale();
  if (!costs) return <>—</>;
  const money = (amount: number) => formatMoney(amount, currency, locale);
  return (
    <>
      {money(sumOf(costs))}
      <span className="block text-xs text-muted-foreground">
        {money(costs.fulfillmentCost)} + {money(costs.shippingCost)}
      </span>
    </>
  );
}

/** How a row of the invoice compares with our costs, in words. */
export function verdictText(
  text: ReturnType<typeof useText>,
  work: Work,
  { asked, verdict }: { asked: Asked; verdict: string },
  locale: string,
): string {
  switch (verdict) {
    case "same":
    case "repeated":
      return text(verdict);
    case "otherCurrency":
      return text("otherCurrency", { what: asked.currency });
    case "wrongAmount":
      return text("wrongAmount", { what: asked.wrong ?? "" });
    default: {
      const ours = costsOf(work.data);
      if (!ours) return text("costUnknown");
      const difference = sumOf(asked) - sumOf(ours);
      const amount = formatMoney(difference, work.data.currency, locale);
      return text("differs", { amount: difference > 0 ? `+${amount}` : amount });
    }
  }
}

/** Rows of the invoice for work of somebody else, that is paid already, or that nobody knows. */
export function Strange({ rows, partner }: { rows: Matched["strange"]; partner?: string }) {
  const text = useText();
  const nav = useNavigationAdapter();
  return (
    <SectionCard title={text("strangeRows")}>
      <p className="mb-3 text-sm text-destructive">{text("strangeRowsHint")}</p>
      <ul className="flex flex-col divide-y divide-border text-sm">
        {rows.map(({ asked, work }) => (
          <li key={asked.row} className="flex items-center justify-between gap-4 py-2">
            <span>
              {text("row")} {asked.row} ·{" "}
              {work ? (
                <nav.Link to={nav.toRecordDetail(WORK, work.id)} className="hover:underline">
                  {nameOf(work.data)}
                </nav.Link>
              ) : (
                asked.reference || asked.trackingNumber
              )}
            </span>
            {work ? (
              <span className="flex flex-wrap items-center gap-2">
                {work.data.partnerId !== partner ? (
                  <Value entity={WORK} record={work} field="partnerId" />
                ) : null}
                <Value entity={WORK} record={work} field="status" />
                <Value entity={WORK} record={work} field="settlementStatus" />
              </span>
            ) : (
              <span className="text-destructive">{text("unknownWork")}</span>
            )}
          </li>
        ))}
      </ul>
    </SectionCard>
  );
}
