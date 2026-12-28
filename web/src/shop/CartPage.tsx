import { ApiError, apiFetch, useLocale, formatAmount, errorReason } from "@metap/platform-ui";
import {
  Alert,
  Button,
  buttonVariants,
  EmptyState,
  Input,
  NumberInput,
  SectionCard,
} from "@metap/ui";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { CountryPicker } from "../orders/CountryPicker";
import { BUYER_FIELDS, EMPTY_BUYER, REQUIRED_BUYER_FIELDS, type BuyerField } from "../orders/draft";
import { useText } from "../useText";
import { MOST, piecesOf, requestFor, toOrder, useCart, withQuantity } from "./cart";
import { Frame, useTitle } from "./public";

type Quote = {
  lines: { variantId: string; title: string; unitPrice: string; total: string }[];
  currency: string;
  subtotal: string;
  /** Empty without a country. */
  shipping: string;
  total: string;
};

const LABELS = {
  customerName: "yourName",
  email: "email",
  phone: "phone",
  addressLine1: "addressLine1",
  addressLine2: "addressLine2",
  city: "city",
  region: "region",
  postalCode: "postalCode",
  country: "country",
} as const;

const HINTS = { email: "emailHint", phone: "phoneHint" } as const;

/** The buyer must be reachable, so more is required than for an order of the team. */
const isRequired = (field: BuyerField) => field === "email" || REQUIRED_BUYER_FIELDS.has(field);

const ask = async <T,>(path: string, body: unknown) =>
  (await apiFetch<{ data: T }>(path, { method: "POST", body: JSON.stringify(body) })).data;

