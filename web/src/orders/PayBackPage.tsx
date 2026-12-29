import {
  ApiErrorMessage,
  BatchResults,
  downloadCsv,
  formatAmount,
  toCsv,
  useAggregate,
  useAsyncAction,
  useCanAccessEntity,
  useInfiniteRecords,
  useLocale,
  useNavigationAdapter,
  useRecords,
  type ApiRecord,
} from "@metap/platform-ui";
import {
  Badge,
  Button,
  Checkbox,
  EmptyState,
  Input,
  PageHeader,
  SectionCard,
  Select,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  Tabs,
  TabsList,
  TabsTrigger,
} from "@metap/ui";
import { useState } from "react";
import { Loading } from "../Loading";
import { StoreChoice, useStores } from "../stores";
import { useText } from "../useText";
import { everyRecord } from "../everyRecord";
import { all as allOf, quoted } from "../jql";
import { Ask, PayBack, PaymentFields, usePayment } from "./Refund";
import {
  dayOf,
  dayText,
  openOf,
  payBackMany,
  REFUNDS,
  startOf,
  sumsOf,
  type Debt,
  type Owing,
  type Refused,
} from "./refund";

const ORDERS = "pod.orders";
const SHOWN = 100;

type Order = Owing & {
  title: string;
  customerName: string;
  reference?: string | null;
  paidWith?: string | null;
};

/** The buyers who still get money back, and what was paid. */
export function PayBackPage() {
  const text = useText();
  const mayWork = useCanAccessEntity(REFUNDS, "create");
  const [step, setStep] = useState("owed");
  if (!mayWork) return <EmptyState title={text("nothingForYou")} />;
  return (
    <div className="flex flex-col gap-4">
      <PageHeader className="mb-0" title={text("payBuyers")} description={text("payBuyersHint")} />
      <div className="flex flex-wrap items-center gap-3">
        <Tabs value={step} onValueChange={setStep}>
          <TabsList>
            <TabsTrigger value="owed">{text("toPay")}</TabsTrigger>
            <TabsTrigger value="paid">{text("paid")}</TabsTrigger>
          </TabsList>
        </Tabs>
        <StoreChoice />
      </div>
      {step === "owed" ? <Owed /> : <Paid />}
    </div>
  );
}

