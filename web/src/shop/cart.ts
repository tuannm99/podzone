import { useCallback, useSyncExternalStore } from "react";
import { EMPTY_BUYER, type Buyer } from "../orders/draft";

/** What a buyer wants from one shop. It stays in this browser until there is an order. */
export type CartLine = {
  variantId: string;
  productId: string;
  title: string;
  color: string;
  size: string;
  quantity: number;
};

/** The server takes no more of one variant. */
export const MOST = 100;

export function put(lines: CartLine[], line: CartLine): CartLine[] {
  const known = lines.find((one) => one.variantId === line.variantId);
  if (!known) return [...lines, { ...line, quantity: Math.min(line.quantity, MOST) }];
  return withQuantity(lines, line.variantId, known.quantity + line.quantity);
}

/** Nothing of a variant takes it out. */
export function withQuantity(lines: CartLine[], variantId: string, quantity: number): CartLine[] {
  return lines
    .map((one) =>
      one.variantId === variantId ? { ...one, quantity: Math.min(quantity, MOST) } : one,
    )
    .filter((one) => one.quantity > 0);
}

export const piecesOf = (lines: CartLine[]) => lines.reduce((sum, one) => sum + one.quantity, 0);

/** Reads what this browser kept. Anything else than a cart is an empty one. */
export function readCart(kept: string | null): CartLine[] {
  try {
    const lines: unknown = JSON.parse(kept ?? "[]");
    if (!Array.isArray(lines)) return [];
    return (lines as Partial<CartLine>[]).filter(
      (one): one is CartLine =>
        typeof one?.variantId === "string" && Number.isInteger(one.quantity) && one.quantity! > 0,
    );
  } catch {
    return [];
  }
}

const listeners = new Set<() => void>();
/** For a browser without storage: the cart lasts as long as the page. */
const memory = new Map<string, string>();
const nameOf = (shop: string) => `cart:${shop.toLowerCase()}`;

function read(shop: string): string | null {
  try {
    return localStorage.getItem(nameOf(shop));
  } catch {
    return memory.get(nameOf(shop)) ?? null;
  }
}

export function saveCart(shop: string, lines: CartLine[]) {
  const value = JSON.stringify(lines);
  try {
    localStorage.setItem(nameOf(shop), value);
  } catch {
    memory.set(nameOf(shop), value);
  }
  listeners.forEach((tell) => tell());
}

function subscribe(tell: () => void) {
  listeners.add(tell);
  // Another tab changed it.
  window.addEventListener("storage", tell);
  return () => {
    listeners.delete(tell);
    window.removeEventListener("storage", tell);
  };
}

export function useCart(shop: string) {
  const kept = useSyncExternalStore(subscribe, () => read(shop));
  const change = useCallback(
    (to: (lines: CartLine[]) => CartLine[]) => saveCart(shop, to(readCart(read(shop)))),
    [shop],
  );
  return { lines: readCart(kept), change };
}

export type ShopOrder = {
  shop: string;
  country: string;
  lines: { variantId: string; quantity: number }[];
  total: string;
} & Buyer;

export function toOrder(shop: string, lines: CartLine[], buyer: Buyer, total: string): ShopOrder {
  return {
    ...EMPTY_BUYER,
    ...buyer,
    shop,
    lines: lines.map(({ variantId, quantity }) => ({ variantId, quantity })),
    total,
  };
}

/**
 * The id of a request. The same order keeps its id, so that a second try after a lost answer makes no second order.
 * Another order needs another one.
 */
export function requestFor(
  last: { id: string; order: string } | undefined,
  order: ShopOrder,
  newId: () => string,
) {
  const written = JSON.stringify(order);
  return last?.order === written ? last : { id: newId(), order: written };
}
