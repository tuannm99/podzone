import { plain, readAmount, readTable, type Row } from "../csv";
import { MOST_VARIANTS, newVariants, plainSku, type Pair } from "./variants";

/** Reads products from a file of another shop. The rules of a product are on the server. */

export const MOST_PRODUCTS = 300;
const LONGEST = { title: 200, productType: 64, sku: 64, color: 64, size: 64, description: 5000 };

/** As in internal/podzone/domain/money. */
export const CURRENCIES = ["USD", "EUR", "GBP", "AUD", "CAD", "NZD", "SGD", "JPY", "VND"];

export type Problem = {
  kind:
    "missing" | "badNumber" | "tooLong" | "twice" | "option" | "tooMany" | "elsewhere" | "currency";
  what: string;
};

export type FileVariant = Pair & {
  /** Empty when the file has none. */
  sku: string;
  /** Null when the file says nothing. That is unknown, and not free. */
  baseCost: number | null;
  retailPrice: number | null;
};

export type FileProduct = {
  /** The first line in the spreadsheet. */
  row: number;
  title: string;
  description: string;
  productType: string;
  variants: FileVariant[];
  problems: Problem[];
};

type Column = "group" | "title" | "description" | "productType" | "sku" | "price" | "cost";

const COLUMNS: Record<Column, string[]> = {
  group: ["product", "title"],
  title: ["product", "title"],
  description: ["description"],
  productType: ["product_type", "type"],
  sku: ["sku"],
  price: ["price"],
  cost: ["cost"],
};

/** An export of Shopify. Only the first row of a product has its title. */
const SHOPIFY: Record<Column, string[]> = {
  group: ["Handle"],
  title: ["Title"],
  description: ["Body (HTML)"],
  productType: ["Type"],
  sku: ["Variant SKU"],
  price: ["Variant Price"],
  cost: ["Cost per item"],
};

const COLOR = new Set(["color", "colour", "colors", "màu", "màusắc"]);
const SIZE = new Set(["size", "sizes", "kíchthước", "kíchcỡ", "cỡ"]);

export type Refusal = "notProducts" | "tooManyProducts";

/** `kind` is the type of the products whose rows name none. */
export function readProducts(file: string, kind: string): FileProduct[] | Refusal {
  const { headings, rows } = readTable(file);
  const shopify = headings.includes(plain("Handle"));
  const columns = shopify ? SHOPIFY : COLUMNS;
  const has = (column: Column) => columns[column].some((name) => headings.includes(plain(name)));
  if (rows.length === 0 || !has("group") || !(has("sku") || has("price"))) return "notProducts";

  const groups = new Map<string, Row[]>();
  for (const row of rows) {
    const key = row.get(...columns.group) || `row ${row.number}`;
    groups.set(key, [...(groups.get(key) ?? []), row]);
  }
  if (groups.size > MOST_PRODUCTS) return "tooManyProducts";
  const products = [...groups.values()].map((group) => readProduct(group, columns, shopify, kind));
  nameSkusThatAreThereTwice(products);
  return products;
}

function readProduct(
  rows: Row[],
  columns: Record<Column, string[]>,
  shopify: boolean,
  kind: string,
): FileProduct {
  const problems: Problem[] = [];
  const first = (column: Column) =>
    rows.map((row) => row.get(...columns[column])).find(Boolean) ?? "";
  const written = first("description");
  const product = {
    row: rows[0]!.number,
    title: first("title"),
    description: (shopify ? textOf(written) : written).slice(0, LONGEST.description),
    productType: (first("productType") || kind).trim().toLowerCase(),
  };
  if (!product.title) problems.push({ kind: "missing", what: columns.title.at(-1)! });
  if (!product.productType) problems.push({ kind: "missing", what: columns.productType[0]! });
  for (const field of ["title", "productType"] as const) {
    if (product[field].length > LONGEST[field]) problems.push({ kind: "tooLong", what: field });
  }

  const pairOf = shopify ? shopifyPairs(rows, problems) : givenPair;
  const amount = (row: Row, column: "price" | "cost") => {
    const value = row.get(...columns[column]);
    if (!value) return null;
    const read = readAmount(value);
    if (read === null) problems.push({ kind: "badNumber", what: value });
    return read;
  };
  const variants: FileVariant[] = [];
  for (const row of rows) {
    // Further pictures of a product have rows of their own.
    if (shopify && !row.get("Option1 Value", ...columns.sku, ...columns.price)) continue;
    const variant = {
      ...pairOf(row),
      sku: row.get(...columns.sku).toUpperCase(),
      baseCost: amount(row, "cost"),
      retailPrice: amount(row, "price"),
    };
    for (const field of ["sku", "color", "size"] as const) {
      if (variant[field].length > LONGEST[field]) {
        problems.push({ kind: "tooLong", what: variant[field] });
      }
    }
    // Without an option they look alike, and that was said already.
    const isKnown = problems.some((one) => one.kind === "option");
    if (!isKnown && variants.some((one) => samePair(one, variant))) {
      problems.push({
        kind: "twice",
        what: [variant.color, variant.size].filter(Boolean).join(" / ") || product.title,
      });
    }
    variants.push(variant);
  }
  if (variants.length > MOST_VARIANTS) {
    problems.push({ kind: "tooMany", what: String(MOST_VARIANTS) });
  }
  return { ...product, variants, problems };
}

