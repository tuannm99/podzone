/** Makes variants from colors and sizes. The rules of a variant are on the server. */

/** As many as the server takes in one product. */
export const MOST_VARIANTS = 200;
const LONGEST_SKU = 64;

export type Pair = { color: string; size: string };
export type NewVariant = Pair & { sku: string };

const same = (a: Pair, b: Pair) =>
  a.color.toLowerCase() === b.color.toLowerCase() && a.size.toLowerCase() === b.size.toLowerCase();

/** All pairs that the product does not have, each with a SKU that it does not have either. */
export function newVariants(
  start: string,
  colors: string[],
  sizes: string[],
  existing: (Pair & { sku: string })[],
): NewVariant[] {
  if (colors.length === 0 && sizes.length === 0) return [];
  const skus = new Set(existing.map((one) => one.sku));
  const found: NewVariant[] = [];
  for (const color of colors.length > 0 ? colors : [""]) {
    for (const size of sizes.length > 0 ? sizes : [""]) {
      const pair = { color, size };
      if ([...existing, ...found].some((one) => same(one, pair))) continue;
      const sku = freeSku([start, color, size], skus);
      skus.add(sku);
      found.push({ ...pair, sku });
    }
  }
  return found;
}

/** A SKU of these names that is not taken. */
export function freeSku(parts: string[], taken: ReadonlySet<string>): string {
  const wanted = parts.map(plainSku).filter(Boolean).join("-") || "SKU";
  let sku = wanted.slice(0, LONGEST_SKU);
  // Two names can look the same without their accents.
  for (let number = 2; taken.has(sku); number++) {
    const end = `-${number}`;
    sku = wanted.slice(0, LONGEST_SKU - end.length) + end;
  }
  return sku;
}

/** Text as a part of a SKU: "Áo thun" is AO-THUN. */
export function plainSku(text: string): string {
  return text
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/[đĐ]/g, "D")
    .toUpperCase()
    .replace(/[^A-Z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
}

export const nameOfPair = ({ color, size }: Pair) => [color, size].filter(Boolean).join(" / ");
