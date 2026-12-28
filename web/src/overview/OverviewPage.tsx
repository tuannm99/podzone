import {
  ApiErrorMessage,
  formatDateTime,
  listRecords,
  useAggregate,
  useCanAccessEntity,
  useHasRole,
  useLocale,
  useNavigationAdapter,
  useRecords,
  type ApiRecord,
  formatAmount,
} from "@metap/platform-ui";
import {
  ColumnChart,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  Alert,
  buttonVariants,
  EmptyState,
  PageHeader,
  SectionCard,
  StatTile,
} from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { Value } from "../orders/parts";
import { StoreChoice, useStores } from "../stores";
import { useText } from "../useText";
import { countOf, daysOf, incomeOf, lateWork, startOf } from "./figures";
import { FirstSteps } from "./FirstSteps";
import { PartnersToAsk } from "./PartnersToAsk";

const ORDERS = "pod.orders";
const WORK = "pod.fulfillments";
const DAYS = 30;
const SHOWN = 5;

/** The first page: what needs somebody now, and how the last days went. */
export function OverviewPage() {
  const text = useText();
  const { locale } = useLocale();
  const nav = useNavigationAdapter();
  const isAdmin = useHasRole("admin");
  const maySeeOrders = useCanAccessEntity(ORDERS);
  const mayOrder = useCanAccessEntity(ORDERS, "create");
  // One moment for all questions, so that they are asked once.
  const [now] = useState(() => new Date());
  const { stores, store } = useStores();
  const filters = { storeId: store };
  const ready = maySeeOrders && stores !== undefined;
  const orders = useAggregate(ORDERS, { groupBy: "status", filters }, ready);
  const work = useAggregate(WORK, { groupBy: "status", filters }, ready);
  const since = startOf(DAYS, now);
  const perDay = useAggregate(
    ORDERS,
    { bucket: "day", timeField: "createdAt", since, filters, limit: DAYS + 1 },
    ready,
  );
  const income = useAggregate(
    ORDERS,
    {
      groupBy: "currency",
      metrics: ["count", "sum:total", "sum:refund", "sum:margin"],
      since,
      filters,
    },
    ready,
  );
  const late = useQuery({
    queryKey: ["records", WORK, "late", store, now.toISOString()],
    enabled: ready,
    queryFn: () =>
      listRecords(WORK, {
        jql: `${lateWork(store, now)} ORDER BY shipBy ASC`,
        limit: SHOWN,
        withTotal: true,
      }),
  });
  const attention = useRecords(ORDERS, { ...filters, status: "needs_attention" }, SHOWN, ready, {
    sort: "createdAt",
  });

  const maySeeCheckouts = useCanAccessEntity("pod.checkouts");
  const stuck = useAggregate(
    "pod.checkouts",
    { groupBy: "status", filters: { ...filters, status: "stuck" } },
    stores !== undefined && maySeeCheckouts,
  );
  const mayPayBack = useCanAccessEntity("pod.refunds", "create");
  const owed = useAggregate(
    ORDERS,
    { groupBy: "refundStatus", filters: { ...filters, refundStatus: "owed" } },
    ready && mayPayBack,
  );
  const owedCount = countOf(owed.data, "owed");
  const stuckCount = countOf(stuck.data, "stuck");

  if (stores && !maySeeOrders && !isAdmin) return <EmptyState title={text("nothingForYou")} />;
  const error = orders.error ?? work.error ?? perDay.error ?? income.error ?? late.error;
  const anyOrder = (orders.data ?? []).length > 0;
  const lateCount = late.data?.page?.total ?? 0;

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        className="mb-0"
        title={text("overview")}
        actions={
          <>
            <StoreChoice />
            {mayOrder && anyOrder ? (
              <nav.Link
                to={nav.toNewRecord(ORDERS)}
                className={buttonVariants({ variant: "default" })}
              >
                {text("newOrder")}
              </nav.Link>
            ) : null}
          </>
        }
      />
      {error ? <ApiErrorMessage error={error} /> : null}
      {stuckCount > 0 ? (
        <Alert variant="destructive">
          {text("stuckCheckouts", { number: String(stuckCount) })}{" "}
          <nav.Link
            to={`${nav.toRecordList("pod.checkouts")}?status=stuck`}
            className="font-medium underline"
          >
            {text("look")}
          </nav.Link>
        </Alert>
      ) : null}
      {owedCount > 0 ? (
        <Alert>
          {text("owedAlert", { number: String(owedCount) })}{" "}
          <nav.Link to="/pay-back" className="font-medium underline">
            {text("look")}
          </nav.Link>
        </Alert>
      ) : null}
      {orders.data && !anyOrder ? <FirstSteps /> : null}
      {anyOrder ? (
        <>
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            <Tile
              label={text("needAttention")}
              value={countOf(orders.data, "needs_attention")}
              tone="danger"
              to={`${nav.toRecordList(ORDERS)}?status=needs_attention`}
            />
            <Tile label={text("late")} value={lateCount} tone="danger" loading={late.isLoading} />
            <Tile
              label={text("toStart")}
              value={countOf(work.data, "queued")}
              to={`${nav.toRecordList(WORK)}?status=queued`}
            />
            <Tile
              label={text("inProduction")}
              value={countOf(work.data, "in_production")}
              to={`${nav.toRecordList(WORK)}?status=in_production`}
            />
          </div>
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <Waiting
              title={text("needAttention")}
              empty={text("nothingWaits")}
              entity={ORDERS}
              records={attention.data}
              when={(record) => formatDateTime(record.createdAt, locale)}
            />
            <Waiting
              title={text("late")}
              empty={text("nothingLate")}
              entity={WORK}
              records={late.data?.data}
              when={(record) => formatDateTime(String(record.data.shipBy), locale)}
            />
          </div>
          <PartnersToAsk store={store} now={now} />
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <SectionCard title={text("ordersPerDay")}>
              {perDay.data ? (
                <ColumnChart
                  data={daysOf(perDay.data, DAYS, now).map(({ day, orders }) => ({
                    key: day,
                    label: new Date(`${day}T00:00:00Z`).toLocaleDateString(locale, {
                      day: "numeric",
                      month: "short",
                      timeZone: "UTC",
                    }),
                    value: orders,
                    shown: orders.toLocaleString(locale),
                  }))}
                  ariaLabel={text("ordersPerDay")}
                  formatValue={(value) => value.toLocaleString(locale)}
                />
              ) : null}
            </SectionCard>
            <SectionCard title={text("income")}>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{text("currency")}</TableHead>
                    <TableHead className="text-right">{text("orders")}</TableHead>
                    <TableHead className="text-right">{text("total")}</TableHead>
                    <TableHead className="text-right">{text("margin")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {incomeOf(income.data ?? []).map((row) => (
                    <TableRow key={row.currency}>
                      <TableCell>{row.currency}</TableCell>
                      <TableCell className="text-right">
                        {row.orders.toLocaleString(locale)}
                      </TableCell>
                      <TableCell className="text-right font-medium">
                        {formatAmount(row.income, locale, row.currency)}
                      </TableCell>
                      <TableCell className="text-right">
                        {formatAmount(row.margin, locale, row.currency)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
              <p className="mt-3 text-xs text-muted-foreground">{text("incomeHint")}</p>
            </SectionCard>
          </div>
        </>
      ) : null}
    </div>
  );
}

function Tile({
  label,
  value,
  tone,
  to,
  loading,
}: {
  label: string;
  value: number;
  tone?: "danger";
  to?: string;
  loading?: boolean;
}) {
  const { Link } = useNavigationAdapter();
  const { locale } = useLocale();
  const tile = (
    <StatTile
      label={label}
      value={value.toLocaleString(locale)}
      tone={value > 0 ? tone : undefined}
      loading={loading}
      className={to ? "h-full transition-colors hover:bg-muted" : "h-full"}
    />
  );
  return to ? <Link to={to}>{tile}</Link> : tile;
}

/** The first few records that wait for somebody. */
function Waiting({
  title,
  empty,
  entity,
  records,
  when,
}: {
  title: string;
  empty: string;
  entity: string;
  records: ApiRecord[] | undefined;
  when: (record: ApiRecord) => ReactNode;
}) {
  const nav = useNavigationAdapter();
  return (
    <SectionCard title={title}>
      {records?.length === 0 ? <p className="text-sm text-muted-foreground">{empty}</p> : null}
      <ul className="flex flex-col divide-y divide-border">
        {records?.map((record) => (
          <li key={record.id} className="flex items-center justify-between gap-3 py-2 text-sm">
            <div className="min-w-0">
              <nav.Link
                to={nav.toRecordDetail(entity, record.id)}
                className="block truncate font-medium hover:underline"
              >
                {String(record.data.title)}
              </nav.Link>
              <span className="text-xs text-muted-foreground">
                {String(record.data.customerName)} · {when(record)}
              </span>
            </div>
            <span className="shrink-0">
              <Value entity={entity} record={record} field="status" />
            </span>
          </li>
        ))}
      </ul>
    </SectionCard>
  );
}
