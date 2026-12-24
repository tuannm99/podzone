import { plain, readTable, type Row } from "../csv";
import { BUYER_FIELDS, COUNTRIES, countryName, REQUIRED_BUYER_FIELDS, type Buyer } from "./draft";

/** Reads orders from a file of another shop. The rules of an order are on the server, see `place`. */

export const MOST_ORDERS = 500;
/** With the prefix it fits into the request id. */
const LONGEST_REFERENCE = 90;
/** The request id of an order from a file. The same reference makes no second order. */
export const REQUEST_PREFIX = "csv:";

export type Problem =
  | { kind: "missing"; what: string }
  | { kind: "badNumber"; what: string }
  | { kind: "badCountry"; what: string }
  | { kind: "differs"; what: string }
  | { kind: "unknownSku"; what: string }
  | { kind: "notOnSale"; what: string }
  | { kind: "currencies"; what: string }
  | { kind: "tooLong"; what: string }
  | { kind: "closed"; what: string };

export type ImportedOrder = {
  reference: string;
  /** The first line in the spreadsheet. */
  row: number;
  buyer: Buyer;
  /** Pieces of each SKU. */
  items: Map<string, number>;
  shippingCharged: number;
  discount: number;
  tax: number;
  /** What the file says, to compare. */
  total: number | null;
  currency: string;
  problems: Problem[];
};

type Column =
  | keyof Buyer
  | "reference"
  | "sku"
  | "quantity"
  | "shipping"
  | "discount"
  | "tax"
  | "total"
  | "currency";

const COLUMNS: Record<Column, string[]> = {
  reference: ["reference", "order_id", "order_number"],
  customerName: ["name", "ship_name", "customer_name"],
  email: ["email"],
  phone: ["phone", "ship_phone"],
  addressLine1: ["address1", "ship_address1", "street"],
  addressLine2: ["address2", "ship_address2"],
  city: ["city", "ship_city"],
  region: ["region", "state", "province", "ship_state"],
  postalCode: ["postal_code", "zip", "zipcode", "ship_zipcode", "ship_zip"],
  country: ["country", "ship_country"],
  sku: ["sku"],
  quantity: ["quantity"],
  shipping: ["shipping"],
  discount: ["discount", "discount_amount"],
  tax: ["tax", "taxes"],
  total: ["total"],
  currency: ["currency"],
};

/** An export of Shopify. There, Name is the number of the order. */
const SHOPIFY: Record<Column, string[]> = {
  ...COLUMNS,
  reference: ["Name"],
  customerName: ["Shipping Name"],
  phone: ["Shipping Phone", "Phone"],
  addressLine1: ["Shipping Address1", "Shipping Street"],
  addressLine2: ["Shipping Address2"],
  city: ["Shipping City"],
  region: ["Shipping Province"],
  postalCode: ["Shipping Zip"],
  country: ["Shipping Country"],
  sku: ["Lineitem sku"],
  quantity: ["Lineitem quantity"],
};

/** Why a file is not one with orders. */
export type Refusal = "notOrders" | "isWorkSheet" | "tooManyOrders";

export function readOrders(file: string): ImportedOrder[] | Refusal {
  const { headings, rows } = readTable(file);
  // It has nearly the same columns, and would order everything again.
  if (headings.includes(plain("print_files"))) return "isWorkSheet";
  const columns = headings.includes(plain("Lineitem sku")) ? SHOPIFY : COLUMNS;
  const has = (column: Column) => columns[column].some((name) => headings.includes(plain(name)));
  if (rows.length === 0 || !has("reference") || !has("sku") || !has("quantity")) return "notOrders";

  const groups = new Map<string, Row[]>();
  for (const row of rows) {
    const reference = row.get(...columns.reference);
    // A row without a reference is an order of its own, so that its problem is shown.
    const key = reference || `row ${row.number}`;
    groups.set(key, [...(groups.get(key) ?? []), row]);
  }
  if (groups.size > MOST_ORDERS) return "tooManyOrders";
  return [...groups.values()].map((group) => readOrder(group, columns));
}

