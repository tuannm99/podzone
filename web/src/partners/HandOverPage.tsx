import {
  ApiErrorMessage,
  formatDateTime,
  getRecordsByIds,
  invokeAction,
  useAggregate,
  useAsyncAction,
  useCanAccessEntity,
  useInvalidateRecords,
  useLocale,
  useNavigationAdapter,
  useRecords,
  type ApiRecord,
} from "@metap/platform-ui";
import {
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
  Tabs,
  TabsList,
  TabsTrigger,
  toast,
} from "@metap/ui";
import { useState } from "react";
import { download } from "../csv";
import { CsvUpload } from "../CsvUpload";
import { countryName } from "../orders/draft";
import { reasonOf } from "../reason";
import { StoreChoice, useStores } from "../stores";
import { useText } from "../useText";
import { PrintedSheet } from "./PrintedSheet";
import { isRounded, readTracking, sheetFile, type SheetWork, type Tracking } from "./sheet";

const WORK = "pod.fulfillments";
/** The most that one sheet takes. */
const SHOWN = 50;

type Work = {
  title: string;
  customerName: string;
  country: string;
  pieces: number;
  shipBy?: string | null;
  status: string;
  trackingNumber?: string | null;
};

const ID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
const nameOf = (work: Work) => `${work.title} · ${work.customerName}`;

/** How one of many changes ended. */
type Result = { id: string; name: string; message: string; failed: boolean };

