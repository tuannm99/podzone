import { missingVariants, type Existing, type FileVariant } from "./importing";

/** Products like one that exists, with other titles. The rules of a product are on the server. */

export const MOST_SIMILAR = 50;
export const LONGEST_TITLE = 200;

/** One title in each line. The same title twice means one product. */
export function readTitles(written: string): string[] {
  return [...new Set(written.split("\n").map((line) => line.trim()))].filter(Boolean);
}

/**
 * The variants that the product with this title still needs, each with a SKU that nobody has. `find` says which of
 * some SKUs exist already.
 */
export async function variantsFor(
  title: string,
  pattern: Omit<FileVariant, "sku">[],
  existing: Existing[],
  find: (skus: string[]) => Promise<string[]>,
): Promise<FileVariant[]> {
  const product = {
    row: 0,
    title,
    description: "",
    productType: "",
    problems: [],
    variants: pattern.map((one) => ({ ...one, sku: "" })),
  };
  const taken = [...existing];
  for (;;) {
    const wanted = missingVariants(product, taken);
    const found = wanted.length > 0 ? await find(wanted.map((one) => one.sku)) : [];
    if (found.length === 0) return wanted;
    // No variant has such a color, so these only take their SKU.
    taken.push(...found.map((sku) => ({ sku, color: "\0", size: "\0" })));
  }
}