function readOrder(rows: Row[], columns: Record<Column, string[]>): ImportedOrder {
  const problems: Problem[] = [];
  /** The first row that says it. Another row must not say something else. */
  const once = (column: Column) => {
    const values = [...new Set(rows.map((row) => row.get(...columns[column])).filter(Boolean))];
    if (values.length > 1) problems.push({ kind: "differs", what: columns[column][0]! });
    return values[0] ?? "";
  };
  const amount = (column: Column) => {
    const written = once(column);
    const value = written ? readAmount(written) : 0;
    if (value === null) problems.push({ kind: "badNumber", what: written });
    return value ?? 0;
  };

  const reference = once("reference");
  if (!reference) problems.push({ kind: "missing", what: columns.reference[0]! });
  if (reference.length > LONGEST_REFERENCE) problems.push({ kind: "tooLong", what: reference });

  const buyer = Object.fromEntries(BUYER_FIELDS.map((field) => [field, once(field)])) as Buyer;
  for (const field of REQUIRED_BUYER_FIELDS) {
    if (!buyer[field]) problems.push({ kind: "missing", what: columns[field][0]! });
  }
  const country = readCountry(buyer.country);
  if (buyer.country && !country) problems.push({ kind: "badCountry", what: buyer.country });
  buyer.country = country ?? "";

  const items = new Map<string, number>();
  for (const row of rows) {
    // SKUs are kept in upper case.
    const sku = row.get(...columns.sku).toUpperCase();
    const written = row.get(...columns.quantity);
    if (!sku) {
      problems.push({ kind: "missing", what: columns.sku[0]! });
    } else if (!/^\d{1,5}$/.test(written) || Number(written) === 0) {
      problems.push({ kind: "badNumber", what: written || columns.quantity[0]! });
    } else {
      items.set(sku, (items.get(sku) ?? 0) + Number(written));
    }
  }

  const closed = [
    rows.some((row) => row.get("Cancelled at")) ? "cancelled" : "",
    ...rows.map((row) => row.get("Financial Status").toLowerCase()),
    ...rows.map((row) => row.get("Fulfillment Status").toLowerCase()),
  ].find((status) => ["cancelled", "refunded", "voided", "fulfilled"].includes(status));
  if (closed) problems.push({ kind: "closed", what: closed });

  return {
    reference,
    row: rows[0]!.number,
    buyer,
    items,
    shippingCharged: amount("shipping"),
    discount: amount("discount"),
    tax: amount("tax"),
    total: rows.some((row) => row.get(...columns.total)) ? amount("total") : null,
    currency: once("currency").toUpperCase(),
    problems,
  };
}

/** An amount as people and spreadsheets write it, or null. */
export function readAmount(written: string): number | null {
  let digits = written.replace(/[\s\u00A0\p{Sc}]|^[A-Z]{3}|[A-Z]{3}$/gu, "");
  const comma = digits.lastIndexOf(",");
  const point = digits.lastIndexOf(".");
  // With both, the last one starts the decimals. One comma does so before one or two digits.
  const decimal = comma > point && (point >= 0 || /^\d*,\d{1,2}$/.test(digits)) ? "," : ".";
  digits = digits.replaceAll(decimal === "," ? "." : ",", "").replace(decimal, ".");
  return /^\d+(\.\d{1,4})?$|^\.\d{1,4}$/.test(digits) ? Number(digits) : null;
}

const NAMES = new Map([
  ["usa", "US"],
  ["unitedstatesofamerica", "US"],
  ["uk", "GB"],
  ["greatbritain", "GB"],
  ["england", "GB"],
  ...["vi", "en"].flatMap((locale) =>
    COUNTRIES.map((code) => [plain(countryName(code, locale)), code] as [string, string]),
  ),
]);

/** The code of a country that is written as a code or a name. */
export function readCountry(written: string): string | undefined {
  const code = written.toUpperCase();
  return COUNTRIES.includes(code) ? code : NAMES.get(plain(written));
}

/** A variant that can be ordered, by its SKU. */
export type Sold = {
  id: string;
  title: string;
  price: number;
  currency: string;
  /** Whether it and its product are active. */
  onSale: boolean;
};

/** What is wrong once the variants are known. */
export function checkItems(order: ImportedOrder, sold: Map<string, Sold>): Problem[] {
  const problems = [...order.problems];
  const currencies = new Set(order.currency ? [order.currency] : []);
  for (const sku of order.items.keys()) {
    const variant = sold.get(sku);
    if (!variant) problems.push({ kind: "unknownSku", what: sku });
    else if (!variant.onSale) problems.push({ kind: "notOnSale", what: sku });
    else currencies.add(variant.currency);
  }
  if (currencies.size > 1) problems.push({ kind: "currencies", what: [...currencies].join(", ") });
  return problems;
}

/** What the buyer pays with the prices here. */
export function totalHere(order: ImportedOrder, sold: Map<string, Sold>): number {
  let total = order.shippingCharged + order.tax - order.discount;
  for (const [sku, quantity] of order.items) total += quantity * (sold.get(sku)?.price ?? 0);
  return Math.round(total * 100) / 100;
}

/** What the action `place` takes. */
export function toRequest(order: ImportedOrder, sold: Map<string, Sold>, storeId: string) {
  return {
    storeId,
    requestId: REQUEST_PREFIX + order.reference,
    ...order.buyer,
    lines: [...order.items].map(([sku, quantity]) => ({ variantId: sold.get(sku)!.id, quantity })),
    shippingCharged: order.shippingCharged,
    discount: order.discount,
    tax: order.tax,
  };
}

/** An empty file with the columns, and one order as an example. */
export const EXAMPLE = [
  [
    "reference",
    "name",
    "email",
    "phone",
    "address1",
    "address2",
    "city",
    "region",
    "postal_code",
    "country",
    "sku",
    "quantity",
    "shipping",
    "discount",
    "tax",
  ],
  [
    "1001",
    "Alex Doe",
    "alex@example.com",
    "",
    "1 Main St",
    "",
    "Austin",
    "TX",
    "78701",
    "US",
    "TEE-BLACK-M",
    "2",
    "5",
    "0",
    "0",
  ],
  ["1001", "", "", "", "", "", "", "", "", "", "MUG-1", "1", "", "", ""],
];
