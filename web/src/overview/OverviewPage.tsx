import {
  ApiErrorMessage,
  formatDateTime,
  listRecords,
  useAggregate,
  useCanAccessEntity,
  useHasRole,
  useLocale,
  useLocalStorage,
  useNavigationAdapter,
  useRecords,
  type ApiRecord,
} from "@metap/platform-ui";
import { buttonVariants, EmptyState, PageHeader, SectionCard, Select, StatTile } from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { formatMoney } from "../orders/money";
import { Value } from "../orders/parts";
import { useText } from "../useText";
import { countOf, daysOf, incomeOf, lateWork, startOf } from "./figures";
import { FirstSteps } from "./FirstSteps";
import { OrdersPerDay } from "./OrdersPerDay";

const ORDERS = "pod.orders";
const WORK = "pod.fulfillments";
const DAYS = 30;
const SHOWN = 5;
const ALL = "all";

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
  const [chosen, setChosen] = useLocalStorage<string>("podzone.overview.store", ALL);

  const { data: stores } = useRecords<{ name: string }>("pod.stores", {}, 100, true, {
    sort: "name",
  });
  // The store may be gone, or belong to another workspace.
  const store = stores?.some((one) => one.id === chosen) ? chosen : undefined;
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

  if (stores && !maySeeOrders && !isAdmin) return <EmptyState title={text("nothingForYou")} />;
  const error = orders.error ?? work.error ?? perDay.error ?? income.error ?? late.error;
  const anyOrder = (orders.data ?? []).length > 0;
  const lateCount = late.data?.page?.total ?? 0;

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-4 py-4">
      <PageHeader
        className="mb-0"
        title={text("overview")}
        actions={
          <>
            {stores && stores.length > 1 ? (
              <Select
                aria-label={text("stores")}
                options={[
                  { value: ALL, label: text("allStores") },
                  ...stores.map((one) => ({ value: one.id, label: one.data.name })),
                ]}
                value={store ?? ALL}
                onValueChange={(next) => next && setChosen(next)}
              />
            ) : null}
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
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <SectionCard title={text("ordersPerDay")}>
              {perDay.data ? (
                <OrdersPerDay
                  days={daysOf(perDay.data, DAYS, now)}
                  label={text("ordersPerDay")}
                  locale={locale}
                />
              ) : null}
            </SectionCard>
            <SectionCard title={text("income")}>
              <table className="w-full text-sm">
                <thead className="text-xs text-muted-foreground">
                  <tr>
                    <th className="py-2 text-left font-normal">{text("currency")}</th>
                    <th className="py-2 text-right font-normal">{text("orders")}</th>
                    <th className="py-2 text-right font-normal">{text("total")}</th>
                    <th className="py-2 text-right font-normal">{text("margin")}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border tabular-nums">
                  {incomeOf(income.data ?? []).map((row) => (
                    <tr key={row.currency}>
                      <td className="py-2">{row.currency}</td>
                      <td className="py-2 text-right">{row.orders}</td>
                      <td className="py-2 text-right font-medium">
                        {formatMoney(row.income, row.currency, locale)}
                      </td>
                      <td className="py-2 text-right">
                        {formatMoney(row.margin, row.currency, locale)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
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
  const tile = (
    <StatTile
      label={label}
      value={value}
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
