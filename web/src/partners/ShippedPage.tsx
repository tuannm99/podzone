import {
  ApiErrorMessage,
  formatDateTime,
  listRecords,
  useCanAccessEntity,
  useEntityLabels,
  useLocale,
  useNavigationAdapter,
  type ApiRecord,
} from "@metap/platform-ui";
import {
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
import { download } from "../csv";
import { all, chunks, oneOf, quoted } from "../jql";
import { Loading } from "../Loading";
import { useMany } from "../many";
import { BackLink } from "../orders/parts";
import { StoreChoice, useStores } from "../stores";
import { useText } from "../useText";
import { shippedFile, type Shipped, type ShippedLine } from "./shipped";

const WORK = "pod.fulfillments";
const PERIODS = [1, 7, 30, 90];
/** The most that metap gives in one page. */
const PAGE = 200;
/** How many ids one question names, so that its address stays short. */
const AT_ONCE = 25;

type Work = Omit<Shipped, "id" | "reference">;

/** The tracking numbers of the last days as a file for the shop where the buyers ordered. */
export function ShippedPage() {
  const text = useText();
  const { locale } = useLocale();
  const nav = useNavigationAdapter();
  const order = useEntityLabels("pod.orders");
  const work = useEntityLabels(WORK);
  const mayRead = useCanAccessEntity(WORK, "read");
  const { stores, store } = useStores();
  const [days, setDays] = useState(7);
  const { busy, run } = useMany();
  const { data, error } = useQuery({
    queryKey: ["records", WORK, "shipped", store, days],
    enabled: mayRead && stores !== undefined,
    queryFn: () => readShipped(store, days),
  });

  if (!mayRead) return <EmptyState title={text("nothingForYou")} />;

  const known = data?.filter((one) => one.reference) ?? [];
  const without = (data?.length ?? 0) - known.length;
  const save = () =>
    run(async () => {
      const day = new Date().toISOString().slice(0, 10);
      download(`tracking ${day}.csv`, shippedFile(known, await readLines(known)));
    });

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-4 py-4">
      <BackLink to={nav.toRecordList(WORK)}>{text("allWork")}</BackLink>
      <PageHeader
        className="mb-0"
        title={text("trackingFile")}
        description={text("trackingFileHint")}
      />
      <div className="flex flex-wrap items-center gap-3">
        <Select
          aria-label={text("period")}
          options={PERIODS.map((one) => ({
            value: String(one),
            label: text("lastDays", { number: String(one) }),
          }))}
          value={String(days)}
          onValueChange={(next) => next && setDays(Number(next))}
        />
        <StoreChoice />
      </div>
      {error ? <ApiErrorMessage error={error} /> : null}
      {!data && !error ? <Loading /> : null}
      {data && known.length === 0 ? <EmptyState title={text("nothingShipped")} /> : null}
      {without > 0 ? (
        <p className="text-sm text-muted-foreground">
          {text("withoutReference", { number: String(without) })}
        </p>
      ) : null}
      {known.length > 0 ? (
        <SectionCard
          title={text("parcels", { number: String(known.length) })}
          actions={
            <Button size="sm" loading={busy} onClick={() => void save()}>
              {text("downloadSheet")}
            </Button>
          }
        >
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{order.fieldLabel("reference", "Reference")}</TableHead>
                  <TableHead>{text("products")}</TableHead>
                  <TableHead>{work.fieldLabel("carrier", "Carrier")}</TableHead>
                  <TableHead>{work.fieldLabel("trackingNumber", "Tracking number")}</TableHead>
                  <TableHead>{work.fieldLabel("shippedAt", "Shipped")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {known.map((one) => (
                  <TableRow key={one.id}>
                    <TableCell className="font-medium">{one.reference}</TableCell>
                    <TableCell>
                      <nav.Link to={nav.toRecordDetail(WORK, one.id)} className="hover:underline">
                        {one.title}
                      </nav.Link>
                    </TableCell>
                    <TableCell>{one.carrier || "—"}</TableCell>
                    <TableCell>{one.trackingNumber}</TableCell>
                    <TableCell className="whitespace-nowrap">
                      {formatDateTime(one.shippedAt, locale)}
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

/** All records that a condition finds, page by page. */
async function everyRecord<T>(entity: string, jql: string, expand?: string[]) {
  const found: ApiRecord<T>[] = [];
  let cursor: string | undefined;
  do {
    const { data, page } = await listRecords<T>(entity, { jql, expand, limit: PAGE, cursor });
    found.push(...data);
    cursor = page?.nextCursor ?? undefined;
  } while (cursor);
  return found;
}

async function readShipped(store: string | undefined, days: number): Promise<Shipped[]> {
  const since = new Date(Date.now() - days * 86_400_000).toISOString();
  const work = await everyRecord<Work>(
    WORK,
    all(store && `storeId = ${quoted(store)}`, `shippedAt >= ${quoted(since)}`),
    ["orderId"],
  );
  return work
    .filter(({ data }) => data.trackingNumber)
    .map(({ id, data, expanded }) => ({
      id,
      reference: String(expanded?.orderId?.data?.reference ?? ""),
      title: data.title,
      carrier: data.carrier ?? "",
      trackingNumber: data.trackingNumber,
      trackingUrl: data.trackingUrl ?? "",
      shippedAt: data.shippedAt,
    }))
    .sort((a, b) => b.shippedAt.localeCompare(a.shippedAt));
}

async function readLines(work: Shipped[]): Promise<ShippedLine[]> {
  const lines: ShippedLine[] = [];
  for (const ids of chunks(
    work.map((one) => one.id),
    AT_ONCE,
  )) {
    const found = await everyRecord<ShippedLine & { position: number }>(
      "pod.order_lines",
      oneOf("fulfillmentId", ids),
    );
    lines.push(...found.map((one) => one.data).sort((a, b) => a.position - b.position));
  }
  return lines;
}
