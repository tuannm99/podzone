import {
  ApiErrorMessage,
  apiFetch,
  createRecord,
  updateRecord,
  useCanAccessEntity,
  useLocale,
  useRecord,
  useRecords,
  type ApiRecord,
} from "@metap/platform-ui";
import {
  Button,
  EmptyState,
  Input,
  SectionCard,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  TagsInput,
} from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Loading } from "../Loading";
import { readAmount } from "../csv";
import { Results, useMany } from "../many";
import { formatMoney, type Amount } from "../orders/money";
import { Value } from "../orders/parts";
import { useText } from "../useText";
import { Margins } from "./Margins";
import { MOST_VARIANTS, nameOfPair, newVariants } from "./variants";

const VARIANTS = "pod.variants";
const SIZES = ["XS", "S", "M", "L", "XL", "2XL", "3XL"];
const PRICES = ["baseCost", "retailPrice"] as const;
type PriceField = (typeof PRICES)[number];
const LABELS = { baseCost: "baseCost", retailPrice: "price" } as const;

type Product = { title: string; productType: string; currency: string; storeId: string };
type Variant = {
  sku: string;
  color?: string | null;
  size?: string | null;
  status: string;
} & Record<PriceField, Amount>;
type Many = ReturnType<typeof useMany>;

const pairOf = ({ data }: ApiRecord<Variant>) => ({
  sku: data.sku,
  color: data.color ?? "",
  size: data.size ?? "",
});

/** Null for an empty field, as an unknown amount is not 0. Undefined when it is no amount. */
const typed = (value: string) => (value.trim() ? (readAmount(value) ?? undefined) : null);

/** All variants of a product in one table: to add many, and to change their prices. */
export function VariantTable({ product: id }: { product: string }) {
  const { data: product, error } = useRecord<Product>("pod.products", id);
  const { data: variants } = useRecords<Variant>(VARIANTS, { productId: id }, MOST_VARIANTS);
  const mayAdd = useCanAccessEntity(VARIANTS, "create");
  const many = useMany();
  if (error) return <ApiErrorMessage error={error} />;
  if (!product || !variants) return <Loading />;
  return (
    <div className="flex flex-col gap-4">
      {mayAdd ? <AddVariants product={product} variants={variants} many={many} /> : null}
      <Prices currency={product.data.currency} variants={variants} many={many} />
      {variants.length > 0 ? <Margins product={id} variants={variants} /> : null}
      <Results entity={VARIANTS} results={many.results} />
    </div>
  );
}

function AddVariants({
  product,
  variants,
  many,
}: {
  product: ApiRecord<Product>;
  variants: ApiRecord<Variant>[];
  many: Many;
}) {
  const text = useText();
  const [colors, setColors] = useState<string[]>([]);
  const [sizes, setSizes] = useState<string[]>([]);
  const [start, setStart] = useState(product.data.title);
  const [amounts, setAmounts] = useState<Record<PriceField, string>>({
    baseCost: "",
    retailPrice: "",
  });
  const offered = useTemplateColors(product.data.productType);

  const wanted = newVariants(start, colors, sizes, variants.map(pairOf));
  const tooMany = wanted.length + variants.length > MOST_VARIANTS;
  const wrong = PRICES.some((field) => typed(amounts[field]) === undefined);
  const known = new Set(offered.map((color) => color.toLowerCase()));
  const unknown = offered.length > 0 ? colors.filter((one) => !known.has(one.toLowerCase())) : [];

  const add = () =>
    many.run(async () => {
      await many.each(
        wanted.map((one) => ({ ...one, id: one.sku })),
        async ({ sku, color, size }) => {
          await createRecord(VARIANTS, {
            storeId: product.data.storeId,
            productId: product.id,
            sku,
            color: color || null,
            size: size || null,
            baseCost: typed(amounts.baseCost),
            retailPrice: typed(amounts.retailPrice),
          });
          return undefined;
        },
        (one) => one.sku,
      );
    });

  return (
    <SectionCard title={text("addVariants")}>
      <div className="grid gap-4 sm:grid-cols-2">
        <TagsInput
          label={text("colors")}
          placeholder={text("typeAndEnter")}
          value={colors}
          onChange={setColors}
          suggestions={offered}
          disabled={many.busy}
          helperText={
            unknown.length > 0 ? text("notInTemplate", { names: unknown.join(", ") }) : undefined
          }
        />
        <TagsInput
          label={text("sizes")}
          placeholder={text("typeAndEnter")}
          value={sizes}
          onChange={setSizes}
          suggestions={SIZES}
          disabled={many.busy}
        />
      </div>
      <div className="mt-4 grid gap-4 sm:grid-cols-3">
        <Input
          label={text("skuStart")}
          value={start}
          maxLength={40}
          disabled={many.busy}
          onChange={(event) => setStart(event.target.value)}
        />
        {PRICES.map((field) => (
          <Input
            key={field}
            label={`${text(LABELS[field])} (${product.data.currency})`}
            inputMode="decimal"
            value={amounts[field]}
            disabled={many.busy}
            error={typed(amounts[field]) === undefined ? text("notAnAmount") : undefined}
            onChange={(event) => setAmounts({ ...amounts, [field]: event.target.value })}
          />
        ))}
      </div>
      <div className="mt-4 flex flex-wrap items-center justify-between gap-4">
        <p className={`text-sm ${tooMany ? "text-destructive" : "text-muted-foreground"}`}>
          {tooMany
            ? text("tooManyVariants", { number: String(MOST_VARIANTS) })
            : wanted.length > 0
              ? text("newVariants", { names: wanted.map(nameOfPair).join(", ") })
              : colors.length + sizes.length > 0
                ? text("allThere")
                : null}
        </p>
        <Button
          loading={many.busy}
          disabled={wanted.length === 0 || tooMany || wrong}
          onClick={() => void add()}
        >
          {text("addMany", { number: String(wanted.length) })}
        </Button>
      </div>
    </SectionCard>
  );
}

