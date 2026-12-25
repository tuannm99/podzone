import { toCsv } from "@metap/platform-ui";
import { plainSku } from "./variants";

/** A file with products for a shop of Shopify. What it calls a product is several rows here. */

/** Products in one file, as many as an import here takes. */
export const MOST_EXPORTED = 300;

export type Listing = {
  id: string;
  title: string;
  description: string;
  productType: string;
  variants: {
    sku: string;
    color: string;
    size: string;
    retailPrice: number | string;
    baseCost: number | string | null;
  }[];
  photos: { color: string; url: string }[];
};

/** Its old headings, which Shopify and most tools around it read. */
const HEADINGS = [
  "Handle",
  "Title",
  "Body (HTML)",
  "Type",
  "Published",
  "Option1 Name",
  "Option1 Value",
  "Option2 Name",
  "Option2 Value",
  "Variant SKU",
  "Variant Grams",
  "Variant Inventory Policy",
  "Variant Fulfillment Service",
  "Variant Price",
  "Variant Requires Shipping",
  "Variant Taxable",
  "Image Src",
  "Image Position",
  "Image Alt Text",
  "Variant Image",
  "Cost per item",
  "Status",
] as const;
type Cells = Partial<Record<(typeof HEADINGS)[number], string | number>>;

/** The products arrive as drafts, so that somebody looks at them before they are sold there. */
export function shopifyFile(products: Listing[]): string {
  const rows = products.flatMap(rowsOf);
  return toCsv([[...HEADINGS], ...rows.map((row) => HEADINGS.map((name) => row[name] ?? ""))]);
}

function rowsOf(product: Listing): Cells[] {
  const { title, variants, photos } = product;
  const handle = `${plainSku(title).toLowerCase() || "product"}-${product.id.slice(0, 8)}`;
  // An option that no variant has is left out. Shopify wants a value in each row of one that is there.
  const options = (["color", "size"] as const).filter((name) => variants.some((one) => one[name]));
  const valueOf = (variant: Listing["variants"][number], at: number) =>
    options[at] ? variant[options[at]] || "-" : "";

  return Array.from({ length: Math.max(variants.length, photos.length) }, (_, index) => {
    const row: Cells = { Handle: handle };
    if (index === 0) {
      Object.assign(row, {
        Title: title,
        "Body (HTML)": htmlOf(product.description),
        Type: product.productType,
        Published: "FALSE",
        "Option1 Name": options[0] ? NAMES[options[0]] : "Title",
        "Option2 Name": options[1] ? NAMES[options[1]] : "",
        Status: "draft",
      } satisfies Cells);
    }
    const variant = variants[index];
    if (variant) {
      Object.assign(row, {
        "Option1 Value": valueOf(variant, 0) || "Default Title",
        "Option2 Value": valueOf(variant, 1),
        "Variant SKU": variant.sku,
        "Variant Grams": 0,
        // Nothing is in stock, as each piece is made for its order.
        "Variant Inventory Policy": "continue",
        "Variant Fulfillment Service": "manual",
        "Variant Price": variant.retailPrice,
        "Variant Requires Shipping": "TRUE",
        "Variant Taxable": "TRUE",
        "Variant Image": photos.find((one) => same(one.color, variant.color))?.url ?? "",
        "Cost per item": variant.baseCost ?? "",
      } satisfies Cells);
    }
    const photo = photos[index];
    if (photo) {
      Object.assign(row, {
        "Image Src": photo.url,
        "Image Position": index + 1,
        "Image Alt Text": [title, photo.color].filter(Boolean).join(", "),
      } satisfies Cells);
    }
    return row;
  });
}

const NAMES = { color: "Color", size: "Size" } as const;

const same = (a: string, b: string) => a !== "" && a.toLowerCase() === b.toLowerCase();

const SIGNS: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" };

/** Plain text as HTML, with a paragraph for each line. */
export function htmlOf(text: string): string {
  return text
    .split(/\n+/)
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => `<p>${line.replace(/[&<>"]/g, (sign) => SIGNS[sign]!)}</p>`)
    .join("");
}
