import {
  BackLink,
  createRecord,
  errorReason,
  ImportPage,
  listRecords,
  transitionRecord,
  useCanAccessEntity,
  useImport,
  useNavigationAdapter,
  type ImportOutcome,
} from "@metap/platform-ui";
import { Checkbox, EmptyState, Input, Select } from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { all, chunks, oneOf, quoted } from "../jql";
import { useStores } from "../stores";
import type { Text } from "../texts";
import { useText } from "../useText";
import {
  CURRENCIES,
  EXAMPLE,
  missingVariants,
  MOST_PRODUCTS,
  readProducts,
  type FileProduct,
  type Problem,
} from "./importing";
import { MOST_VARIANTS } from "./variants";

const PRODUCTS = "pod.products";
const VARIANTS = "pod.variants";
/** How many names one question has, so that its address stays short. */
const AT_ONCE = 25;

const PROBLEMS: Record<Problem["kind"], Text> = {
  missing: "problemMissing",
  badNumber: "problemBadNumber",
  tooLong: "problemLong",
  twice: "problemTwice",
  option: "problemOption",
  tooMany: "tooManyVariants",
  elsewhere: "problemElsewhere",
  currency: "problemCurrency",
};

type Variant = { sku: string; color?: string | null; size?: string | null; productId: string };

/** Reads the products of another shop from a file and adds what this store does not have. */
export function ImportProductsPage() {
  const text = useText();
  const nav = useNavigationAdapter();
  const mayMakeProducts = useCanAccessEntity(PRODUCTS, "create");
  const mayMakeVariants = useCanAccessEntity(VARIANTS, "create");
  const { stores = [], store } = useStores();
  const [chosen, setChosen] = useState<string>();
  const [currency, setCurrency] = useState("USD");
  const [kind, setKind] = useState("");
  const [sell, setSell] = useState(false);

  const storeId = chosen ?? store ?? stores[0]?.id;
  const importing = useImport<FileProduct>({
    settings: [storeId, currency, kind].join("|"),
    read: (file) => {
      const products = readProducts(file, kind);
      return typeof products === "string"
        ? { refused: text(products, { number: String(MOST_PRODUCTS) }) }
        : products;
    },
  });
  const { items: products, busy } = importing;
  const skus = products
    .flatMap((one) => one.variants.map((variant) => variant.sku))
    .filter(Boolean);
  const titles = products.map((one) => one.title).filter(Boolean);
  const { data: known, error } = useQuery({
    queryKey: ["records", PRODUCTS, "import", storeId, skus, titles],
    enabled: storeId !== undefined && products.length > 0,
    queryFn: () => readKnown(storeId!, skus, titles),
  });

  if (!mayMakeProducts || !mayMakeVariants) return <EmptyState title={text("nothingForYou")} />;

  const check = (product: FileProduct, here: Known) => {
    const owners = ownersOf(product, here);
    const problems = [...product.problems];
    if (owners.length > 1) problems.push({ kind: "elsewhere", what: product.title });
    const itsCurrency = owners[0] && here.currency.get(owners[0]);
    if (itsCurrency && itsCurrency !== currency) {
      problems.push({ kind: "currency", what: itsCurrency });
    }
    return {
      item: product,
      problems: problems.map(({ kind: problem, what }) =>
        text(PROBLEMS[problem], { what, number: what }),
      ),
      ready: owners.length > 0 ? text("willComplete") : undefined,
    };
  };

  async function add(
    product: FileProduct,
    before: ImportOutcome | undefined,
  ): Promise<ImportOutcome> {
    // A try before may have made the product, and failed at one of its variants.
    const owner = before?.id ?? ownersOf(product, known!)[0];
    let id = owner;
    try {
      if (!id) {
        const { data } = await createRecord(PRODUCTS, {
          storeId,
          title: product.title,
          description: product.description || null,
          productType: product.productType,
          currency,
        });
        id = data.id;
      }
      const { data: existing } = owner
        ? await listRecords<Variant>(VARIANTS, {
            filters: { productId: owner },
            limit: MOST_VARIANTS,
          })
        : { data: [] };
      const missing = missingVariants(
        product,
        existing.map(({ data }) => ({
          sku: data.sku,
          color: data.color ?? "",
          size: data.size ?? "",
        })),
      );
      for (const variant of missing) {
        await createRecord(VARIANTS, {
          ...variant,
          storeId,
          productId: id,
          color: variant.color || null,
          size: variant.size || null,
        });
      }
      if (sell) await putOnSale(id);
      const message =
        owner && missing.length === 0
          ? text("allThere")
          : text("addedVariants", { number: String(missing.length) });
      return { id, message };
    } catch (failure) {
      return { id, message: errorReason(failure) ?? text("failed"), failed: true };
    }
  }

  return (
    <ImportPage
      importing={importing}
      entity={PRODUCTS}
      back={<BackLink to={nav.toRecordList(PRODUCTS)}>{text("products")}</BackLink>}
      title={text("importProducts")}
      description={text("importProductsHint")}
      example={{ name: "products-example.csv", rows: EXAMPLE }}
      fileHint={text("importProductsFileHint")}
      settings={
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
          {stores.length > 1 ? (
            <Select
              label={text("chooseStore")}
              options={stores.map((one) => ({ value: one.id, label: one.data.name }))}
              value={storeId}
              disabled={busy}
              onValueChange={(next) => next && setChosen(next)}
            />
          ) : null}
          <Select
            label={text("currencyOfPrices")}
            options={CURRENCIES.map((one) => ({ value: one, label: one }))}
            value={currency}
            disabled={busy}
            onValueChange={(next) => next && setCurrency(next)}
          />
          <Input
            label={text("typeForOthers")}
            helperText={text("typeForOthersHint")}
            value={kind}
            onChange={(event) => setKind(event.currentTarget.value)}
          />
        </div>
      }
      options={
        <Checkbox
          label={text("putOnSale")}
          checked={sell}
          disabled={busy}
          onCheckedChange={(next) => setSell(next === true)}
        />
      }
      error={error}
      listTitle={text("products")}
      checked={known && products.map((product) => check(product, known))}
      columns={[
        {
          key: "title",
          header: text("products"),
          cell: (product) => <span className="font-medium">{product.title || "—"}</span>,
        },
        {
          key: "type",
          header: text("typeOfProduct"),
          cell: (product) => product.productType || "—",
        },
        {
          key: "variants",
          header: text("variantsInFile"),
          numeric: true,
          cell: (product) => product.variants.length,
        },
      ]}
      saveLabel={(count) => text("addProducts", { number: String(count) })}
      onSave={add}
    />
  );
}

