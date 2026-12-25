import { toCsv } from "@metap/platform-ui";

/** Work of a partner that left it with a tracking number. */
export type Shipped = {
  id: string;
  /** The number of the order in the shop where the buyer ordered. */
  reference: string;
  title: string;
  carrier: string;
  trackingNumber: string;
  trackingUrl: string;
  shippedAt: string;
};
export type ShippedLine = { fulfillmentId: string; sku: string; quantity: number };

/** One row for each line. Only the parts of an order that were sent are in here, so an order can come twice. */
export function shippedFile(work: Shipped[], lines: ShippedLine[]): string {
  return toCsv([
    ["reference", "sku", "quantity", "carrier", "tracking_number", "tracking_url", "shipped_at"],
    ...work.flatMap((one) =>
      lines
        .filter((line) => line.fulfillmentId === one.id)
        .map((line) => [
          one.reference,
          line.sku,
          line.quantity,
          one.carrier,
          one.trackingNumber,
          one.trackingUrl,
          one.shippedAt.slice(0, 10),
        ]),
    ),
  ]);
}