const givenPair = (row: Row): Pair => ({
  color: row.get("color", "colour"),
  size: row.get("size"),
});

/** Shopify names its options once for each product. Only a color and a size are known here. */
function shopifyPairs(rows: Row[], problems: Problem[]): (row: Row) => Pair {
  const place: Partial<Record<keyof Pair, string>> = {};
  for (const number of [1, 2, 3]) {
    const value = `Option${number} Value`;
    const values = new Set(rows.map((row) => row.get(value)).filter(Boolean));
    if (values.size === 0 || (values.size === 1 && values.has("Default Title"))) continue;
    const name = rows.map((row) => row.get(`Option${number} Name`)).find(Boolean) ?? "";
    const known = plain(name);
    if (COLOR.has(known) && !place.color) place.color = value;
    else if (SIZE.has(known) && !place.size) place.size = value;
    // An option with one value makes no difference between the variants.
    else if (values.size > 1) problems.push({ kind: "option", what: name || value });
  }
  return (row) => ({
    color: place.color ? row.get(place.color) : "",
    size: place.size ? row.get(place.size) : "",
  });
}

const samePair = (a: Pair, b: Pair) =>
  a.color.toLowerCase() === b.color.toLowerCase() && a.size.toLowerCase() === b.size.toLowerCase();

function nameSkusThatAreThereTwice(products: FileProduct[]): void {
  const seen = new Set<string>();
  for (const product of products) {
    for (const { sku } of product.variants) {
      if (sku && seen.has(sku)) product.problems.push({ kind: "twice", what: sku });
      seen.add(sku);
    }
  }
}

/** The words of a piece of HTML, with a line for each paragraph. */
export function textOf(html: string): string {
  const lines = html.replace(/<(br|\/p|\/li|\/div|\/h\d)\b[^>]*>/gi, "\n").replace(/<[^>]*>/g, "");
  const signs: Record<string, string> = {
    amp: "&",
    lt: "<",
    gt: ">",
    quot: '"',
    nbsp: " ",
    "#39": "'",
  };
  return lines
    .replace(/&(amp|lt|gt|quot|nbsp|#39);/g, (_, name: string) => signs[name]!)
    .replace(/[ \t]+/g, " ")
    .replace(/ *\n\s*/g, "\n")
    .trim();
}

export type Existing = Pair & { sku: string };

/** What the product does not have yet. A variant without a SKU gets one. */
export function missingVariants(product: FileProduct, existing: Existing[]): FileVariant[] {
  const taken = [
    ...existing,
    ...product.variants.filter((one) => one.sku).map((one) => ({ ...one })),
  ];
  const found: FileVariant[] = [];
  for (const variant of product.variants) {
    if (existing.some((one) => samePair(one, variant) || (one.sku && one.sku === variant.sku))) {
      continue;
    }
    let { sku } = variant;
    if (!sku) {
      const others = taken.map((one) => ({ sku: one.sku, color: "\0", size: "\0" }));
      const { color, size } = variant;
      sku =
        color || size
          ? newVariants(product.title, color ? [color] : [], size ? [size] : [], others)[0]!.sku
          : plainSku(product.title).slice(0, LONGEST.sku) || "SKU";
      taken.push({ ...variant, sku });
    }
    found.push({ ...variant, sku });
  }
  return found;
}

export const EXAMPLE = [
  ["product", "product_type", "description", "sku", "color", "size", "price", "cost"],
  ["Vintage Tee", "t-shirt", "Soft cotton", "TEE-WHITE-M", "White", "M", 22, 7.5],
  ["Vintage Tee", "", "", "TEE-WHITE-L", "White", "L", 22, 7.5],
  ["Camp Mug", "mug", "", "CAMP-MUG", "", "", 18, 4],
];
