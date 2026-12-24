import {
  ApiErrorMessage,
  invokeAction,
  useAggregate,
  useCanAccessEntity,
  useLocale,
  useNavigationAdapter,
  useRecords,
} from "@metap/platform-ui";
import {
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
  Tabs,
  TabsList,
  TabsTrigger,
  toast,
} from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { download } from "../csv";
import { CsvUpload } from "../CsvUpload";
import { formatMoney } from "../orders/money";
import { Value } from "../orders/parts";
import { StoreChoice, useStores } from "../stores";
import { useText } from "../useText";
import { Amounts, Strange, verdictText } from "./invoiceParts";
import { nameOf, Results, useMany } from "../many";
import {
  costsOf,
  match,
  readInvoice,
  statementFile,
  sumOf,
  totalsOf,
  withNote,
  type Matched,
} from "./settling";
import { findWork, readStep, SHOWN, STEPS, WORK, type Step, type Work } from "./steps";

/** Compares invoices of partners with our costs and notes what was paid. */
export function SettlePage() {
  const text = useText();
  const { locale } = useLocale();
  const nav = useNavigationAdapter();
  const { busy, run, each, results, clear } = useMany();
  const mayWork = useCanAccessEntity(WORK, "update");
  const { stores, store } = useStores();
  const [step, setStep] = useState<Step>("pending");
  const [partner, setPartner] = useState<string | null>(null);
  const [invoice, setInvoice] = useState<Matched | null>(null);
  // What somebody ticked by hand, for the rows that they touched.
  const [ticked, setTicked] = useState<Map<string, boolean>>(new Map());
  const [payment, setPayment] = useState("");

  const { data: partners = [] } = useRecords<{ name: string }>("pod.partners", {}, 100, true, {
    sort: "name",
  });
  const counts = useAggregate(
    WORK,
    { groupBy: "partnerId", filters: { settlementStatus: step, storeId: store } },
    stores !== undefined,
  );
  const choices = partners.filter((one) => counts.data?.some((row) => row.group === one.id));
  const current = choices.find((one) => one.id === partner) ?? choices[0];
  const { data: work, error } = useQuery({
    queryKey: ["records", WORK, "settle", step, store, current?.id],
    enabled: current !== undefined,
    queryFn: () => readStep(step, current!.id, store),
  });

  if (!mayWork) return <EmptyState title={text("nothingForYou")} />;

  const start = () => {
    setInvoice(null);
    setTicked(new Map());
    setPayment("");
    clear();
  };
  const checking = step === "pending" || step === "disputed";
  const shown = current ? (work ?? []) : [];
  const isChosen = (one: Work) =>
    ticked.get(one.id) ??
    (invoice
      ? invoice.asked.get(one.id)?.verdict === "same"
      : step === "pending" || step === "reconciled"
        ? costsOf(one.data) !== undefined
        : false);
  const chosen = shown.filter(isChosen);

  const read = (file: string) =>
    run(async () => {
      const rows = readInvoice(file);
      if (!rows?.length) {
        toast(text(rows ? "noCosts" : "notAnInvoice"), { variant: "destructive" });
        return;
      }
      start();
      setInvoice(match(rows, await findWork(rows), new Set(shown.map((one) => one.id))));
    });

  const today = () => new Date().toISOString().slice(0, 10);
  const money = (amount: number, currency: string) => formatMoney(amount, currency, locale);

  const settle = (one: Work, costs: ReturnType<typeof costsOf>, status: Step, note?: string) => {
    if (!costs) throw new Error(text("costUnknown"));
    return invokeAction(WORK, "settle", {
      id: one.id,
      input: {
        fulfillmentCost: String(costs.fulfillmentCost),
        shippingCost: String(costs.shippingCost),
        settlementStatus: status,
        settlementNotes: note
          ? withNote(one.data.settlementNotes, `${today()}: ${note}`)
          : (one.data.settlementNotes ?? ""),
        from: one.data.settlementStatus,
      },
    });
  };

  const change = (how: (one: Work) => Promise<unknown>) =>
    run(async () => {
      await each(
        chosen,
        async (one) => {
          await how(one);
          return undefined;
        },
        (one) => nameOf(one.data),
      );
      setTicked(new Map());
    });

  /** The costs of the invoice where they can be taken over. */
  const asks = (one: Work) => {
    const found = invoice?.asked.get(one.id);
    if (found?.verdict !== "same" && found?.verdict !== "differs") return undefined;
    const { fulfillmentCost, shippingCost } = found.asked;
    return { fulfillmentCost, shippingCost };
  };

  const agree = async (one: Work) => {
    const found = invoice?.asked.get(one.id);
    const taken = asks(one);
    if (found && !taken) throw new Error(verdictText(text, one, found, locale));
    await settle(one, taken ?? costsOf(one.data), "reconciled");
  };

  const dispute = async (one: Work) => {
    const asked = invoice?.asked.get(one.id)?.asked;
    const usable = asked && !asked.wrong;
    await settle(
      one,
      // Our costs stay. Only where we know none, those of the invoice are better than nothing.
      costsOf(one.data) ?? (usable ? asked : undefined),
      "disputed",
      usable
        ? text("invoiceAsked", { amount: money(sumOf(asked), asked.currency || one.data.currency) })
        : text("disputed"),
    );
  };

  const pay = (one: Work) => settle(one, costsOf(one.data), "paid", payment.trim() || text("paid"));

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-4 py-4">
      <PageHeader
        className="mb-0"
        title={text("payPartners")}
        description={text("payPartnersHint")}
      />
      <div className="flex flex-wrap items-center gap-3">
        <Tabs
          value={step}
          onValueChange={(next) => {
            setStep(next as Step);
            start();
          }}
        >
          <TabsList>
            {Object.entries(STEPS).map(([value, { label }]) => (
              <TabsTrigger key={value} value={value} disabled={busy}>
                {text(label)}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
        <StoreChoice />
        {choices.length > 0 ? (
          <Select
            aria-label={text("choosePartner")}
            options={choices.map((one) => ({ value: one.id, label: one.data.name }))}
            value={current?.id}
            disabled={busy}
            onValueChange={(next) => {
              if (!next) return;
              setPartner(next);
              start();
            }}
          />
        ) : null}
      </div>
      {error || counts.error ? <ApiErrorMessage error={error ?? counts.error} /> : null}
      {checking && shown.length > 0 ? (
        <SectionCard title={text("readInvoice")}>
          <CsvUpload
            hint={text("readInvoiceHint")}
            disabled={busy}
            onFile={(content) => void read(content)}
          />
        </SectionCard>
      ) : null}
      {invoice && invoice.strange.length > 0 ? (
        <Strange rows={invoice.strange} partner={current?.id} />
      ) : null}
      {counts.data && (!current || (work && shown.length === 0)) ? (
        <EmptyState title={text("nothingToSettle")} />
      ) : null}
      {shown.length > 0 ? (
        <SectionCard
          title={`${current?.data.name} · ${text("chosen", { number: String(chosen.length) })}`}
          actions={
            <div className="flex flex-wrap items-center gap-2">
              <Button
                size="sm"
                variant="outline"
                disabled={busy || chosen.length === 0}
                onClick={() =>
                  download(`${current?.data.name} ${today()}.csv`, statementFile(chosen))
                }
              >
                {text("downloadSheet")}
              </Button>
              {step === "pending" ? (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy || chosen.length === 0}
                  onClick={() => void change(dispute)}
                >
                  {text("dispute")}
                </Button>
              ) : null}
              {checking ? (
                <Button
                  size="sm"
                  loading={busy}
                  disabled={chosen.length === 0}
                  onClick={() => void change(agree)}
                >
                  {text("agree")}
                </Button>
              ) : null}
              {step === "reconciled" ? (
                <>
                  <Input
                    aria-label={text("paymentNumber")}
                    placeholder={text("paymentNumber")}
                    maxLength={200}
                    value={payment}
                    disabled={busy}
                    onChange={(event) => setPayment(event.target.value)}
                  />
                  <Button
                    size="sm"
                    loading={busy}
                    disabled={chosen.length === 0}
                    onClick={() => void change(pay)}
                  >
                    {text("markPaid")}
                  </Button>
                </>
              ) : null}
            </div>
          }
        >
          <p className="mb-3 text-lg font-semibold tabular-nums">
            {totalsOf(chosen.map((one) => ({ ...one.data, ...asks(one) })))
              .map(({ currency, total }) => money(total, currency))
              .join(" · ") || "—"}
          </p>
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-10">
                    <Checkbox
                      aria-label={text("chooseAll")}
                      checked={chosen.length === shown.length}
                      indeterminate={chosen.length > 0 && chosen.length < shown.length}
                      disabled={busy}
                      onCheckedChange={(checked) =>
                        setTicked(new Map(shown.map((one) => [one.id, checked === true])))
                      }
                    />
                  </TableHead>
                  <TableHead>{text("products")}</TableHead>
                  <TableHead>{text("shipment")}</TableHead>
                  <TableHead className="text-right">{text("ourCosts")}</TableHead>
                  {invoice ? <TableHead className="text-right">{text("theyAsk")}</TableHead> : null}
                  <TableHead>{text(invoice ? "state" : "notes")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {shown.map((one) => {
                  const costs = costsOf(one.data);
                  const found = invoice?.asked.get(one.id);
                  return (
                    <TableRow key={one.id}>
                      <TableCell>
                        <Checkbox
                          aria-label={text("chooseOne", { name: one.data.title })}
                          checked={isChosen(one)}
                          disabled={busy}
                          onCheckedChange={(checked) =>
                            setTicked((before) => new Map(before).set(one.id, checked === true))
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
                        <span className="block text-xs text-muted-foreground">
                          {one.data.customerName}
                        </span>
                      </TableCell>
                      <TableCell>
                        {one.data.status === "cancelled" ? (
                          <Value entity={WORK} record={one} field="status" />
                        ) : (
                          (one.data.trackingNumber ?? "—")
                        )}
                        <span className="block text-xs text-muted-foreground">
                          {one.data.shippedAt
                            ? new Date(one.data.shippedAt).toLocaleDateString(locale)
                            : null}
                        </span>
                      </TableCell>
                      <TableCell className="text-right">
                        <Amounts costs={costs} currency={one.data.currency} />
                      </TableCell>
                      {invoice ? (
                        <TableCell className="text-right">
                          <Amounts
                            costs={found && !found.asked.wrong ? found.asked : undefined}
                            currency={found?.asked.currency || one.data.currency}
                          />
                        </TableCell>
                      ) : null}
                      <TableCell className="whitespace-pre-line text-sm">
                        {invoice ? (
                          <span
                            className={
                              found && found.verdict !== "same"
                                ? "text-destructive"
                                : "text-muted-foreground"
                            }
                          >
                            {found ? verdictText(text, one, found, locale) : text("notInInvoice")}
                          </span>
                        ) : costs ? (
                          one.data.settlementNotes
                        ) : (
                          <span className="text-destructive">{text("costUnknown")}</span>
                        )}
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          </div>
          {shown.length >= SHOWN ? (
            <p className="mt-3 text-xs text-muted-foreground">
              {text("tooMuchToSettle", { number: String(SHOWN) })}
            </p>
          ) : null}
        </SectionCard>
      ) : null}
      <Results entity={WORK} results={results} />
    </div>
  );
}
