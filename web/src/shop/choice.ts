/** What the server says about a product, without a login. */
export type ShopVariant = { id: string; color: string; size: string; price: string };
export type ShopPhoto = { color: string; view: string; url: string; smallUrl: string };

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();

export const distinct = (values: string[]) => [...new Set(values.filter(Boolean))];

/** The photos of a color. A color without any gets all of them. */
export function photosOf(photos: ShopPhoto[], color: string): ShopPhoto[] {
  const found = photos.filter((photo) => same(photo.color, color));
  return found.length > 0 ? found : photos;
}

/** The variant that a buyer means. It is unknown until they chose a size, if there is more than one. */
export function variantOf(
  variants: ShopVariant[],
  color: string,
  size: string | undefined,
): ShopVariant | undefined {
  const found = variants.filter((one) => same(one.color, color));
  return found.length === 1 ? found[0] : found.find((one) => one.size === size);
}

/** The lowest and the highest price of the variants in a color. */
export function pricesOf(variants: ShopVariant[], color: string): [string, string] | undefined {
  const prices = variants
    .filter((one) => !color || same(one.color, color))
    .map((one) => one.price)
    .sort((a, b) => Number(a) - Number(b));
  return prices.length > 0 ? [prices[0]!, prices.at(-1)!] : undefined;
}

const SIZES = ["XXS", "XS", "S", "M", "L", "XL", "XXL", "XXXL"];

/** Small to large. "2XL" is "XXL", and sizes that are no letters come after, by their numbers. */
export function inOrder(sizes: string[]): string[] {
  const rank = (size: string) => {
    const letters = size
      .trim()
      .toUpperCase()
      .replace(/^([2-9])X/, (_, count: string) => "X".repeat(Number(count)));
    const at = SIZES.indexOf(letters);
    if (at >= 0) return at;
    return /^X{4,}L$/.test(letters) ? letters.length + SIZES.length : 100;
  };
  return [...sizes].sort(
    (a, b) => rank(a) - rank(b) || a.localeCompare(b, undefined, { numeric: true }),
  );
}
