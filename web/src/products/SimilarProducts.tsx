import {
  ApiErrorMessage,
  createRecord,
  invokeAction,
  listRecords,
  useCanAccessEntity,
  useRecord,
  useRecords,
} from "@metap/platform-ui";
import { Alert, Button, Checkbox, EmptyState, SectionCard, Textarea } from "@metap/ui";
import { useRef, useState } from "react";
import { Loading } from "../Loading";
import { all, chunks, oneOf, quoted } from "../jql";
import { Results, useMany } from "../many";
import { useText } from "../useText";
import { LONGEST_TITLE, MOST_SIMILAR, readTitles, variantsFor } from "./similar";
import { MOST_VARIANTS } from "./variants";

const PRODUCTS = "pod.products";
const VARIANTS = "pod.variants";
const DESIGNS = "pod.designs";

type Product = Record<"title" | "description" | "productType" | "currency" | "storeId", string> & {
  preferredPartnerId?: string | null;
};
type Variant = {
  sku: string;
  color?: string | null;
  size?: string | null;
  baseCost?: number | string | null;
  retailPrice?: number | string | null;
  status: string;
};
type Design = { templateId: string; document: unknown };

const pairOf = (one: Variant) => ({ color: one.color ?? "", size: one.size ?? "" });
const amountOf = (value: Variant["baseCost"]) =>
  value === null || value === undefined || value === "" ? null : Number(value);

/** Makes many products like this one: the same type, variants and prices, and other titles. */
export function SimilarProducts({ product: id }: { product: string }) {
  const text = useText();
  const mayMakeProducts = useCanAccessEntity(PRODUCTS, "create");
  const mayMakeVariants = useCanAccessEntity(VARIANTS, "create");
  const mayDesign = useCanAccessEntity(DESIGNS, "create");
  const { data: product, error } = useRecord<Product>(PRODUCTS, id);
  const { data: variants } = useRecords<Variant>(VARIANTS, { productId: id }, MOST_VARIANTS);
  const designs = useRecords<Design>(DESIGNS, { productId: id }, 1, mayDesign);
  const many = useMany();
  const [written, setWritten] = useState("");
  const [withDesign, setWithDesign] = useState(true);
  // What a try that failed halfway has made, so that the next one goes on there.
  const started = useRef(new Map<string, { id: string; designed: boolean }>());

  if (!mayMakeProducts || !mayMakeVariants) return <EmptyState title={text("nothingForYou")} />;
  const problem = error ?? designs.error;
  if (problem) return <ApiErrorMessage error={problem} />;
  if (!product || !variants || (mayDesign && !designs.data)) return <Loading />;

  const { storeId, productType, currency, description, preferredPartnerId } = product.data;
  const pattern = variants
    .filter(({ data }) => data.status === "active")
    .map(({ data }) => ({
      ...pairOf(data),
      baseCost: amountOf(data.baseCost),
      retailPrice: amountOf(data.retailPrice),
    }));
  const design = designs.data?.[0]?.data;
  const titles = readTitles(written);
  const long = titles.find((title) => title.length > LONGEST_TITLE);
  const tooMany = titles.length > MOST_SIMILAR;

  async function taken(skus: string[]): Promise<string[]> {
    const found: string[] = [];
    for (const these of chunks(skus, 25)) {
      const { data } = await listRecords<Variant>(VARIANTS, {
        jql: all(`storeId = ${quoted(storeId)}`, oneOf("sku", these)),
        limit: 25,
      });
      found.push(...data.map((one) => one.data.sku));
    }
    return found;
  }

  async function make(title: string) {
    let one = started.current.get(title);
    const existing = one
      ? (await listRecords<Variant>(VARIANTS, { filters: { productId: one.id }, limit: 200 })).data
      : [];
    const wanted = await variantsFor(
      title,
      pattern,
      existing.map(({ data }) => ({ ...pairOf(data), sku: data.sku })),
      taken,
    );
    if (!one) {
      const { data } = await createRecord(PRODUCTS, {
        storeId,
        title,
        description: description || null,
        productType,
        currency,
        preferredPartnerId: preferredPartnerId || null,
      });
      one = { id: data.id, designed: false };
      started.current.set(title, one);
    }
    for (const { color, size, ...variant } of wanted) {
      await createRecord(VARIANTS, {
        ...variant,
        storeId,
        productId: one.id,
        color: color || null,
        size: size || null,
      });
    }
    if (design && withDesign && !one.designed) {
      const { templateId, document } = design;
      await invokeAction(DESIGNS, "save", {
        input: { productId: one.id, templateId, document, version: 0 },
      });
      one.designed = true;
    }
    // Those that failed stay in the field for the next try.
    setWritten((now) =>
      readTitles(now)
        .filter((other) => other !== title)
        .join("\n"),
    );
    return { id: one.id, message: text("done") };
  }

  const start = () =>
    many.run(() =>
      many.each(
        titles.map((title) => ({ id: title, title })),
        ({ title }) => make(title),
        ({ title }) => title,
      ),
    );

  return (
    <div className="flex flex-col gap-4">
      <SectionCard title={text("similarProducts")}>
        <div className="flex flex-col gap-4">
          <p className="text-sm text-muted-foreground">
            {text("similarProductsHint", { number: String(pattern.length) })}
          </p>
          <Textarea
            label={text("newTitles")}
            rows={6}
            value={written}
            disabled={many.busy}
            onChange={(event) => setWritten(event.currentTarget.value)}
          />
          {design ? (
            <Checkbox
              label={text("copyDesign")}
              checked={withDesign}
              disabled={many.busy}
              onCheckedChange={(next) => setWithDesign(next === true)}
            />
          ) : null}
          {tooMany || long ? (
            <Alert variant="destructive">
              {tooMany
                ? text("tooManyTitles", { number: String(MOST_SIMILAR) })
                : text("problemLong", { what: long!.slice(0, 60) + "…" })}
            </Alert>
          ) : null}
          <div className="flex items-center justify-end gap-4">
            {many.busy ? (
              <p role="status" className="text-sm text-muted-foreground">
                {text("titlesLeft", { number: String(titles.length) })}
              </p>
            ) : null}
            <Button
              loading={many.busy}
              disabled={titles.length === 0 || tooMany || long !== undefined}
              onClick={() => void start()}
            >
              {text("addProducts", { number: String(titles.length) })}
            </Button>
          </div>
        </div>
      </SectionCard>
      <Results entity={PRODUCTS} results={many.results} />
    </div>
  );
}
