import { useLocale } from "@metap/platform-ui";
import { Badge, buttonVariants, SectionCard } from "@metap/ui";
import { useEffect } from "react";
import { useParams } from "react-router-dom";
import { Loading } from "../Loading";
import { dayText } from "../orders/refund";
import { useText } from "../useText";
import { Closed, Frame, usePublic, useTitle } from "./public";

type Parcel = {
  status: "preparing" | "making" | "sent" | "delivered" | "cancelled";
  carrier: string;
  trackingNumber: string;
  trackingUrl: string;
  sentAt: string | null;
  deliveredAt: string | null;
  /** Printed once more for the buyer. */
  again: boolean;
  lines: { title: string; color: string; size: string; quantity: number }[];
};

type Order = {
  store: string;
  reference: string;
  orderedAt: string;
  parcels: Parcel[];
  refund: { status: "owed" | "paid"; paidOn: string | null } | null;
};

const WORDS = {
  preparing: "parcelPreparing",
  making: "parcelMaking",
  sent: "parcelSent",
  delivered: "parcelDelivered",
  cancelled: "parcelCancelled",
} as const;

const TONES = {
  preparing: "secondary",
  making: "secondary",
  sent: "info-soft",
  delivered: "success-soft",
  cancelled: "outline",
} as const;

/** Where a buyer follows an order. Whoever has the link sees it, so it says nothing about the buyer. */
export function OrderStatusPage() {
  const text = useText();
  const { locale } = useLocale();
  const { key = "" } = useParams();
  const { data: order, error } = usePublic<Order>(`/orders/${encodeURIComponent(key)}`);
  useTitle(order && `${text("yourOrder")} ${order.reference} · ${order.store}`);
  useHidden();
  if (error) return <Closed error={error} unknown={text("noOrder")} />;
  if (!order) return <Loading />;

  const date = (at: string) =>
    new Date(at).toLocaleDateString(locale, { day: "numeric", month: "long", year: "numeric" });
  return (
    <Frame narrow>
      <header className="flex flex-col gap-2">
        <p className="text-sm text-muted-foreground">{order.store}</p>
        <h1 className="text-2xl font-semibold tracking-tight">
          {text("yourOrder")} {order.reference}
        </h1>
        <p className="text-muted-foreground">
          {text("orderedOn", { date: date(order.orderedAt) })}
          {order.parcels.length > 1
            ? ` · ${text("inParcels", { number: String(order.parcels.length) })}`
            : null}
        </p>
        {order.refund ? (
          <p className="font-medium">
            {order.refund.status === "paid"
              ? text("refundPaid", { date: dayText(order.refund.paidOn ?? "", locale, "long") })
              : text("refundOwed")}
          </p>
        ) : null}
      </header>
      {order.parcels.map((parcel, index) => (
        <SectionCard
          key={index}
          title={[
            order.parcels.length > 1
              ? text("parcelNumber", { number: String(index + 1) })
              : text("yourParcel"),
            parcel.again && text("sentAgain"),
          ]
            .filter(Boolean)
            .join(" · ")}
          actions={<Badge variant={TONES[parcel.status]}>{text(WORDS[parcel.status])}</Badge>}
        >
          <div className="flex flex-col gap-4">
            <ul className="flex flex-col gap-1">
              {parcel.lines.map((line, at) => (
                <li key={at} className="flex justify-between gap-4">
                  <span>
                    {line.title}
                    <span className="text-muted-foreground">
                      {[line.color, line.size].filter(Boolean).map((one) => ` · ${one}`)}
                    </span>
                  </span>
                  <span className="tabular-nums">× {line.quantity}</span>
                </li>
              ))}
            </ul>
            <p className="text-sm text-muted-foreground empty:hidden">
              {[
                parcel.deliveredAt
                  ? text("deliveredOn", { date: date(parcel.deliveredAt) })
                  : parcel.sentAt && text("sentOn", { date: date(parcel.sentAt) }),
                parcel.carrier,
                parcel.trackingNumber,
              ]
                .filter(Boolean)
                .join(" · ")}
            </p>
            {parcel.trackingUrl ? (
              <a
                href={parcel.trackingUrl}
                target="_blank"
                rel="noreferrer"
                className={`self-start ${buttonVariants({ variant: "outline", size: "sm" })}`}
              >
                {text("followParcel")}
              </a>
            ) : null}
          </div>
        </SectionCard>
      ))}
    </Frame>
  );
}

/** Keeps the page out of search engines when somebody posts the link. */
function useHidden() {
  useEffect(() => {
    const robots = document.createElement("meta");
    robots.name = "robots";
    robots.content = "noindex";
    document.head.append(robots);
    return () => robots.remove();
  }, []);
}
