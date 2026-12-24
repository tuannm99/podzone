import {
  ApiError,
  ApiErrorMessage,
  invokeAction,
  useDebouncedValue,
  useEntityLabels,
  useInvalidateRecords,
  useLocale,
  useNavigationAdapter,
  useRecordPage,
  useRecords,
} from "@metap/platform-ui";
import {
  Alert,
  Autocomplete,
  Button,
  Input,
  NumberInput,
  PageHeader,
  SectionCard,
  Select,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@metap/ui";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { useText } from "../useText";
import {
  BUYER_FIELDS,
  COUNTRIES,
  countryName,
  EMPTY_BUYER,
  linesOf,
  REQUIRED_BUYER_FIELDS,
  toCompare,
  toPlace,
  totalOf,
  type BuyerField,
  type OrderDraft,
} from "./draft";
import { formatMoney, type Amount } from "./money";
import { BackLink, PartnerOptions, type PartnerOption } from "./parts";

const ORDERS = "pod.orders";

export type Product = { title: string; currency: string };

/** What the form begins with. */
export type Start = {
  products: { id: string; data: Product }[];
  draft: Pick<OrderDraft, "storeId" | "pieces" | "buyer">;
  /** What cannot be ordered any more. */
  gone: string[];
};

export function PlaceOrderPage({ start }: { start?: Start }) {
  const text = useText();
  const { locale } = useLocale();
  const nav = useNavigationAdapter();
  const invalidateRecords = useInvalidateRecords();
  const order = useEntityLabels(ORDERS);
  const contact = useEntityLabels("pod.order_contacts");
  const work = useEntityLabels("pod.fulfillments");
  // The same id for each try, so a second one after a lost answer makes no second order.
  const [requestId] = useState(() => crypto.randomUUID());
  const [products, setProducts] = useState(start?.products ?? []);
  const [draft, setDraft] = useState<OrderDraft>({
    storeId: null,
    pieces: {},
    buyer: EMPTY_BUYER,
    shippingCharged: null,
    discount: null,
    tax: null,
    reference: "",
    ...start?.draft,
  });
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  const { data: stores = [] } = useRecords<{ name: string }>("pod.stores", {}, 100, true, {
    sort: "name",
  });
  const storeId = draft.storeId ?? (stores.length === 1 ? (stores[0]?.id ?? null) : null);
  const current = { ...draft, storeId };
  const currency = products[0]?.data.currency ?? "USD";
  const comparison = useComparison(current);
  const allLines = comparison.data?.parts.reduce((sum, part) => sum + part.lines.length, 0) ?? 0;

  const fieldErrors = (error instanceof ApiError && error.fieldErrors) || {};
  const elsewhere = Object.entries(fieldErrors).filter(
    ([name]) =>
      !BUYER_FIELDS.includes(name as BuyerField) &&
      !["reference", "shippingCharged", "discount", "tax"].includes(name),
  );
  const labelOf = (field: BuyerField) =>
    (field === "customerName" || field === "country" ? order : contact).fieldLabel(field, field) +
    (REQUIRED_BUYER_FIELDS.has(field) ? " *" : "");
  const setBuyer = (field: BuyerField, value: string) =>
    setDraft((before) => ({ ...before, buyer: { ...before.buyer, [field]: value } }));

  async function place() {
    setBusy(true);
    setError(null);
    try {
      const placed = await invokeAction<{ id: string }>(ORDERS, "place", {
        input: toPlace(current, requestId),
      });
      invalidateRecords();
      nav.navigate(nav.toRecordDetail(ORDERS, placed.id));
    } catch (failure) {
      setError(failure);
      setBusy(false);
    }
  }

  function remove(product: string, variants: string[]) {
    setProducts((before) => before.filter((one) => one.id !== product));
    setDraft((before) => ({
      ...before,
      pieces: Object.fromEntries(
        Object.entries(before.pieces).filter(([variant]) => !variants.includes(variant)),
      ),
    }));
  }

  const amountInput = (field: "shippingCharged" | "discount" | "tax") => (
    <NumberInput
      label={`${order.fieldLabel(field, field)} (${currency})`}
      min={0}
      value={draft[field] ?? undefined}
      onChange={(value) => setDraft((before) => ({ ...before, [field]: value }))}
      onClear={() => setDraft((before) => ({ ...before, [field]: null }))}
      error={fieldErrors[field]?.join(", ")}
    />
  );

  return (
    <form
      className="mx-auto flex max-w-6xl flex-col gap-4 py-4"
      onSubmit={(event) => {
        event.preventDefault();
        void place();
      }}
    >
      <BackLink to={nav.toRecordList(ORDERS)}>{text("orders")}</BackLink>
      <PageHeader className="mb-0" title={text("newOrder")} />
      {start?.gone.length ? (
        <Alert>{text("notOnSaleNow", { names: start.gone.join(", ") })}</Alert>
      ) : null}
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-3">
        <div className="flex flex-col gap-4 lg:col-span-2">
          <SectionCard title={text("products")}>
            <div className="flex flex-col gap-4">
              <Select
                label={`${order.fieldLabel("storeId", "Store")} *`}
                placeholder={text("chooseAStore")}
                options={stores.map((store) => ({ value: store.id, label: store.data.name }))}
                value={storeId ?? undefined}
                onValueChange={(next) => {
                  // The select reports an empty value when its options arrive.
                  if (!next || next === storeId) return;
                  setProducts([]);
                  setDraft((before) => ({ ...before, storeId: next, pieces: {} }));
                }}
              />
              {storeId ? (
                <ProductPicker
                  key={`${storeId}-${products.length}`}
                  store={storeId}
                  chosen={products.map((product) => product.id)}
                  onPick={(product) => setProducts((before) => [...before, product])}
                />
              ) : null}
              {products.map((product) => (
                <Variants
                  key={product.id}
                  product={product}
                  pieces={draft.pieces}
                  onChange={(variant, quantity) =>
                    setDraft((before) => ({
                      ...before,
                      pieces: { ...before.pieces, [variant]: quantity },
                    }))
                  }
                  onRemove={(variants) => remove(product.id, variants)}
                />
              ))}
            </div>
          </SectionCard>
          <SectionCard title={text("buyer")}>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <Input
                label={order.fieldLabel("reference", "Reference")}
                helperText={text("referenceHint")}
                value={draft.reference}
                onChange={(event) => {
                  const reference = event.currentTarget.value;
                  setDraft((before) => ({ ...before, reference }));
                }}
                error={fieldErrors.reference?.join(", ")}
              />
              {BUYER_FIELDS.filter((field) => field !== "country").map((field) => (
                <Input
                  key={field}
                  label={labelOf(field)}
                  type={field === "email" ? "email" : "text"}
                  required={REQUIRED_BUYER_FIELDS.has(field)}
                  value={draft.buyer[field]}
                  onChange={(event) => setBuyer(field, event.currentTarget.value)}
                  error={fieldErrors[field]?.join(", ")}
                />
              ))}
              <CountryPicker
                label={labelOf("country")}
                value={draft.buyer.country}
                onChange={(code) => setBuyer("country", code)}
                error={fieldErrors.country?.join(", ")}
              />
            </div>
          </SectionCard>
        </div>
        <div className="flex flex-col gap-4">
          <SectionCard title={text("amounts")}>
            <div className="flex flex-col gap-4">
              {amountInput("shippingCharged")}
              {amountInput("discount")}
              {amountInput("tax")}
              <dl className="flex justify-between text-sm">
                <dt>{order.fieldLabel("subtotal", "Subtotal")}</dt>
                <dd>{formatMoney(comparison.data?.subtotal, currency, locale)}</dd>
              </dl>
              <dl className="flex justify-between font-semibold">
                <dt>{text("total")}</dt>
                <dd>
                  {comparison.data
                    ? formatMoney(totalOf(comparison.data.subtotal, current), currency, locale)
                    : "—"}
                </dd>
              </dl>
              {error ? (
                <Alert variant="destructive">
                  {elsewhere.length > 0
                    ? elsewhere.map(([, messages]) => messages.join(", ")).join(". ")
                    : Object.keys(fieldErrors).length > 0
                      ? text("checkFields")
                      : error instanceof ApiError
                        ? error.message
                        : text("failed")}
                </Alert>
              ) : null}
              <Button
                type="submit"
                loading={busy}
                disabled={!storeId || linesOf(current).length === 0 || !draft.buyer.country || busy}
              >
                {text("placeOrder")}
              </Button>
            </div>
          </SectionCard>
          <SectionCard title={text("whoMakesIt")}>
            {comparison.error ? <ApiErrorMessage error={comparison.error} /> : null}
            {comparison.data ? (
              <>
                <ul className="mb-2 flex flex-col gap-2 text-sm">
                  {comparison.data.parts.map((part) => (
                    <li key={part.partnerId ?? "nobody"}>
                      <strong>{part.partner ?? text("nobodyYet")}</strong>
                      <span className="block text-xs text-muted-foreground">
                        {part.blockCode
                          ? work.valueLabel("blockCode", part.blockCode)
                          : text("makesLines", {
                              some: String(part.lines.length),
                              all: String(allLines),
                              margin: formatMoney(part.margin, currency, locale),
                            })}
                      </span>
                    </li>
                  ))}
                </ul>
                <PartnerOptions options={comparison.data.options} currency={currency} />
              </>
            ) : comparison.error ? null : (
              <p className="text-sm text-muted-foreground">{text("compareHint")}</p>
            )}
          </SectionCard>
        </div>
      </div>
    </form>
  );
}

type Comparison = {
  subtotal: Amount;
  options: PartnerOption[];
  parts: {
    partnerId: string | null;
    partner: string | null;
    lines: number[];
    margin: Amount;
    blockCode: string | null;
  }[];
};

/** Asks the server who would make the order, a moment after the last change. */
function useComparison(draft: OrderDraft) {
  const input = useDebouncedValue(JSON.stringify(toCompare(draft)), 400);
  return useQuery({
    queryKey: ["recommend", input],
    enabled: input !== "null",
    retry: false,
    placeholderData: input === "null" ? undefined : keepPreviousData,
    queryFn: () => invokeAction<Comparison>(ORDERS, "recommend", { input: JSON.parse(input) }),
  });
}

function ProductPicker({
  store,
  chosen,
  onPick,
}: {
  store: string;
  chosen: string[];
  onPick: (product: { id: string; data: Product }) => void;
}) {
  const text = useText();
  const [typed, setTyped] = useState("");
  const { data } = useRecordPage<Product>("pod.products", {
    filters: { storeId: store, status: "active" },
    search: useDebouncedValue(typed, 300),
    limit: 20,
    page: 1,
    enabled: true,
  });
  const found = data?.records;
  const options = useMemo(
    () =>
      (found ?? [])
        .filter((product) => !chosen.includes(product.id))
        .map((product) => ({ value: product.id, label: product.data.title })),
    [found, chosen],
  );
  return (
    <Autocomplete
      label={text("addProduct")}
      placeholder={text("addProductHint")}
      helperText={data?.total === 0 && !typed ? text("noActiveProduct") : undefined}
      options={options}
      inputValue={typed}
      onInputChange={setTyped}
      onValueChange={(id) => {
        const product = found?.find((one) => one.id === id);
        if (product) onPick({ id: product.id, data: product.data });
      }}
    />
  );
}

type Variant = {
  sku: string;
  color?: string | null;
  size?: string | null;
  retailPrice: Amount;
};

function Variants({
  product,
  pieces,
  onChange,
  onRemove,
}: {
  product: { id: string; data: Product };
  pieces: OrderDraft["pieces"];
  onChange: (variant: string, quantity: number | null) => void;
  onRemove: (variants: string[]) => void;
}) {
  const text = useText();
  const { locale } = useLocale();
  const { fieldLabel } = useEntityLabels("pod.order_lines");
  const { data: variants = [] } = useRecords<Variant>(
    "pod.variants",
    { productId: product.id, status: "active" },
    200,
    true,
    { sort: "sku" },
  );
  return (
    <div className="rounded-lg border border-border">
      <div className="flex items-center justify-between px-3 py-2">
        <h3 className="text-sm font-semibold">{product.data.title}</h3>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => onRemove(variants.map((variant) => variant.id))}
        >
          {text("remove")}
        </Button>
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{fieldLabel("sku", "SKU")}</TableHead>
            <TableHead>{text("variant")}</TableHead>
            <TableHead className="text-right">{fieldLabel("unitPrice", "Price")}</TableHead>
            <TableHead className="w-32">{fieldLabel("quantity", "Quantity")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {variants.map(({ id, data }) => (
            <TableRow key={id}>
              <TableCell>{data.sku}</TableCell>
              <TableCell>{[data.color, data.size].filter(Boolean).join(" / ") || "—"}</TableCell>
              <TableCell className="text-right">
                {formatMoney(data.retailPrice, product.data.currency, locale)}
              </TableCell>
              <TableCell>
                <NumberInput
                  aria-label={`${fieldLabel("quantity", "Quantity")} ${data.sku}`}
                  min={0}
                  max={10_000}
                  value={pieces[id] ?? undefined}
                  onChange={(quantity) => onChange(id, quantity)}
                  onClear={() => onChange(id, null)}
                />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}

export function CountryPicker({
  label,
  value,
  onChange,
  error,
}: {
  label: string;
  value: string;
  onChange: (code: string) => void;
  error?: string;
}) {
  const text = useText();
  const { locale } = useLocale();
  const options = useMemo(
    () =>
      COUNTRIES.map((code) => ({
        value: code,
        label: `${countryName(code, locale)} (${code})`,
      })).sort((a, b) => a.label.localeCompare(b.label, locale)),
    [locale],
  );
  return (
    <Autocomplete
      label={label}
      placeholder={text("typeToSearch")}
      options={options}
      value={value || undefined}
      onValueChange={(code) => onChange(code ?? "")}
      error={error}
    />
  );
}
