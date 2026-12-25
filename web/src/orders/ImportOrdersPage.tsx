import {
  ApiError,
  BackLink,
  formatAmount,
  ImportPage,
  invokeAction,
  listRecords,
  useCanAccessEntity,
  useImport,
  useLocale,
  useNavigationAdapter,
  type ImportOutcome,
} from "@metap/platform-ui";
import { EmptyState, Select } from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { all, chunks, oneOf, quoted } from "../jql";
import { useStores } from "../stores";
import type { Text } from "../texts";
import { useText } from "../useText";
import { countryName } from "./draft";
import {
  checkItems,
  EXAMPLE,
  MOST_ORDERS,
  readOrders,
  toRequest,
  totalHere,
  type ImportedOrder,
  type Problem,
  type Sold,
} from "./importing";

const ORDERS = "pod.orders";
/** How many SKUs one question names, so that its address stays short. */
const SKUS_AT_ONCE = 25;

const PROBLEMS: Record<Problem["kind"], Text> = {
  missing: "problemMissing",
  badNumber: "problemBadNumber",
  badCountry: "problemBadCountry",
  differs: "problemDiffers",
  unknownSku: "problemUnknownSku",
  notOnSale: "problemNotOnSale",
  currencies: "problemCurrencies",
  tooLong: "problemTooLong",
  closed: "problemClosed",
};

/** Reads the orders of another shop from a file and places those that are right. */
export function ImportOrdersPage() {
  const text = useText();
  const { locale } = useLocale();
  const nav = useNavigationAdapter();
  const mayOrder = useCanAccessEntity(ORDERS, "create");
  const { stores = [], store } = useStores();
  const [chosen, setChosen] = useState<string>();
  const storeId = chosen ?? store ?? stores[0]?.id;
  const importing = useImport<ImportedOrder>({
    settings: storeId,
    read: (file) => {
      const orders = readOrders(file);
      return typeof orders === "string"
        ? { refused: text(orders, { number: String(MOST_ORDERS) }) }
        : orders;
    },
  });
  const orders = importing.items;
  const skus = [...new Set(orders.flatMap((order) => [...order.items.keys()]))].sort();
  const { data: sold, error } = useQuery({
    queryKey: ["records", "pod.variants", "import", storeId, skus],
    enabled: storeId !== undefined && orders.length > 0,
    queryFn: () => readSold(storeId!, skus),
  });

  if (!mayOrder) return <EmptyState title={text("nothingForYou")} />;

  async function place(order: ImportedOrder): Promise<ImportOutcome> {
    try {
      const { id, created } = await invokeAction<{ id: string; created: boolean }>(
        ORDERS,
        "place",
        { input: toRequest(order, sold!, storeId!) },
      );
      return { id, message: text(created ? "imported" : "importedBefore") };
    } catch (failure) {
      if (failure instanceof ApiError && failure.code === "request_id_reused") {
        return { message: text("changedSince"), failed: true, final: true };
      }
      throw failure;
    }
  }

  return (
    <ImportPage
      importing={importing}
      entity={ORDERS}
      back={<BackLink to={nav.toRecordList(ORDERS)}>{text("orders")}</BackLink>}
      title={text("importOrders")}
      description={text("importHint")}
      example={{ name: "orders-example.csv", rows: EXAMPLE }}
      fileHint={text("importFileHint")}
      settings={
        stores.length > 1 ? (
          <Select
            label={text("chooseStore")}
            options={stores.map((one) => ({ value: one.id, label: one.data.name }))}
            value={storeId}
            disabled={importing.busy}
            onValueChange={(next) => next && setChosen(next)}
          />
        ) : null
      }
      error={error}
      listTitle={text("orders")}
      checked={
        sold &&
        orders.map((order) => ({
          item: order,
          problems: checkItems(order, sold).map(({ kind, what }) => text(PROBLEMS[kind], { what })),
        }))
      }
      columns={[
        {
          key: "reference",
          header: text("reference"),
          cell: (order) => <span className="font-medium">{order.reference || "—"}</span>,
        },
        {
          key: "buyer",
          header: text("buyer"),
          cell: ({ buyer }) => (
            <>
              {buyer.customerName || "—"}
              <span className="block text-xs text-muted-foreground">
                {[buyer.city, buyer.country && countryName(buyer.country, locale)]
                  .filter(Boolean)
                  .join(", ")}
              </span>
            </>
          ),
        },
        {
          key: "products",
          header: text("products"),
          cell: (order) =>
            [...order.items].map(([sku, quantity]) => (
              <span key={sku} className="block">
                {quantity} × {sku}
                <span className="text-xs text-muted-foreground"> {sold?.get(sku)?.title}</span>
              </span>
            )),
        },
        {
          key: "total",
          header: text("total"),
          numeric: true,
          cell: (order, { problems }) =>
            sold && problems.length === 0 ? <Total order={order} sold={sold} /> : "—",
        },
      ]}
      saveLabel={(count) => text("placeMany", { number: String(count) })}
      onSave={place}
    />
  );
}

/** The total with the prices here, and that of the file when it is another one. */
function Total({ order, sold }: { order: ImportedOrder; sold: Map<string, Sold> }) {
  const text = useText();
  const { locale } = useLocale();
  const [first] = order.items.keys();
  const currency = sold.get(first!)!.currency;
  const total = totalHere(order, sold);
  const differs = order.total !== null && Math.abs(order.total - total) > 0.005;
  return (
    <>
      {formatAmount(total, locale, currency)}
      {differs ? (
        <span className="block text-xs text-amber-600">
          {text("otherTotal", { total: formatAmount(order.total, locale, currency) })}
        </span>
      ) : null}
    </>
  );
}

type VariantData = {
  sku: string;
  status: string;
  retailPrice?: number | string;
  productId: string;
};
type ProductData = { title: string; status: string; currency: string };

/** The variants of a store by their SKU. Those that do not exist are left out. */
async function readSold(storeId: string, skus: string[]): Promise<Map<string, Sold>> {
  const sold = new Map<string, Sold>();
  for (const these of chunks(skus, SKUS_AT_ONCE)) {
    const { data } = await listRecords<VariantData>("pod.variants", {
      jql: all(`storeId = ${quoted(storeId)}`, oneOf("sku", these)),
      limit: SKUS_AT_ONCE,
      expand: ["productId"],
    });
    for (const variant of data) {
      const product = variant.expanded?.productId?.data as ProductData | undefined;
      if (!product) continue;
      sold.set(variant.data.sku, {
        id: variant.id,
        title: product.title,
        price: Number(variant.data.retailPrice ?? 0),
        currency: product.currency,
        onSale: variant.data.status === "active" && product.status === "active",
      });
    }
  }
  return sold;
}
