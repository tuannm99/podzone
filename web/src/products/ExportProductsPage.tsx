import {
  ApiErrorMessage,
  invokeAction,
  useAsyncAction,
  useCanAccessEntity,
  useNavigationAdapter,
  type ApiRecord,
} from "@metap/platform-ui";
import {
  Alert,
  Button,
  Checkbox,
  EmptyState,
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
import { useState } from "react";
import { download } from "../csv";
import { everyRecord } from "../everyRecord";
import { all, chunks, oneOf, quoted } from "../jql";
import { Loading } from "../Loading";
import { BackLink } from "../orders/parts";
import { useStores } from "../stores";
import { useText } from "../useText";
import { MOST_EXPORTED, shopifyFile, type Listing } from "./exporting";

const PRODUCTS = "pod.products";
/** How many ids one question names, so that its address stays short. */
const AT_ONCE = 25;

type Product = {
  title: string;
  description?: string | null;
  productType: string;
  currency: string;
};
type Variant = {
  productId: string;
  sku: string;
  color?: string | null;
  size?: string | null;
  retailPrice: number | string;
  baseCost?: number | string | null;
};
type Photos = { products: { id: string; photos: Listing["photos"] }[] };

/** Makes a file with products and their photos for a shop of Shopify. */
export function ExportProductsPage() {
  const text = useText();
  const nav = useNavigationAdapter();
  const mayRead = useCanAccessEntity(PRODUCTS, "read");
  const { stores = [], store } = useStores();
  const [picked, setPicked] = useState<string>();
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const [without, setWithout] = useState<string[] | null>(null);
  const [failure, setFailure] = useState<unknown>(null);
  const { busy, run } = useAsyncAction();
  const storeId = picked ?? store ?? stores[0]?.id;
  const { data, error } = useQuery({
    queryKey: ["records", PRODUCTS, "export", storeId],
    enabled: mayRead && storeId !== undefined,
    queryFn: async () =>
      (
        await everyRecord<Product>(
          PRODUCTS,
          all(`storeId = ${quoted(storeId!)}`, 'status = "active"'),
        )
      ).sort((a, b) => a.data.title.localeCompare(b.data.title)),
  });
  if (!mayRead) return <EmptyState title={text("nothingForYou")} />;

  const products = data ?? [];
  const wanted = products.filter((one) => chosen.has(one.id));
  const currencies = [...new Set(wanted.map((one) => one.data.currency))];
  const tooMany = wanted.length > MOST_EXPORTED;
  const isAll = products.length > 0 && wanted.length === products.length;
  const choose = (next: Iterable<string>) => {
    setChosen(new Set(next));
    setWithout(null);
    setFailure(null);
  };

  const make = () =>
    run(async () => {
      setFailure(null);
      try {
        const listings = await readListings(wanted);
        download("products-shopify.csv", shopifyFile(listings));
        setWithout(listings.filter((one) => one.photos.length === 0).map((one) => one.title));
      } catch (reason) {
        setFailure(reason);
      }
    });

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-4 py-4">
      <BackLink to={nav.toRecordList(PRODUCTS)}>{text("products")}</BackLink>
      <PageHeader
        className="mb-0"
        title={text("exportProducts")}
        description={text("exportProductsHint")}
        actions={
          <Button
            loading={busy}
            disabled={wanted.length === 0 || tooMany || currencies.length > 1}
            onClick={() => void make()}
          >
            {text("downloadProducts", { number: String(wanted.length) })}
          </Button>
        }
      />
      {tooMany ? (
        <Alert variant="destructive">
          {text("tooManyChosen", { number: String(MOST_EXPORTED) })}
        </Alert>
      ) : null}
      {currencies.length > 1 ? (
        <Alert variant="destructive">
          {text("mixedCurrencies", { names: currencies.join(", ") })}
        </Alert>
      ) : null}
      {failure ? <ApiErrorMessage error={failure} /> : null}
      {without ? (
        <Alert role="status">
          {text("exported", { currency: currencies[0] ?? "" })}{" "}
          {without.length > 0 ? text("withoutPhotos", { names: without.join(", ") }) : null}
        </Alert>
      ) : null}
      {stores.length > 1 ? (
        <div className="sm:w-72">
          <Select
            label={text("chooseStore")}
            options={stores.map((one) => ({ value: one.id, label: one.data.name }))}
            value={storeId}
            disabled={busy}
            onValueChange={(next) => {
              if (!next) return;
              setPicked(next);
              choose([]);
            }}
          />
        </div>
      ) : null}
      {error ? <ApiErrorMessage error={error} /> : null}
      {!data && !error ? <Loading /> : null}
      {data?.length === 0 ? <EmptyState title={text("noActiveProduct")} /> : null}
      {products.length > 0 ? (
        <SectionCard title={text("products")}>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-10">
                  <Checkbox
                    aria-label={text("chooseAll")}
                    checked={isAll}
                    indeterminate={wanted.length > 0 && !isAll}
                    disabled={busy}
                    onCheckedChange={(on) => choose(on ? products.map((one) => one.id) : [])}
                  />
                </TableHead>
                <TableHead>{text("products")}</TableHead>
                <TableHead>{text("typeOfProduct")}</TableHead>
                <TableHead>{text("currency")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {products.map(({ id, data: { title, productType, currency } }) => (
                <TableRow key={id}>
                  <TableCell>
                    <Checkbox
                      aria-label={text("chooseOne", { name: title })}
                      checked={chosen.has(id)}
                      disabled={busy}
                      onCheckedChange={(on) =>
                        choose(on ? [...chosen, id] : [...chosen].filter((one) => one !== id))
                      }
                    />
                  </TableCell>
                  <TableCell className="font-medium">{title}</TableCell>
                  <TableCell>{productType}</TableCell>
                  <TableCell>{currency}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </SectionCard>
      ) : null}
    </div>
  );
}

async function readListings(products: ApiRecord<Product>[]): Promise<Listing[]> {
  const listings: Listing[] = [];
  for (const these of chunks(products, AT_ONCE)) {
    const ids = these.map((one) => one.id);
    const variants = await everyRecord<Variant>(
      "pod.variants",
      all(oneOf("productId", ids), 'status = "active"'),
    );
    const { products: photos } = await invokeAction<Photos>(PRODUCTS, "photos", { input: { ids } });
    for (const { id, data } of these) {
      listings.push({
        id,
        title: data.title,
        description: data.description ?? "",
        productType: data.productType,
        variants: variants
          .filter((one) => one.data.productId === id)
          .map(({ data: { sku, color, size, retailPrice, baseCost } }) => ({
            sku,
            color: color ?? "",
            size: size ?? "",
            retailPrice,
            baseCost: baseCost ?? null,
          }))
          .sort((a, b) => a.sku.localeCompare(b.sku)),
        photos: photos.find((one) => one.id === id)?.photos ?? [],
      });
    }
  }
  return listings;
}