/** Gives the work of a partner to them as a file, and takes the tracking numbers back. */
export function HandOverPage() {
  const text = useText();
  const { locale } = useLocale();
  const nav = useNavigationAdapter();
  const invalidateRecords = useInvalidateRecords();
  const { busy, run } = useAsyncAction();
  const mayWork = useCanAccessEntity(WORK, "update");
  const [status, setStatus] = useState("queued");
  const [partner, setPartner] = useState<string | null>(null);
  const [left, setLeft] = useState<Set<string>>(new Set());
  const [printed, setPrinted] = useState<SheetWork[] | null>(null);
  const [results, setResults] = useState<Result[]>([]);

  const { stores, store: storeId } = useStores();
  const { data: partners = [] } = useRecords<{ name: string }>("pod.partners", {}, 100, true, {
    sort: "name",
  });
  const counts = useAggregate(
    WORK,
    { groupBy: "partnerId", filters: { status, storeId } },
    stores !== undefined,
  );
  const waiting = (counts.data ?? [])
    .filter((row) => row.group)
    .map((row) => ({
      id: String(row.group),
      name: partners.find((one) => one.id === row.group)?.data.name ?? String(row.group),
      count: Number(row.count),
    }))
    .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name));
  // The one with the most work comes first, until somebody chooses.
  const current = waiting.find((one) => one.id === partner) ?? waiting[0];
  const { data: work = [], error } = useRecords<Work>(
    WORK,
    { status, storeId, partnerId: current?.id },
    SHOWN,
    current !== undefined,
    { sort: "createdAt" },
  );
  const shown = current ? work : [];
  const chosen = shown.filter((one) => !left.has(one.id));

  if (!mayWork) return <EmptyState title={text("nothingForYou")} />;

  const sheet = async () =>
    (
      await invokeAction<{ work: SheetWork[] }>(WORK, "sheet", {
        input: { ids: chosen.map((one) => one.id) },
      })
    ).work;

  /** Changes one after the other, as two changes of an order wait for each other anyway. */
  const each = async <T extends { id: string }>(
    items: T[],
    change: (item: T) => Promise<string | undefined>,
    label: (item: T) => string,
  ) => {
    const ended: Result[] = [];
    for (const item of items) {
      const result = { id: item.id, name: label(item) };
      try {
        const message = await change(item);
        ended.push({ ...result, message: message ?? text("done"), failed: false });
      } catch (failure) {
        ended.push({ ...result, message: reasonOf(failure) ?? text("failed"), failed: true });
      }
      setResults([...ended]);
    }
    invalidateRecords();
  };

  const start = () =>
    run(() =>
      each(
        chosen,
        async ({ id }) => {
          await invokeAction(WORK, "advance", { id });
          return undefined;
        },
        (one) => nameOf(one.data),
      ),
    );

  const ship = async (known: Work | undefined, tracking: Tracking) => {
    const { id, carrier, trackingNumber, trackingUrl } = tracking;
    if (!known) throw new Error(text("unknownReference"));
    if (isRounded(trackingNumber)) throw new Error(text("roundedNumber"));
    if (known.trackingNumber === trackingNumber) return text("doneBefore");
    // It may be delivered by now, and a file must not send it on its way again.
    if (known.trackingNumber) {
      throw new Error(text("otherNumber", { number: known.trackingNumber }));
    }
    await invokeAction(WORK, "ship", {
      id,
      input: { shipmentStatus: "in_transit", carrier, trackingNumber, trackingUrl },
    });
    return undefined;
  };

  const read = (file: string) =>
    run(async () => {
      const numbers = readTracking(file);
      if (!numbers?.length) {
        toast(text(numbers ? "noTracking" : "notATracking"), { variant: "destructive" });
        return;
      }
      const ids = numbers.map((one) => one.id).filter((id) => ID.test(id));
      const records = await getRecordsByIds<Work>(WORK, ids);
      const known = new Map(records.map((one) => [one.id, one.data]));
      await each(
        numbers,
        (one) => ship(known.get(one.id), one),
        (one) => (known.has(one.id) ? nameOf(known.get(one.id)!) : one.id),
      );
    });

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-4 py-4">
      <PageHeader className="mb-0" title={text("handOver")} description={text("handOverHint")} />
      <div className="flex flex-wrap items-center gap-3">
        <Tabs
          value={status}
          onValueChange={(next) => {
            setStatus(next);
            setResults([]);
          }}
        >
          <TabsList>
            <TabsTrigger value="queued">{text("waitingWork")}</TabsTrigger>
            <TabsTrigger value="in_production">{text("madeWork")}</TabsTrigger>
          </TabsList>
        </Tabs>
        <StoreChoice />
        {waiting.length > 0 ? (
          <Select
            aria-label={text("choosePartner")}
            options={waiting.map((one) => ({ value: one.id, label: `${one.name} (${one.count})` }))}
            value={current?.id}
            onValueChange={(next) => next && setPartner(next)}
          />
        ) : null}
      </div>
      {error || counts.error ? <ApiErrorMessage error={error ?? counts.error} /> : null}
      {counts.data && waiting.length === 0 ? <EmptyState title={text("noWork")} /> : null}
      {shown.length > 0 ? (
        <SectionCard
          title={`${current?.name} · ${text("chosen", { number: String(chosen.length) })}`}
          actions={
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant="outline"
                disabled={busy || chosen.length === 0}
                onClick={() => void run(async () => setPrinted(await sheet()))}
              >
                {text("printSheet")}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={busy || chosen.length === 0}
                onClick={() =>
                  void run(async () => {
                    const day = new Date().toISOString().slice(0, 10);
                    download(`${current?.name} ${day}.csv`, sheetFile(await sheet()));
                  })
                }
              >
                {text("downloadSheet")}
              </Button>
              {status === "queued" ? (
                <Button
                  size="sm"
                  loading={busy}
                  disabled={chosen.length === 0}
                  onClick={() => void start()}
                >
                  {text("startAll")}
                </Button>
              ) : null}
            </div>
          }
        >
          <p className="mb-3 text-xs text-muted-foreground">{text("sheetHint")}</p>
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-10">
                    <Checkbox
                      aria-label={text("chooseAll")}
                      checked={chosen.length === shown.length}
                      indeterminate={chosen.length > 0 && chosen.length < shown.length}
                      onCheckedChange={(all) =>
                        setLeft(new Set(all ? [] : shown.map((one) => one.id)))
                      }
                    />
                  </TableHead>
                  <TableHead>{text("products")}</TableHead>
                  <TableHead>{text("buyer")}</TableHead>
                  <TableHead>{text("country")}</TableHead>
                  <TableHead className="text-right">{text("pieces")}</TableHead>
                  <TableHead>{text("shipBy")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {shown.map((one) => (
                  <TableRow key={one.id}>
                    <TableCell>
                      <Checkbox
                        aria-label={text("chooseOne", { name: one.data.title })}
                        checked={!left.has(one.id)}
                        onCheckedChange={(checked) =>
                          setLeft((before) => {
                            const next = new Set(before);
                            if (checked) next.delete(one.id);
                            else next.add(one.id);
                            return next;
                          })
                        }
                      />
                    </TableCell>
                    <TableCell>
                      <nav.Link
                        to={nav.toRecordDetail(WORK, one.id)}
                        className="font-medium hover:underline"
                      >
                        {one.data.title}
                      </nav.Link>
                    </TableCell>
                    <TableCell>{one.data.customerName}</TableCell>
                    <TableCell>{countryName(one.data.country, locale)}</TableCell>
                    <TableCell className="text-right">{one.data.pieces}</TableCell>
                    <TableCell>
                      <ShipBy record={one} />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
          {current && current.count > SHOWN ? (
            <p className="mt-3 text-xs text-muted-foreground">
              {text("onlyFirst", { number: String(SHOWN) })}
            </p>
          ) : null}
        </SectionCard>
      ) : null}
      {status === "in_production" ? (
        <SectionCard title={text("readTracking")}>
          <CsvUpload
            hint={text("readTrackingHint")}
            disabled={busy}
            onFile={(content) => void read(content)}
          />
        </SectionCard>
      ) : null}
      {results.length > 0 ? <Results results={results} /> : null}
      {printed ? <PrintedSheet work={printed} onDone={() => setPrinted(null)} /> : null}
    </div>
  );
}

function ShipBy({ record }: { record: ApiRecord<Work> }) {
  const { locale } = useLocale();
  const { shipBy } = record.data;
  if (!shipBy) return <>—</>;
  const late = new Date(shipBy) < new Date();
  return (
    <span className={late ? "text-destructive" : undefined}>{formatDateTime(shipBy, locale)}</span>
  );
}

/** What happened to each of many. Those that were refused come first. */
function Results({ results }: { results: Result[] }) {
  const text = useText();
  const nav = useNavigationAdapter();
  const failed = results.filter((one) => one.failed);
  return (
    <SectionCard title={text("results")}>
      <ul role="status" className="flex flex-col divide-y divide-border text-sm">
        {[...failed, ...results.filter((one) => !one.failed)].map((one) => (
          <li key={one.id} className="flex items-center justify-between gap-4 py-2">
            {ID.test(one.id) ? (
              <nav.Link to={nav.toRecordDetail(WORK, one.id)} className="hover:underline">
                {one.name}
              </nav.Link>
            ) : (
              one.name
            )}
            <span className={one.failed ? "text-destructive" : "text-muted-foreground"}>
              {one.message}
            </span>
          </li>
        ))}
      </ul>
    </SectionCard>
  );
}