/** The cart, the address of the buyer, and the way to the payment. */
export function CartPage() {
  const text = useText();
  const { locale } = useLocale();
  const { shop = "" } = useParams();
  const { lines, change } = useCart(shop);
  const [buyer, setBuyer] = useState(EMPTY_BUYER);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const last = useRef<{ id: string; order: string }>(undefined);
  const basket = {
    shop,
    country: buyer.country,
    lines: lines.map(({ variantId, quantity }) => ({ variantId, quantity })),
  };
  const quote = useQuery({
    queryKey: ["quote", basket],
    enabled: lines.length > 0,
    // Prices change, and the buyer sees the one of now.
    staleTime: 0,
    retry: false,
    placeholderData: keepPreviousData,
    queryFn: () => ask<Quote>("/public/checkouts/quote", basket),
  });
  useTitle(text("cart"));

  const wrong = quote.error ?? error;
  const fields = wrong instanceof ApiError ? (wrong.fieldErrors ?? {}) : {};
  const price = quote.error ? undefined : quote.data;
  const money = (amount: string | undefined) =>
    price && amount ? formatAmount(amount, locale, price.currency) : "—";

  async function order() {
    if (!price) return;
    setBusy(true);
    setError(null);
    const wanted = toOrder(shop, lines, buyer, price.total);
    last.current = requestFor(last.current, wanted, () => crypto.randomUUID());
    try {
      const made = await ask<{ paymentUrl: string }>("/public/checkouts", {
        ...wanted,
        requestId: last.current.id,
      });
      window.location.assign(made.paymentUrl);
    } catch (failure) {
      setError(failure);
      setBusy(false);
      if (failure instanceof ApiError && failure.code === "price_changed") void quote.refetch();
    }
  }

  const back = (
    <Link to={`/shop/${shop}`} className="text-sm text-muted-foreground hover:underline">
      ← {text("allProducts")}
    </Link>
  );
  if (lines.length === 0) {
    return (
      <Frame>
        {back}
        <EmptyState
          title={text("cartEmpty")}
          action={
            <Link to={`/shop/${shop}`} className={buttonVariants({ variant: "default" })}>
              {text("allProducts")}
            </Link>
          }
        />
      </Frame>
    );
  }
  return (
    <Frame>
      {back}
      <h1 className="text-2xl font-semibold tracking-tight">
        {text("cart")} ({piecesOf(lines)})
      </h1>
      <form
        className="grid grid-cols-1 gap-6 lg:grid-cols-[2fr_1fr]"
        onSubmit={(event) => {
          event.preventDefault();
          void order();
        }}
      >
        <div className="flex flex-col gap-6">
          <SectionCard title={text("products")}>
            <ul className="flex flex-col divide-y divide-border">
              {lines.map((line, index) => {
                const priced = price?.lines.find((one) => one.variantId === line.variantId);
                const problem = Object.entries(fields)
                  .filter(([name]) => name.startsWith(`lines.${index}.`))
                  .flatMap(([, messages]) => messages);
                return (
                  <li key={line.variantId} className="flex flex-wrap items-center gap-4 py-3">
                    <div className="min-w-40 flex-1">
                      <Link
                        to={`/shop/${shop}/${line.productId}`}
                        className="font-medium hover:underline"
                      >
                        {line.title}
                      </Link>
                      <p className="text-sm text-muted-foreground">
                        {[line.color, line.size].filter(Boolean).join(" · ")}
                      </p>
                      {problem.length > 0 ? (
                        <p className="text-sm text-destructive">{problem.join(", ")}</p>
                      ) : null}
                    </div>
                    <div className="w-32">
                      <NumberInput
                        aria-label={`${text("quantity")}: ${line.title}`}
                        min={1}
                        max={MOST}
                        value={line.quantity}
                        onChange={(quantity) =>
                          change((all) =>
                            withQuantity(all, line.variantId, Math.max(1, Math.trunc(quantity))),
                          )
                        }
                      />
                    </div>
                    <span className="w-24 text-right tabular-nums">{money(priced?.total)}</span>
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      aria-label={`${text("remove")}: ${line.title}`}
                      onClick={() => change((all) => withQuantity(all, line.variantId, 0))}
                    >
                      {text("remove")}
                    </Button>
                  </li>
                );
              })}
            </ul>
          </SectionCard>
          <SectionCard title={text("whereTo")}>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              {BUYER_FIELDS.filter((field) => field !== "country").map((field) => (
                <Input
                  key={field}
                  label={text(LABELS[field]) + (isRequired(field) ? " *" : "")}
                  type={field === "email" ? "email" : "text"}
                  required={isRequired(field)}
                  value={buyer[field]}
                  onChange={(event) => {
                    const { value } = event.currentTarget;
                    setBuyer((before) => ({ ...before, [field]: value }));
                  }}
                  error={fields[field]?.join(", ")}
                  helperText={
                    field === "email" || field === "phone" ? text(HINTS[field]) : undefined
                  }
                />
              ))}
              <CountryPicker
                label={`${text("country")} *`}
                value={buyer.country}
                onChange={(country) => setBuyer((before) => ({ ...before, country }))}
                error={fields.country?.join(", ")}
              />
            </div>
          </SectionCard>
        </div>
        <SectionCard title={text("toPay")} className="self-start">
          <dl className="flex flex-col gap-3">
            <Row name={text("subtotal")} value={money(price?.subtotal)} />
            <Row
              name={text("shipping")}
              value={price && !price.shipping ? text("afterCountry") : money(price?.shipping)}
            />
            <div className="flex justify-between text-lg font-semibold">
              <dt>{text("total")}</dt>
              <dd className="tabular-nums">{money(price?.total)}</dd>
            </div>
          </dl>
          {wrong ? (
            <Alert variant="destructive" className="mt-4">
              {messageOf(wrong) === "priceChanged"
                ? text("priceChanged")
                : messageOf(wrong) === "notSelling"
                  ? text("notSelling")
                  : (errorReason(wrong) ?? text("failed"))}
            </Alert>
          ) : null}
          <Button
            type="submit"
            className="mt-4 w-full"
            loading={busy}
            disabled={busy || !price?.shipping || quote.isPlaceholderData || quote.isFetching}
          >
            {text("goToPayment")}
          </Button>
        </SectionCard>
      </form>
    </Frame>
  );
}

function messageOf(failure: unknown) {
  if (!(failure instanceof ApiError)) return undefined;
  if (failure.code === "price_changed") return "priceChanged";
  return failure.code === "not_selling" ? "notSelling" : undefined;
}

function Row({ name, value }: { name: string; value: string }) {
  return (
    <div className="flex justify-between text-sm">
      <dt className="text-muted-foreground">{name}</dt>
      <dd className="tabular-nums">{value}</dd>
    </div>
  );
}
