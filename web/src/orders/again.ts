import { BUYER_FIELDS, type Buyer } from "./draft";
import type { Product, Start } from "./PlaceOrderPage";

export type OrderedLine = {
  variantId: string;
  sku: string;
  quantity: number;
  /** Printed once more for the buyer, who did not order it twice. */
  again?: boolean | null;
};
export type OrderedVariant = { productId: string; status: string };

/** What stands where a buyer was removed. */
export const REMOVED = "-";

const withBuyer = (value: unknown) => (value === REMOVED ? "" : String(value ?? ""));

/** What a new order takes from one that exists. What is not on sale now is left out and named. */
export function startOf(
  order: Record<string, unknown>,
  contact: Record<string, unknown> | undefined,
  lines: { data: OrderedLine }[],
  variants: {
    id: string;
    data: OrderedVariant;
    expanded?: Record<string, { data: Record<string, unknown> } | null>;
  }[],
): Start {
  const byId = new Map(variants.map((one) => [one.id, one]));
  const products = new Map<string, Product>();
  const pieces: Record<string, number> = {};
  const gone: string[] = [];
  for (const { data: line } of lines) {
    if (line.again) continue;
    const variant = byId.get(line.variantId);
    const product = variant?.expanded?.productId?.data as
      (Product & { status: string }) | undefined;
    if (!variant || variant.data.status !== "active" || product?.status !== "active") {
      gone.push(line.sku);
      continue;
    }
    products.set(variant.data.productId, product);
    pieces[line.variantId] = line.quantity;
  }
  const buyer = Object.fromEntries(
    BUYER_FIELDS.map((field) => [field, withBuyer(order[field] ?? contact?.[field])]),
  ) as Buyer;
  return {
    products: [...products].map(([id, data]) => ({ id, data })),
    draft: { storeId: String(order.storeId), pieces, buyer },
    gone,
  };
}

/**
 * The lines to print again, from what a person typed for each. All pieces when they typed nothing. Null when a number is
 * wrong, and a line with 0 is left out.
 */
export function asked(
  lines: { id: string; data: { quantity: number } }[],
  typed: Record<string, string>,
): { lineId: string; quantity: number }[] | null {
  const out = lines.map(({ id, data }) => ({
    lineId: id,
    quantity: Number(typed[id] ?? data.quantity),
    most: data.quantity,
  }));
  if (
    out.some(
      (one) => !Number.isInteger(one.quantity) || one.quantity < 0 || one.quantity > one.most,
    )
  )
    return null;
  return out
    .filter((one) => one.quantity > 0)
    .map(({ lineId, quantity }) => ({ lineId, quantity }));
}

/** The partners with the one that has the work now in front, or without it. */
export function currentFirst<T extends { partnerId: string }>(
  options: T[],
  current: string | undefined,
  leaveOut: boolean,
): T[] {
  const others = options.filter((one) => one.partnerId !== current);
  return leaveOut ? others : [...options.filter((one) => one.partnerId === current), ...others];
}