/** Products of the store, by the SKUs of their variants and by their titles. */
type Known = {
  bySku: Map<string, string>;
  byTitle: Map<string, string[]>;
  /** Of each of these products. */
  currency: Map<string, string>;
};

/** The products here that a product of the file means. Its SKUs say it better than its title. */
function ownersOf(product: FileProduct, known: Known): string[] {
  const bySku = product.variants.flatMap(({ sku }) => known.bySku.get(sku) ?? []);
  if (bySku.length > 0) return [...new Set(bySku)];
  return known.byTitle.get(product.title) ?? [];
}

async function readKnown(storeId: string, skus: string[], titles: string[]): Promise<Known> {
  const known: Known = { bySku: new Map(), byTitle: new Map(), currency: new Map() };
  const inStore = `storeId = ${quoted(storeId)}`;
  for (const these of chunks([...new Set(skus)], AT_ONCE)) {
    const { data } = await listRecords<Variant>(VARIANTS, {
      jql: all(inStore, oneOf("sku", these)),
      limit: AT_ONCE,
      expand: ["productId"],
    });
    for (const one of data) {
      const product = one.expanded?.productId?.data as { currency: string } | undefined;
      known.bySku.set(one.data.sku, one.data.productId);
      if (product) known.currency.set(one.data.productId, product.currency);
    }
  }
  for (const these of chunks([...new Set(titles)], AT_ONCE)) {
    const { data } = await listRecords<{ title: string; currency: string }>(PRODUCTS, {
      jql: all(inStore, oneOf("title", these)),
      limit: 100,
    });
    for (const { id, data: one } of data) {
      known.byTitle.set(one.title, [...(known.byTitle.get(one.title) ?? []), id]);
      known.currency.set(id, one.currency);
    }
  }
  return known;
}

/** Only a draft can be put on sale. */
async function putOnSale(id: string): Promise<void> {
  const { data } = await listRecords<{ status: string }>(PRODUCTS, {
    jql: `id = ${quoted(id)}`,
    limit: 1,
  });
  const product = data[0];
  if (product?.data.status === "draft") {
    await transitionRecord(PRODUCTS, id, "activate", product.version);
  }
}