function Owed() {
  const text = useText();
  const { locale } = useLocale();
  const { stores, store } = useStores();
  // The one who waits longest comes first.
  const [sort, setSort] = useState("createdAt");
  const [chosen, setChosen] = useState<Set<string>>(new Set());
  const [refused, setRefused] = useState<Refused[]>([]);
  const { busy, run } = useAsyncAction();
  const filters = { refundStatus: "owed", storeId: store };
  const ready = stores !== undefined;
  const orders = useInfiniteRecords<Order>(ORDERS, filters, sort, SHOWN, ready);
  const sums = useAggregate(
    ORDERS,
    { groupBy: "currency", metrics: ["count", "sum:refund", "sum:refunded"], filters },
    ready,
  );
  const error = orders.error ?? sums.error;
  if (error) return <ApiErrorMessage error={error} />;
  if (!orders.data) return <Loading />;
  const shown = orders.data.pages.flatMap((page) => page.records);
  const picked = shown.filter(({ id }) => chosen.has(id));
  const total = (sums.data ?? []).reduce((all, row) => all + Number(row.count ?? 0), 0);
  const money = (all: { currency: string; open: number }[]) =>
    all.map(({ currency, open }) => formatAmount(open, locale, currency)).join(" · ");
  const ended = (results: Refused[]) => {
    setRefused(results);
    setChosen(new Set());
  };
  const all = (before?: string) =>
    everyRecord<Order>(
      ORDERS,
      allOf(
        `refundStatus = "owed"`,
        store && `storeId = ${quoted(store)}`,
        before && `createdAt < ${quoted(startOf(before))}`,
      ),
      undefined,
      "createdAt",
    );
  const results = <BatchResults entity={ORDERS} results={refused.map(asFailed)} />;
  if (shown.length === 0)
    return (
      <>
        <EmptyState title={text("nothingToPayBack")} />
        {results}
      </>
    );
  return (
    <>
      {results}
      <SectionCard
        title={text("ordersOwe", { number: String(total) })}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Select
              aria-label={text("order")}
              options={[
                { value: "createdAt", label: text("oldestFirst") },
                { value: "-createdAt", label: text("newestFirst") },
              ]}
              value={sort}
              onValueChange={(next) => next && setSort(next)}
            />
            <Button
              size="sm"
              variant="outline"
              loading={busy}
              onClick={() =>
                void run(async () =>
                  downloadCsv(`${text("payBuyers")} ${dayOf(new Date())}.csv`, fileOf(await all())),
                )
              }
            >
              {text("downloadSheet")}
            </Button>
            <MarkOld find={all} money={money} onEnd={ended} />
            {picked.length > 0 ? <MarkChosen orders={picked} money={money} onEnd={ended} /> : null}
          </div>
        }
      >
        <p className="mb-3 text-lg font-semibold tabular-nums">
          {money(
            (sums.data ?? []).map((row) => ({
              currency: String(row.group),
              open: openOf({
                refund: row.sum_refund as string,
                refunded: row.sum_refunded as string,
              }),
            })),
          )}
        </p>
        <div className="overflow-x-auto">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-10">
                  <Checkbox
                    aria-label={text("chooseAll")}
                    checked={picked.length === shown.length}
                    indeterminate={picked.length > 0 && picked.length < shown.length}
                    onCheckedChange={(checked) =>
                      setChosen(new Set(checked === true ? shown.map(({ id }) => id) : []))
                    }
                  />
                </TableHead>
                <TableHead>{text("order")}</TableHead>
                <TableHead>{text("buyer")}</TableHead>
                <TableHead>{text("placedOn")}</TableHead>
                <TableHead className="text-right">{text("sum")}</TableHead>
                <TableHead />
              </TableRow>
            </TableHeader>
            <TableBody>
              {shown.map(({ id, data, createdAt }) => (
                <TableRow key={id}>
                  <TableCell>
                    <Checkbox
                      aria-label={text("chooseOne", { name: nameOf(data) })}
                      checked={chosen.has(id)}
                      onCheckedChange={(checked) =>
                        setChosen((before) => {
                          const next = new Set(before);
                          if (checked === true) next.add(id);
                          else next.delete(id);
                          return next;
                        })
                      }
                    />
                  </TableCell>
                  <TableCell>
                    <OrderLink id={id} title={data.title} />
                    <span className="flex items-center gap-2 text-xs text-muted-foreground">
                      {data.reference ? `# ${data.reference.replace(/^#/, "")}` : null}
                      {data.paidWith === "mock" ? (
                        <Badge variant="warning-soft">{text("mockPayment")}</Badge>
                      ) : null}
                    </span>
                  </TableCell>
                  <TableCell>{data.customerName}</TableCell>
                  <TableCell>{new Date(createdAt).toLocaleDateString(locale)}</TableCell>
                  <TableCell className="text-right tabular-nums">
                    {formatAmount(openOf(data), locale, data.currency)}
                  </TableCell>
                  <TableCell className="text-right">
                    <PayBack order={id} owing={data} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
        {orders.hasNextPage ? (
          <Button
            className="mt-3"
            variant="outline"
            loading={orders.isFetchingNextPage}
            onClick={() => void orders.fetchNextPage()}
          >
            {text("showMore")}
          </Button>
        ) : null}
      </SectionCard>
    </>
  );
}

type Many = {
  money: (sums: { currency: string; open: number }[]) => string;
  onEnd: (refused: Refused[]) => void;
};

/** Notes one transfer for the orders that somebody ticked. */
function MarkChosen({ orders, money, onEnd }: Many & { orders: ApiRecord<Order>[] }) {
  const text = useText();
  const [payment, setPayment] = usePayment();
  const [done, setDone] = useState(0);
  const button = text("markChosen", { number: String(orders.length) });
  return (
    <Ask
      button={button}
      title={button}
      submit={text("markPaidBack")}
      ready={payment.paidOn !== ""}
      run={async () => onEnd(await payBackMany(orders.map(debtOf), payment, setDone))}
    >
      <p className="text-lg font-semibold tabular-nums">
        {money(sumsOf(orders.map(({ data }) => data)))}
      </p>
      <p className="text-sm text-muted-foreground">{text("markPaidBackHint")}</p>
      <PaymentFields payment={payment} onChange={setPayment} />
      <Progress done={done} of={orders.length} />
    </Ask>
  );
}

/** For orders from before podzone noted payments: all that are older than a day. */
function MarkOld({
  find,
  money,
  onEnd,
}: Many & { find: (before: string) => Promise<ApiRecord<Order>[]> }) {
  const text = useText();
  const { busy, run } = useAsyncAction();
  const [before, setBefore] = useState("");
  const [found, setFound] = useState<ApiRecord<Order>[]>();
  const [payment, setPayment] = usePayment();
  const [done, setDone] = useState(0);
  return (
    <Ask
      button={text("markOld")}
      title={text("markOld")}
      submit={text("markPaidBack")}
      outline
      ready={Boolean(found?.length) && payment.paidOn !== ""}
      run={async () => {
        const debts = (found ?? []).map(debtOf);
        // Whatever comes of it, the next try has to look again.
        try {
          onEnd(await payBackMany(debts, { ...payment, quiet: true }, setDone));
        } finally {
          setFound(undefined);
          setDone(0);
        }
      }}
    >
      <p className="text-sm text-muted-foreground">{text("markOldHint")}</p>
      <div className="flex items-end gap-2">
        <Input
          type="date"
          label={text("orderedBefore")}
          value={before}
          onChange={(event) => {
            setBefore(event.currentTarget.value);
            setFound(undefined);
          }}
        />
        <Button
          type="button"
          variant="outline"
          loading={busy}
          disabled={before === ""}
          onClick={() => void run(async () => setFound(await find(before)))}
        >
          {text("lookOld")}
        </Button>
      </div>
      {found ? (
        <p role="status" className="font-semibold tabular-nums">
          {found.length === 0
            ? text("nothingToPayBack")
            : `${text("ordersOwe", { number: String(found.length) })} · ${money(sumsOf(found.map(({ data }) => data)))}`}
        </p>
      ) : null}
      <PaymentFields payment={payment} onChange={setPayment} />
      <Progress done={done} of={found?.length ?? 0} />
    </Ask>
  );
}

/** Only for more than one request. */
function Progress({ done, of }: { done: number; of: number }) {
  const text = useText();
  if (done === 0 || done >= of) return null;
  return (
    <p role="status" className="text-sm tabular-nums">
      {text("markedOf", { done: String(done), number: String(of) })}
    </p>
  );
}

const nameOf = (order: Order) => `${order.title} · ${order.customerName}`;
const debtOf = ({ id, data }: ApiRecord<Order>): Debt => ({ id, name: nameOf(data), owing: data });
const asFailed = (one: Refused) => ({ ...one, failed: true });

/** The last payments. One that was taken back is on the page of its order only. */
function Paid() {
  const text = useText();
  const { locale } = useLocale();
  const { stores, store } = useStores();
  const { data: payments, error } = useRecords<{
    orderId: string;
    amount: string;
    currency: string;
    paidOn: string;
    reference?: string | null;
  }>(REFUNDS, { status: "paid", storeId: store }, SHOWN, stores !== undefined, {
    sort: "-createdAt",
  });
  if (error) return <ApiErrorMessage error={error} />;
  if (!payments) return <Loading />;
  if (payments.length === 0) return <EmptyState title={text("nothingToSettle")} />;
  return (
    <SectionCard title={text("paid")}>
      <div className="overflow-x-auto">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{text("order")}</TableHead>
              <TableHead>{text("paidOn")}</TableHead>
              <TableHead>{text("paymentNumber")}</TableHead>
              <TableHead className="text-right">{text("sum")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {payments.map(({ id, data, relatedDisplay }) => (
              <TableRow key={id}>
                <TableCell>
                  <OrderLink id={data.orderId} title={relatedDisplay?.orderId ?? "—"} />
                </TableCell>
                <TableCell>{dayText(data.paidOn, locale)}</TableCell>
                <TableCell>{data.reference ?? "—"}</TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatAmount(data.amount, locale, data.currency)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <More shown={payments.length} />
    </SectionCard>
  );
}

function OrderLink({ id, title }: { id: string; title: string }) {
  const nav = useNavigationAdapter();
  return (
    <nav.Link to={nav.toRecordDetail(ORDERS, id)} className="font-medium hover:underline">
      {title}
    </nav.Link>
  );
}

function More({ shown }: { shown: number }) {
  const text = useText();
  if (shown < SHOWN) return null;
  return (
    <p className="mt-3 text-xs text-muted-foreground">
      {text("tooMuchToSettle", { number: String(SHOWN) })}
    </p>
  );
}

const fileOf = (orders: ApiRecord<Order>[]) =>
  toCsv([
    ["order_id", "reference", "buyer", "amount", "currency"],
    ...orders.map(({ id, data }) => [
      id,
      data.reference ?? "",
      data.customerName,
      openOf(data),
      data.currency,
    ]),
  ]);
