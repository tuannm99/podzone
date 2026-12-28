import {
  BackLink,
  ApiErrorMessage,
  AuditTrail,
  formatDateTime,
  useCanAccessEntity,
  useLocale,
  useNavigationAdapter,
  useRecord,
  useRecords,
  type ApiRecord,
  formatAmount,
  type Amount,
} from "@metap/platform-ui";
import {
  Badge,
  buttonVariants,
  PageHeader,
  SectionCard,
  StatTile,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@metap/ui";
import { Loading } from "../Loading";
import { useText } from "../useText";
import { countryName } from "./draft";
import { CancelOrder } from "./CancelOrder";
import { Contact } from "./Contact";
import { Notes } from "./Notes";
import { Refund } from "./Refund";
import { ShareOrder } from "./ShareOrder";
import { Facts, Lines, Value } from "./parts";

const ORDERS = "pod.orders";
const WORK = "pod.fulfillments";

export function OrderPage({ id }: { id: string }) {
  const text = useText();
  const { locale } = useLocale();
  const nav = useNavigationAdapter();
  const { data: order, error } = useRecord(ORDERS, id);
  const { data: parts = [] } = useRecords(WORK, { orderId: id }, 100);
  const mayOrder = useCanAccessEntity(ORDERS, "create");
  if (error) return <ApiErrorMessage error={error} />;
  if (!order) return <Loading />;

  const currency = String(order.data.currency);
  const mayCancel =
    order.capabilities.canUpdate &&
    parts.some((part) => part.data.status !== "cancelled") &&
    parts.every((part) => !["in_production", "shipped"].includes(String(part.data.status)));
  const money = (name: string) => formatAmount(order.data[name] as Amount, locale, currency);
  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        back={<BackLink to={nav.toRecordList(ORDERS)}>{text("orders")}</BackLink>}
        className="mb-0"
        title={String(order.data.title)}
        description={[
          order.data.customerName,
          countryName(String(order.data.country), locale),
          formatDateTime(order.createdAt, locale),
          order.data.reference && `# ${String(order.data.reference).replace(/^#/, "")}`,
        ]
          .filter(Boolean)
          .join(" · ")}
        status={
          <>
            <Value entity={ORDERS} record={order} field="status" />
            {order.data.paidWith === "mock" ? (
              <Badge variant="warning-soft">{text("mockPayment")}</Badge>
            ) : null}
          </>
        }
        actions={
          <>
            {mayOrder ? (
              <nav.Link
                to={`${nav.toNewRecord(ORDERS)}?again=${id}`}
                className={buttonVariants({ variant: "outline" })}
              >
                {text("orderAgain")}
              </nav.Link>
            ) : null}
            {order.capabilities.canUpdate ? (
              <ShareOrder id={id} shareKey={String(order.data.shareKey ?? "")} />
            ) : null}
            {mayCancel ? <CancelOrder id={id} /> : null}
          </>
        }
      />
      <div className="grid grid-cols-2 gap-4 sm:grid-cols-3">
        <StatTile label={text("total")} value={money("total")} />
        <StatTile
          label={text("margin")}
          value={money("margin")}
          tone={Number(order.data.margin ?? 0) < 0 ? "danger" : "default"}
          hint={order.data.margin == null ? text("marginUnknown") : undefined}
        />
        <StatTile label={text("pieces")} value={String(order.data.pieces)} />
      </div>
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-3">
        <div className="flex min-w-0 flex-col gap-4 lg:col-span-2">
          <SectionCard title={text("lines")}>
            <Lines by="orderId" id={id} currency={currency} />
          </SectionCard>
          <Work parts={parts} currency={currency} />
          <Notes order={order} />
          <SectionCard title={text("history")}>
            <AuditTrail entityName={ORDERS} recordId={id} />
          </SectionCard>
        </div>
        <div className="flex min-w-0 flex-col gap-4">
          <SectionCard title={text("amounts")}>
            <Facts
              entity={ORDERS}
              record={order}
              fields={[
                "subtotal",
                "discount",
                "shippingCharged",
                "tax",
                "total",
                ...(Number(order.data.refund ?? 0) > 0 ? ["refund"] : []),
                "storeId",
              ]}
            />
          </SectionCard>
          <Refund order={order} />
          <Contact order={order} parts={parts} />
        </div>
      </div>
    </div>
  );
}

/** What each partner does for the order. */
function Work({ parts, currency }: { parts: ApiRecord[]; currency: string }) {
  const text = useText();
  const { locale } = useLocale();
  const nav = useNavigationAdapter();
  return (
    <SectionCard title={text("fulfillments")}>
      <div className="overflow-x-auto">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{text("partner")}</TableHead>
              <TableHead>{text("products")}</TableHead>
              <TableHead>{text("status")}</TableHead>
              <TableHead>{text("issue")}</TableHead>
              <TableHead>{text("shipment")}</TableHead>
              <TableHead className="text-right">{text("margin")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {parts.map((part) => (
              <TableRow key={part.id}>
                <TableCell>
                  <nav.Link
                    to={nav.toRecordDetail(WORK, part.id)}
                    className="font-medium hover:underline"
                  >
                    {part.relatedDisplay?.partnerId ?? text("nobodyYet")}
                  </nav.Link>
                </TableCell>
                <TableCell>{String(part.data.title)}</TableCell>
                <TableCell>
                  <Value entity={WORK} record={part} field="status" />
                </TableCell>
                <TableCell>
                  <Value entity={WORK} record={part} field="issueStatus" />
                </TableCell>
                <TableCell>
                  <Value entity={WORK} record={part} field="shipmentStatus" />
                </TableCell>
                <TableCell className="text-right">
                  {formatAmount(part.data.margin as Amount, locale, currency)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </SectionCard>
  );
}
