import { readCsv, toCsv } from "@metap/platform-ui";

/** What the action `sheet` answers. */
export type SheetWork = {
  id: string;
  orderId: string;
  partnerId: string;
  shipBy: string | null;
  customerName: string;
  address: {
    line1: string;
    line2: string;
    city: string;
    region: string;
    postalCode: string;
    country: string;
    phone: string;
  };
  lines: {
    sku: string;
    title: string;
    color: string;
    size: string;
    quantity: number;
    files: { side: string; url: string }[];
  }[];
};

const HEADINGS = [
  "reference",
  "ship_by",
  "name",
  "address1",
  "address2",
  "city",
  "region",
  "postal_code",
  "country",
  "phone",
  "sku",
  "product",
  "color",
  "size",
  "quantity",
  "print_files",
  // The partner fills these in and sends the file back.
  "carrier",
  "tracking_number",
  "tracking_url",
];

/** The file for a partner, with one row for each line. */
export function sheetFile(work: SheetWork[]): string {
  const rows = work.flatMap(({ address, ...one }) =>
    one.lines.map((line) => [
      one.id,
      one.shipBy?.slice(0, 10) ?? "",
      one.customerName,
      address.line1,
      address.line2,
      address.city,
      address.region,
      address.postalCode,
      address.country,
      address.phone,
      line.sku,
      line.title,
      line.color,
      line.size,
      line.quantity,
      line.files.map((file) => `${file.side}: ${file.url}`).join("\n"),
      "",
      "",
      "",
    ]),
  );
  return toCsv([HEADINGS, ...rows]);
}

export type Tracking = { id: string; carrier: string; trackingNumber: string; trackingUrl: string };

/** Whether a spreadsheet rounded a long number, such as 9.40011E+21. The real one is lost then. */
export function isRounded(trackingNumber: string): boolean {
  return /^\d([.,]\d+)?E\+\d+$/i.test(trackingNumber);
}

/** The tracking numbers in a file that a partner filled in, or null when it is another file. */
export function readTracking(file: string): Tracking[] | null {
  const { headings, rows } = readCsv(file);
  if (!headings.includes("reference") || !headings.includes("trackingnumber")) return null;
  const found = new Map<string, Tracking>();
  for (const row of rows) {
    const id = row.get("reference").toLowerCase();
    // An order with several lines has several rows. The number may be in one of them only.
    if (!id || found.has(id) || !row.get("tracking_number")) continue;
    found.set(id, {
      id,
      carrier: row.get("carrier"),
      trackingNumber: row.get("tracking_number"),
      trackingUrl: row.get("tracking_url"),
    });
  }
  return [...found.values()];
}
