import {
  ApiError,
  ApiErrorMessage,
  invokeAction,
  listRecords,
  useCanAccessEntity,
  useInvalidateRecords,
  useLocale,
  useNavigationAdapter,
} from "@metap/platform-ui";
import {
  Alert,
  Button,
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
import { download, toCsv } from "../csv";
import { CsvUpload } from "../CsvUpload";
import { reasonOf } from "../reason";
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
  type Refusal,
  type Sold,
} from "./importing";
import { formatMoney } from "./money";
import { BackLink } from "./parts";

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

type Ended = { id?: string; message: string; again: boolean };

/** Reads the orders of another shop from a file and places those that are right. */
export function ImportOrdersPage() {
  const text = useText();
  const { locale } = useLocale();
  const nav = useNavigationAdapter();
  const invalidateRecords = useInvalidateRecords();
  const mayOrder = useCanAccessEntity(ORDERS, "create");
  const { stores = [], store } = useStores();
  const [chosen, setChosen] = useState<string>();
  const [read, setRead] = useState<ImportedOrder[] | Refusal | null>(null);
  const [ended, setEnded] = useState<Map<ImportedOrder, Ended>>(new Map());
  const [busy, setBusy] = useState(false);

  const storeId = chosen ?? store ?? stores[0]?.id;
  const orders = Array.isArray(read) ? read : [];
  const skus = [...new Set(orders.flatMap((order) => [...order.items.keys()]))].sort();
  const { data: sold, error } = useQuery({
    queryKey: ["records", "pod.variants", "import", storeId, skus],
    enabled: storeId !== undefined && orders.length > 0,
    queryFn: () => readSold(storeId!, skus),
  });

  if (!mayOrder) return <EmptyState title={text("nothingForYou")} />;

  const checked = sold
    ? orders.map((order) => ({ order, problems: checkItems(order, sold) }))
    : undefined;
  const good = checked?.filter((one) => one.problems.length === 0).map((one) => one.order) ?? [];
  const waiting = good.filter((order) => !ended.has(order) || ended.get(order)?.again);
  const wrong = orders.length - good.length;

  async function place() {
    setBusy(true);
    for (const order of waiting) {
      const result = await placeOne(order);
      setEnded((before) => new Map(before).set(order, result));
    }
    invalidateRecords();
    setBusy(false);
  }

  async function placeOne(order: ImportedOrder): Promise<Ended> {
    try {
      const { id, created } = await invokeAction<{ id: string; created: boolean }>(
        ORDERS,
        "place",
        { input: toRequest(order, sold!, storeId!) },
      );
      return { id, message: text(created ? "imported" : "importedBefore"), again: false };
    } catch (failure) {
      if (failure instanceof ApiError && failure.code === "request_id_reused") {
        return { message: text("changedSince"), again: false };
      }
      return { message: reasonOf(failure) ?? text("failed"), again: true };
    }
  }

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-4 py-4">
      <BackLink to={nav.toRecordList(ORDERS)}>{text("orders")}</BackLink>
      <PageHeader
        className="mb-0"
        title={text("importOrders")}
        description={text("importHint")}
        actions={
          <Button variant="outline" onClick={() => download("orders-example.csv", toCsv(EXAMPLE))}>
            {text("exampleFile")}
          </Button>
        }
      />
      <SectionCard title={text("file")}>
        <div className="flex flex-col gap-4">
          {stores.length > 1 ? (
            <Select
              label={text("chooseStore")}
              options={stores.map((one) => ({ value: one.id, label: one.data.name }))}
              value={storeId}
              disabled={busy}
              onValueChange={(next) => {
                if (!next) return;
                setChosen(next);
                setEnded(new Map());
              }}
            />
          ) : null}
          <CsvUpload
            hint={text("importFileHint")}
            disabled={busy}
            onFile={(content) => {
              setRead(readOrders(content));
              setEnded(new Map());
            }}
          />
        </div>
      </SectionCard>
      {typeof read === "string" ? (
        <Alert variant="destructive">{text(read, { number: String(MOST_ORDERS) })}</Alert>
      ) : null}
      {error ? <ApiErrorMessage error={error} /> : null}
      {checked && sold ? (
        <SectionCard
          title={text("orders")}
          actions={
            <Button loading={busy} disabled={waiting.length === 0} onClick={() => void place()}>
              {text("placeMany", { number: String(waiting.length) })}
            </Button>
          }
        >
          {wrong > 0 ? (
            <p className="mb-3 text-sm text-destructive">
              {text("someWrong", { number: String(wrong) })}
            </p>
          ) : null}
          {busy ? (
            <p role="status" className="mb-3 text-sm text-muted-foreground">
              {text("placing", { done: String(ended.size), number: String(good.length) })}
            </p>
          ) : null}
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{text("row")}</TableHead>
                  <TableHead>{text("reference")}</TableHead>
                  <TableHead>{text("buyer")}</TableHead>
                  <TableHead>{text("products")}</TableHead>
                  <TableHead className="text-right">{text("total")}</TableHead>
                  <TableHead>{text("state")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {checked.map(({ order, problems }) => (
                  <TableRow key={order.row}>
                    <TableCell className="tabular-nums">{order.row}</TableCell>
                    <TableCell className="font-medium">{order.reference || "—"}</TableCell>
                    <TableCell>
                      {order.buyer.customerName || "—"}
                      <span className="block text-xs text-muted-foreground">
                        {[
                          order.buyer.city,
                          order.buyer.country && countryName(order.buyer.country, locale),
                        ]
                          .filter(Boolean)
                          .join(", ")}
                      </span>
                    </TableCell>
                    <TableCell>
                      {[...order.items].map(([sku, quantity]) => (
                        <span key={sku} className="block">
                          {quantity} × {sku}
                          <span className="text-xs text-muted-foreground">
                            {" "}
                            {sold.get(sku)?.title}
                          </span>
                        </span>
                      ))}
                    </TableCell>
                    <TableCell className="text-right">
                      <Total order={order} sold={sold} wrong={problems.length > 0} />
                    </TableCell>
                    <TableCell>
                      <State problems={problems} ended={ended.get(order)} />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </SectionCard>
      ) : null}
    </div>
  );
}

/** The total with the prices here, and that of the file when it is another one. */
function Total({
  order,
  sold,
  wrong,
}: {
  order: ImportedOrder;
  sold: Map<string, Sold>;
  wrong: boolean;
}) {
  const text = useText();
  const { locale } = useLocale();
  if (wrong) return <>—</>;
  const [first] = order.items.keys();
  const currency = sold.get(first!)!.currency;
  const total = totalHere(order, sold);
  const differs = order.total !== null && Math.abs(order.total - total) > 0.005;
  return (
    <>
      {formatMoney(total, currency, locale)}
      {differs ? (
        <span className="block text-xs text-amber-600">
          {text("otherTotal", { total: formatMoney(order.total, currency, locale) })}
        </span>
      ) : null}
    </>
  );
}

function State({ problems, ended }: { problems: Problem[]; ended?: Ended }) {
  const text = useText();
  const nav = useNavigationAdapter();
  if (ended?.id) {
    return (
      <nav.Link to={nav.toRecordDetail(ORDERS, ended.id)} className="underline">
        {ended.message}
      </nav.Link>
    );
  }
  if (ended) return <span className="text-destructive">{ended.message}</span>;
  if (problems.length === 0) {
    return <span className="text-muted-foreground">{text("willPlace")}</span>;
  }
  return (
    <ul className="text-destructive">
      {problems.map((problem) => (
        <li key={problem.kind + problem.what}>
          {text(PROBLEMS[problem.kind], { what: problem.what })}
        </li>
      ))}
    </ul>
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
  for (let start = 0; start < skus.length; start += SKUS_AT_ONCE) {
    const these = skus
      .slice(start, start + SKUS_AT_ONCE)
      .map((sku) => `sku = "${sku.replace(/["\\]/g, "\\$&")}"`);
    const { data } = await listRecords<VariantData>("pod.variants", {
      jql: `storeId = "${storeId}" AND (${these.join(" OR ")})`,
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
