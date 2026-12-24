import {
  ApiErrorMessage,
  createRecord,
  listRecords,
  transitionRecord,
  useCanAccessEntity,
  useInvalidateRecords,
  useNavigationAdapter,
} from "@metap/platform-ui";
import {
  Alert,
  Button,
  Checkbox,
  EmptyState,
  Input,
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
import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { download, toCsv } from "../csv";
import { CsvUpload } from "../CsvUpload";
import { all, chunks, oneOf, quoted } from "../jql";
import { BackLink } from "../orders/parts";
import { reasonOf } from "../reason";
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

type Ended = { id?: string; message: string; failed: boolean };
type Variant = { sku: string; color?: string | null; size?: string | null; productId: string };

/** Reads the products of another shop from a file and adds what this store does not have. */
export function ImportProductsPage() {
  const text = useText();
  const nav = useNavigationAdapter();
  const invalidateRecords = useInvalidateRecords();
  const mayMakeProducts = useCanAccessEntity(PRODUCTS, "create");
  const mayMakeVariants = useCanAccessEntity(VARIANTS, "create");
  const { stores = [], store } = useStores();
  const [chosen, setChosen] = useState<string>();
  const [currency, setCurrency] = useState("USD");
  const [kind, setKind] = useState("");
  const [sell, setSell] = useState(false);
  const [file, setFile] = useState<string | null>(null);
  const [ended, setEnded] = useState<Map<number, Ended>>(new Map());
  const [busy, setBusy] = useState(false);

  const storeId = chosen ?? store ?? stores[0]?.id;
  const read = useMemo(() => (file === null ? null : readProducts(file, kind)), [file, kind]);
  const products = Array.isArray(read) ? read : [];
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

  const checked = known
    ? products.map((product) => {
        const owners = ownersOf(product, known);
        const problems = [...product.problems];
        if (owners.length > 1) problems.push({ kind: "elsewhere", what: product.title });
        const [owner] = owners;
        const itsCurrency = owner && known.currency.get(owner);
        if (itsCurrency && itsCurrency !== currency) {
          problems.push({ kind: "currency", what: itsCurrency });
        }
        return { product, problems, owner };
      })
    : undefined;
  const good = checked?.filter((one) => one.problems.length === 0) ?? [];
  const waiting = good.filter(({ product }) => ended.get(product.row)?.failed !== false);
  const wrong = products.length - good.length;

  async function add() {
    setBusy(true);
    for (const { product, owner } of waiting) {
      const before = ended.get(product.row)?.id ?? owner;
      const result = await addOne(product, before);
      setEnded((all) => new Map(all).set(product.row, result));
    }
    invalidateRecords();
    setBusy(false);
  }

  async function addOne(product: FileProduct, owner: string | undefined): Promise<Ended> {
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
      return { id, message, failed: false };
    } catch (failure) {
      return { id, message: reasonOf(failure) ?? text("failed"), failed: true };
    }
  }

  const reset = () => setEnded(new Map());
  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-4 py-4">
      <BackLink to={nav.toRecordList(PRODUCTS)}>{text("products")}</BackLink>
      <PageHeader
        className="mb-0"
        title={text("importProducts")}
        description={text("importProductsHint")}
        actions={
          <Button
            variant="outline"
            onClick={() => download("products-example.csv", toCsv(EXAMPLE))}
          >
            {text("exampleFile")}
          </Button>
        }
      />
      <SectionCard title={text("file")}>
        <div className="flex flex-col gap-4">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            {stores.length > 1 ? (
              <Select
                label={text("chooseStore")}
                options={stores.map((one) => ({ value: one.id, label: one.data.name }))}
                value={storeId}
                disabled={busy}
                onValueChange={(next) => {
                  if (!next) return;
                  setChosen(next);
                  reset();
                }}
              />
            ) : null}
            <Select
              label={text("currencyOfPrices")}
              options={CURRENCIES.map((one) => ({ value: one, label: one }))}
              value={currency}
              disabled={busy}
              onValueChange={(next) => {
                if (!next) return;
                setCurrency(next);
                reset();
              }}
            />
            <Input
              label={text("typeForOthers")}
              helperText={text("typeForOthersHint")}
              value={kind}
              disabled={busy}
              onChange={(event) => {
                setKind(event.currentTarget.value);
                reset();
              }}
            />
          </div>
          <CsvUpload
            hint={text("importProductsFileHint")}
            disabled={busy}
            onFile={(content) => {
              setFile(content);
              reset();
            }}
          />
          <Checkbox
            label={text("putOnSale")}
            checked={sell}
            disabled={busy}
            onCheckedChange={(next) => setSell(next === true)}
          />
        </div>
      </SectionCard>
      {typeof read === "string" ? (
        <Alert variant="destructive">{text(read, { number: String(MOST_PRODUCTS) })}</Alert>
      ) : null}
      {error ? <ApiErrorMessage error={error} /> : null}
      {checked ? (
        <SectionCard
          title={text("products")}
          actions={
            <Button loading={busy} disabled={waiting.length === 0} onClick={() => void add()}>
              {text("addProducts", { number: String(waiting.length) })}
            </Button>
          }
        >
          {wrong > 0 ? (
            <p className="mb-3 text-sm text-destructive">
              {text("notAdded", { number: String(wrong) })}
            </p>
          ) : null}
          {busy ? (
            <p role="status" className="mb-3 text-sm text-muted-foreground">
              {text("placing", { done: String(ended.size), number: String(good.length) })}
            </p>
          ) : null}
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{text("row")}</TableHead>
                <TableHead>{text("products")}</TableHead>
                <TableHead>{text("typeOfProduct")}</TableHead>
                <TableHead className="text-right">{text("variantsInFile")}</TableHead>
                <TableHead>{text("state")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {checked.map(({ product, problems, owner }) => (
                <TableRow key={product.row}>
                  <TableCell className="tabular-nums">{product.row}</TableCell>
                  <TableCell className="font-medium">{product.title || "—"}</TableCell>
                  <TableCell>{product.productType || "—"}</TableCell>
                  <TableCell className="text-right tabular-nums">
                    {product.variants.length}
                  </TableCell>
                  <TableCell>
                    <State
                      problems={problems}
                      ended={ended.get(product.row)}
                      isThere={owner !== undefined}
                    />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </SectionCard>
      ) : null}
    </div>
  );
}

function State({
  problems,
  ended,
  isThere,
}: {
  problems: Problem[];
  ended?: Ended;
  isThere: boolean;
}) {
  const text = useText();
  const nav = useNavigationAdapter();
  if (ended) {
    const message = <span className={ended.failed ? "text-destructive" : ""}>{ended.message}</span>;
    return ended.id ? (
      <nav.Link to={nav.toRecordDetail(PRODUCTS, ended.id)} className="underline">
        {message}
      </nav.Link>
    ) : (
      message
    );
  }
  if (problems.length === 0) {
    return (
      <span className="text-muted-foreground">{text(isThere ? "willComplete" : "willPlace")}</span>
    );
  }
  return (
    <ul className="text-destructive">
      {problems.map((problem) => (
        <li key={problem.kind + problem.what}>
          {text(PROBLEMS[problem.kind], { what: problem.what, number: problem.what })}
        </li>
      ))}
    </ul>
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