/** Cost and price of each variant. What somebody typed is kept until it is saved. */
function Prices({
  currency,
  variants,
  many,
}: {
  currency: string;
  variants: ApiRecord<Variant>[];
  many: Many;
}) {
  const text = useText();
  const { locale } = useLocale();
  const mayChange = useCanAccessEntity(VARIANTS, "update");
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [forAll, setForAll] = useState<Record<PriceField, string>>({
    baseCost: "",
    retailPrice: "",
  });

  const keyOf = (id: string, field: PriceField) => `${id} ${field}`;
  const storedOf = (one: ApiRecord<Variant>, field: PriceField) => {
    const amount = one.data[field];
    return amount === null || amount === undefined || amount === "" ? null : Number(amount);
  };
  const shownOf = (one: ApiRecord<Variant>, field: PriceField) =>
    drafts[keyOf(one.id, field)] ?? String(storedOf(one, field) ?? "");
  const changesOf = (one: ApiRecord<Variant>) =>
    Object.fromEntries(
      PRICES.map((field) => [field, typed(shownOf(one, field))] as const).filter(
        ([field, amount]) => amount !== storedOf(one, field),
      ),
    );

  const changed = variants
    .map((one) => ({ id: one.id, one, changes: changesOf(one) }))
    .filter(({ changes }) => Object.keys(changes).length > 0);
  const wrong = changed.some(({ changes }) => Object.values(changes).includes(undefined));

  const fill = () => {
    const next = { ...drafts };
    for (const field of PRICES) {
      if (!forAll[field].trim()) continue;
      for (const one of variants) next[keyOf(one.id, field)] = forAll[field];
    }
    setDrafts(next);
    setForAll({ baseCost: "", retailPrice: "" });
  };

  const save = () =>
    many.run(() =>
      many.each(
        changed,
        async ({ one, changes }) => {
          await updateRecord(VARIANTS, one.id, one.version, changes);
          setDrafts((before) =>
            Object.fromEntries(Object.entries(before).filter(([key]) => !key.startsWith(one.id))),
          );
          return undefined;
        },
        ({ one }) => one.data.sku,
      ),
    );

  if (variants.length === 0) return <EmptyState title={text("noVariants")} />;
  return (
    <SectionCard
      title={text("prices")}
      actions={
        mayChange ? (
          <Button
            size="sm"
            loading={many.busy}
            disabled={changed.length === 0 || wrong}
            onClick={() => void save()}
          >
            {text("saveMany", { number: String(changed.length) })}
          </Button>
        ) : null
      }
    >
      <div className="overflow-x-auto">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>SKU</TableHead>
              <TableHead>{text("color")}</TableHead>
              <TableHead>{text("size")}</TableHead>
              {PRICES.map((field) => (
                <TableHead key={field} className="w-40">
                  {text(LABELS[field])} ({currency})
                </TableHead>
              ))}
              <TableHead>{text("status")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {mayChange && variants.length > 1 ? (
              <TableRow>
                <TableCell colSpan={3} className="font-medium">
                  {text("forAll")}
                </TableCell>
                {PRICES.map((field) => (
                  <TableCell key={field}>
                    <Input
                      aria-label={`${text("forAll")}: ${text(LABELS[field])}`}
                      inputMode="decimal"
                      value={forAll[field]}
                      disabled={many.busy}
                      onChange={(event) => setForAll({ ...forAll, [field]: event.target.value })}
                    />
                  </TableCell>
                ))}
                <TableCell>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={many.busy || PRICES.every((field) => !forAll[field].trim())}
                    onClick={fill}
                  >
                    {text("apply")}
                  </Button>
                </TableCell>
              </TableRow>
            ) : null}
            {variants.map((one) => (
              <TableRow key={one.id}>
                <TableCell className="font-medium">{one.data.sku}</TableCell>
                <TableCell>{one.data.color ?? "—"}</TableCell>
                <TableCell>{one.data.size ?? "—"}</TableCell>
                {PRICES.map((field) => (
                  <TableCell key={field}>
                    {mayChange ? (
                      <Input
                        aria-label={`${one.data.sku}: ${text(LABELS[field])}`}
                        inputMode="decimal"
                        value={shownOf(one, field)}
                        disabled={many.busy}
                        error={
                          typed(shownOf(one, field)) === undefined ? text("notAnAmount") : undefined
                        }
                        onChange={(event) =>
                          setDrafts({ ...drafts, [keyOf(one.id, field)]: event.target.value })
                        }
                      />
                    ) : (
                      formatMoney(one.data[field], currency, locale)
                    )}
                  </TableCell>
                ))}
                <TableCell>
                  <Value entity={VARIANTS} record={one} field="status" />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </SectionCard>
  );
}

type Template = { productType: string; colors: { name: string }[] };

/** The colors that the templates of this product type have. Mockups know a color by its name. */
function useTemplateColors(productType: string): string[] {
  const { data = [] } = useQuery({
    queryKey: ["product-templates"],
    queryFn: async () => (await apiFetch<{ data: Template[] }>("/public/product-templates")).data,
    staleTime: Infinity,
  });
  const fitting = data.filter(
    (template) => template.productType.toLowerCase() === productType.toLowerCase(),
  );
  return [...new Set(fitting.flatMap((template) => template.colors.map((color) => color.name)))];
}
