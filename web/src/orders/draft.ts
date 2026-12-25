import type { Amount } from "@metap/platform-ui";

/** An order that is not placed yet, as the form holds it. */
export type OrderDraft = {
  storeId: string | null;
  /** The number of the order in another shop. */
  reference: string;
  /** How many pieces of each variant, by its id. */
  pieces: Record<string, number | null>;
  buyer: Buyer;
  shippingCharged: number | null;
  discount: number | null;
  tax: number | null;
};

export const BUYER_FIELDS = [
  "customerName",
  "email",
  "phone",
  "addressLine1",
  "addressLine2",
  "city",
  "region",
  "postalCode",
  "country",
] as const;

export type BuyerField = (typeof BUYER_FIELDS)[number];
/** What the server refuses to be without. */
export const REQUIRED_BUYER_FIELDS = new Set<BuyerField>([
  "customerName",
  "addressLine1",
  "city",
  "country",
]);
export type Buyer = Record<BuyerField, string>;

export const EMPTY_BUYER = Object.fromEntries(BUYER_FIELDS.map((field) => [field, ""])) as Buyer;

export function linesOf(draft: OrderDraft) {
  return Object.entries(draft.pieces)
    .filter(([, quantity]) => quantity !== null && quantity > 0)
    .map(([variantId, quantity]) => ({ variantId, quantity }));
}

/** What the action `recommend` takes, or null while something is missing. */
export function toCompare(draft: OrderDraft) {
  const lines = linesOf(draft);
  if (!draft.storeId || !draft.buyer.country || lines.length === 0) return null;
  return {
    storeId: draft.storeId,
    country: draft.buyer.country,
    lines,
    discount: draft.discount ?? 0,
  };
}

/** What the action `place` takes. */
export function toPlace(draft: OrderDraft, requestId: string) {
  return {
    storeId: draft.storeId,
    requestId,
    reference: draft.reference,
    ...draft.buyer,
    lines: linesOf(draft),
    shippingCharged: draft.shippingCharged ?? 0,
    discount: draft.discount ?? 0,
    tax: draft.tax ?? 0,
  };
}

/** What the buyer pays. The server counts it again. */
export function totalOf(subtotal: Amount, draft: OrderDraft): number {
  return (
    Number(subtotal ?? 0) - (draft.discount ?? 0) + (draft.shippingCharged ?? 0) + (draft.tax ?? 0)
  );
}

// The assigned ISO 3166-1 alpha-2 codes, as in internal/podzone/domain/orders/country.go.
export const COUNTRIES = (
  "AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ " +
  "BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR " +
  "CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR " +
  "GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU " +
  "ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ " +
  "LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ " +
  "MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF " +
  "PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI " +
  "SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR " +
  "TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW"
).split(" ");

export function countryName(code: string, locale: string): string {
  return new Intl.DisplayNames(locale, { type: "region" }).of(code) ?? code;
}
