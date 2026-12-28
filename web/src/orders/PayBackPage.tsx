import {
  ApiErrorMessage,
  downloadCsv,
  formatAmount,
  toCsv,
  useAggregate,
  useCanAccessEntity,
  useLocale,
  useNavigationAdapter,
  useRecords,
  type ApiRecord,
} from "@metap/platform-ui";
import {
  Badge,
  Button,
  EmptyState,
  PageHeader,
  SectionCard,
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
import { PayBack } from "./Refund";
import { dayOf, dayText, openOf, REFUNDS, type Owing } from "./refund";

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
  const filters = { refundStatus: "owed", storeId: store };
  const ready = stores !== undefined;
  // The one who waits longest comes first.
  const orders = useRecords<Order>(ORDERS, filters, SHOWN, ready, { sort: "createdAt" });
  const sums = useAggregate(
    ORDERS,
    { groupBy: "currency", metrics: ["count", "sum:refund", "sum:refunded"], filters },
    ready,
  );
  const error = orders.error ?? sums.error;
  if (error) return <ApiErrorMessage error={error} />;
  if (!orders.data) return <Loading />;
  if (orders.data.length === 0) return <EmptyState title={text("nothingToPayBack")} />;
  const total = (sums.data ?? []).reduce((all, row) => all + Number(row.count ?? 0), 0);
  return (
    <SectionCard
      title={text("ordersOwe", { number: String(total) })}
      actions={
        <Button
          size="sm"
          variant="outline"
          onClick={() =>
            downloadCsv(`${text("payBuyers")} ${dayOf(new Date())}.csv`, fileOf(orders.data))
          }
        >
          {text("downloadSheet")}
        </Button>
      }
    >
      <p className="mb-3 text-lg font-semibold tabular-nums">
        {(sums.data ?? [])
          .map((row) =>
            formatAmount(
              openOf({ refund: row.sum_refund as string, refunded: row.sum_refunded as string }),
              locale,
              String(row.group),
            ),
          )
          .join(" · ")}
      </p>
      <div className="overflow-x-auto">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{text("order")}</TableHead>
              <TableHead>{text("buyer")}</TableHead>
              <TableHead className="text-right">{text("sum")}</TableHead>
              <TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {orders.data.map(({ id, data }) => (
              <TableRow key={id}>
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
      <More shown={orders.data.length} />
    </SectionCard>
  );
}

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
