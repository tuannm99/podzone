import {
  ApiErrorMessage,
  listRecords,
  useAggregate,
  useCanAccessEntity,
  useLocale,
  useNavigationAdapter,
  useRecords,
  downloadCsv,
  toCsv,
  formatAmount,
} from "@metap/platform-ui";
import {
  ColumnChart,
  Button,
  EmptyState,
  PageHeader,
  SectionCard,
  Select,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { oneOf } from "../jql";
import { StoreChoice, useStores } from "../stores";
import { useText } from "../useText";
import { currenciesOf, monthsOf, partnersOf, sinceMonth, type Month } from "./months";

const PERIODS = [3, 6, 12];
const MOST = 10;
const VARIANTS = "pod.variants";
const PARTNERS = "pod.partners";

type Variant = { sku: string; color?: string; size?: string; productId: string };

/** How the last months went: what came in, how partners did, and what was ordered most. */
export function ReportsPage() {
  const text = useText();
  const { locale } = useLocale();
  const maySee = useCanAccessEntity("pod.orders");
  const { stores, store } = useStores();
  const [now] = useState(() => new Date());
  const [period, setPeriod] = useState(6);
  const [chosen, setChosen] = useState<string>();
  const since = sinceMonth(period, now);
  const filters = { storeId: store };
  const orders = useAggregate(
    "pod.orders",
    {
      bucket: "month",
      timeField: "createdAt",
      groupBy: "currency",
      metrics: ["count", "sum:total", "sum:refund", "sum:margin"],
      since,
      filters,
      limit: 500,
    },
    maySee && stores !== undefined,
  );
  if (!maySee) return <EmptyState title={text("nothingForYou")} />;

  const rows = orders.data ?? [];
  const currencies = currenciesOf(rows);
  const currency = chosen && currencies.includes(chosen) ? chosen : currencies[0];
  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        className="mb-0"
        title={text("reports")}
        description={text("reportsHint")}
        actions={
          <>
            <StoreChoice />
            {currencies.length > 1 ? (
              <Select
                aria-label={text("currency")}
                options={currencies.map((one) => ({ value: one, label: one }))}
                value={currency}
                onValueChange={(next) => next && setChosen(next)}
              />
            ) : null}
            <Select
              aria-label={text("period")}
              options={PERIODS.map((number) => ({
                value: String(number),
                label: text("lastMonths", { number: String(number) }),
              }))}
              value={String(period)}
              onValueChange={(next) => next && setPeriod(Number(next))}
            />
          </>
        }
      />
      {orders.error ? <ApiErrorMessage error={orders.error} /> : null}
      {orders.data && !currency ? <EmptyState title={text("noOrdersInPeriod")} /> : null}
      {currency ? (
        <>
          <Income
            months={monthsOf(rows, currency, period, now)}
            currency={currency}
            locale={locale}
          />
          <PartnersDid since={since} store={store} locale={locale} />
          <MostOrdered since={since} store={store} />
        </>
      ) : null}
    </div>
  );
}

function Income({
  months,
  currency,
  locale,
}: {
  months: Month[];
  currency: string;
  locale: string;
}) {
  const text = useText();
  const nameOf = (month: string) =>
    new Date(`${month}-01T00:00:00Z`).toLocaleDateString(locale, {
      month: "short",
      year: "numeric",
      timeZone: "UTC",
    });
  const money = (amount: number) => formatAmount(amount, locale, currency);
  const share = ({ income, margin }: Month) =>
    income > 0
      ? (margin / income).toLocaleString(locale, { style: "percent", maximumFractionDigits: 1 })
      : "—";
  const save = () =>
    downloadCsv(
      `${text("reports")} ${currency} ${months[0]?.month} ${months.at(-1)?.month}.csv`,
      toCsv([
        ["month", "currency", "orders", "income", "margin"],
        ...months.map((one) => [
          one.month,
          currency,
          one.orders,
          one.income.toFixed(2),
          one.margin.toFixed(2),
        ]),
      ]),
    );
  return (
    <SectionCard
      title={`${text("incomePerMonth")} (${currency})`}
      actions={
        <Button variant="outline" size="sm" onClick={save}>
          {text("downloadSheet")}
        </Button>
      }
    >
      <div className="flex flex-col gap-6">
        <ColumnChart
          data={months.map((one) => ({
            key: one.month,
            label: nameOf(one.month),
            value: one.income,
            shown: money(one.income),
          }))}
          ariaLabel={text("incomePerMonth")}
          formatValue={(value) =>
            value.toLocaleString(locale, { notation: "compact", maximumFractionDigits: 1 })
          }
        />
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{text("month")}</TableHead>
              <TableHead className="text-right">{text("orders")}</TableHead>
              <TableHead className="text-right">{text("incomeOf")}</TableHead>
              <TableHead className="text-right">{text("margin")}</TableHead>
              <TableHead className="text-right">{text("marginShare")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody className="tabular-nums">
            {months.toReversed().map((one) => (
              <TableRow key={one.month}>
                <TableCell>{nameOf(one.month)}</TableCell>
                <TableCell className="text-right">{one.orders.toLocaleString(locale)}</TableCell>
                <TableCell className="text-right">{money(one.income)}</TableCell>
                <TableCell className="text-right">{money(one.margin)}</TableCell>
                <TableCell className="text-right">{share(one)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <p className="mt-3 text-xs text-muted-foreground">{text("incomeHint")}</p>
    </SectionCard>
  );
}

function PartnersDid({ since, store, locale }: { since: string; store?: string; locale: string }) {
  const text = useText();
  const nav = useNavigationAdapter();
  const work = useAggregate("pod.fulfillments", {
    groupBy: "partnerId",
    metrics: ["count", "count:daysToShip", "avg:daysToShip", "count:daysLate", "count:issueType"],
    timeField: "createdAt",
    since,
    filters: { storeId: store },
  });
  const partners = useRecords<{ name: string; slaDays?: number }>(PARTNERS, {}, 100);
  const byId = new Map(partners.data?.map((one) => [one.id, one.data]));
  const days = (value: number | undefined) =>
    value === undefined ? "—" : value.toLocaleString(locale, { maximumFractionDigits: 1 });
  const share = (part: number, of: number) =>
    of === 0
      ? "—"
      : `${part} (${(part / of).toLocaleString(locale, { style: "percent", maximumFractionDigits: 0 })})`;
  return (
    <SectionCard title={text("partnersReport")}>
      {work.error ? <ApiErrorMessage error={work.error} /> : null}
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{text("partner")}</TableHead>
            <TableHead className="text-right">{text("worked")}</TableHead>
            <TableHead className="text-right">{text("daysToShip")}</TableHead>
            <TableHead className="text-right">{text("promisedDays")}</TableHead>
            <TableHead className="text-right">{text("lateShare")}</TableHead>
            <TableHead className="text-right">{text("withIssue")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody className="tabular-nums">
          {partnersOf(work.data ?? []).map((one) => (
            <TableRow key={one.id}>
              <TableCell>
                <nav.Link to={nav.toRecordDetail(PARTNERS, one.id)} className="hover:underline">
                  {byId.get(one.id)?.name ?? "…"}
                </nav.Link>
              </TableCell>
              <TableCell className="text-right">{one.work.toLocaleString(locale)}</TableCell>
              <TableCell className="text-right">{days(one.daysToShip)}</TableCell>
              <TableCell className="text-right">
                {days(byId.get(one.id)?.slaDays ?? undefined)}
              </TableCell>
              <TableCell className="text-right">{share(one.late, one.shipped)}</TableCell>
              <TableCell className="text-right">{share(one.issues, one.work)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <p className="mt-3 text-xs text-muted-foreground">{text("partnersReportHint")}</p>
    </SectionCard>
  );
}

function MostOrdered({ since, store }: { since: string; store?: string }) {
  const text = useText();
  const nav = useNavigationAdapter();
  const pieces = useAggregate("pod.order_lines", {
    groupBy: "variantId",
    metrics: ["sum:quantity"],
    timeField: "createdAt",
    since,
    // What was printed again was ordered once.
    filters: { storeId: store, again: "false" },
    limit: MOST,
  });
  const ids = (pieces.data ?? []).map((row) => String(row.group));
  const variants = useQuery({
    queryKey: ["records", VARIANTS, "report", ids],
    enabled: ids.length > 0,
    queryFn: () =>
      listRecords<Variant>(VARIANTS, {
        jql: oneOf("id", ids),
        limit: MOST,
        expand: ["productId"],
      }),
  });
  const byId = new Map(variants.data?.data.map((one) => [one.id, one]));
  const error = pieces.error ?? variants.error;
  return (
    <SectionCard title={text("mostOrdered")}>
      {error ? <ApiErrorMessage error={error} /> : null}
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{text("products")}</TableHead>
            <TableHead>SKU</TableHead>
            <TableHead className="text-right">{text("pieces")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody className="tabular-nums">
          {(pieces.data ?? []).map((row) => {
            const variant = byId.get(String(row.group));
            const product = variant?.expanded?.productId?.data as { title?: string } | undefined;
            const kind = [variant?.data.color, variant?.data.size].filter(Boolean).join(" / ");
            return (
              <TableRow key={String(row.group)}>
                <TableCell>
                  {variant ? (
                    <nav.Link
                      to={nav.toRecordDetail("pod.products", variant.data.productId)}
                      className="hover:underline"
                    >
                      {[product?.title, kind].filter(Boolean).join(" · ")}
                    </nav.Link>
                  ) : (
                    "…"
                  )}
                </TableCell>
                <TableCell>{variant?.data.sku}</TableCell>
                <TableCell className="text-right">{Number(row.sum_quantity ?? 0)}</TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
      <p className="mt-3 text-xs text-muted-foreground">{text("mostOrderedHint")}</p>
    </SectionCard>
  );
}
