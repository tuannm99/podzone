import {
  BackLink,
  ActionDialog,
  ApiErrorMessage,
  AuditTrail,
  invokeAction,
  useAsyncAction,
  useEntityLabels,
  useInvalidateRecords,
  useLocale,
  useNavigationAdapter,
  useRecord,
  useRecords,
} from "@metap/platform-ui";
import { Alert, Button, PageHeader, SectionCard } from "@metap/ui";
import { useState } from "react";
import { Loading } from "../Loading";
import { useText } from "../useText";
import { countryName } from "./draft";
import { Facts, Lines, Value } from "./parts";
import { AnotherPartner, PrintAgain, Reroute } from "./Replace";

const WORK = "pod.fulfillments";

type Data = {
  orderId: string;
  title: string;
  customerName: string;
  country: string;
  currency: string;
  status: string;
  partnerId?: string | null;
  replaces?: string | null;
  blockCode?: string | null;
  cancelReason?: string | null;
  issueType?: string | null;
  issueStatus?: string | null;
  shipmentStatus: string;
  shippedAt?: string | null;
  trackingUrl?: string | null;
  buyerSms?: string | null;
  buyerMail?: string | null;
} & Record<string, unknown>;

/** The forms of this page, by the action that each sends. */
const FORMS = {
  plan: ["assignee", "shipBy", "resolveIssueBy"],
  openIssue: ["issueType"],
  setIssueStatus: ["issueStatus"],
  handleIssue: ["issueResolution", "issueRefund", "issueCost", "issueNotes"],
  ship: ["shipmentStatus", "carrier", "trackingNumber", "trackingUrl", "shipmentNotes"],
  settle: ["fulfillmentCost", "shippingCost", "settlementStatus", "settlementNotes"],
  cancel: ["cancelReason", "fulfillmentCost"],
};
type Form = keyof typeof FORMS;
/** The dialogs in which a person chooses a partner. */
type Choice = "reroute" | "printAgain" | "changePartner";
/** These start empty. The others start with what the record holds. */
const AFRESH: Form[] = ["openIssue", "setIssueStatus", "cancel"];

/** The choices that the server would take now. */
function choicesOf(data: Data): Record<string, string[]> {
  const choices: Record<string, string[]> = {
    issueStatus: data.issueStatus === "escalated" ? ["resolved"] : ["escalated", "resolved"],
  };
  if (data.shippedAt) choices.shipmentStatus = ["in_transit", "delivered", "delivery_issue"];
  return choices;
}

export function FulfillmentPage({ id }: { id: string }) {
  const text = useText();
  const { locale } = useLocale();
  const nav = useNavigationAdapter();
  const { actionLabel, valueLabel } = useEntityLabels(WORK);
  const invalidateRecords = useInvalidateRecords();
  const { busy, run } = useAsyncAction();
  const [open, setOpen] = useState<Form | Choice | null>(null);
  const { data: record, error } = useRecord<Data>(WORK, id);
  if (error) return <ApiErrorMessage error={error} />;
  if (!record) return <Loading />;

  const data = record.data;
  const mayWork = record.capabilities.canUpdate;
  const cancelled = data.status === "cancelled";
  const mayCancel = mayWork && !cancelled && data.status !== "shipped";
  const blocked = data.status === "routing_blocked";
  const hasOpenIssue = data.issueStatus === "open" || data.issueStatus === "escalated";
  const hasIssue = Boolean(data.issueType) || data.shipmentStatus === "delivery_issue";

  const mayChangePartner = data.status === "queued" || data.status === "in_production";

  const button = (form: Form | Choice) =>
    mayWork ? (
      <Button variant="outline" size="sm" onClick={() => setOpen(form)}>
        {actionLabel(form, form)}
      </Button>
    ) : null;
  const advance = () =>
    run(async () => {
      await invokeAction(WORK, "advance", { id });
      invalidateRecords();
    });

  const choice = (action: Choice) => ({
    id,
    title: actionLabel(action, action),
    current: data.partnerId ?? "",
    onClose: () => setOpen(null),
  });

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        back={
          <BackLink to={nav.toRecordDetail("pod.orders", data.orderId)}>{text("order")}</BackLink>
        }
        className="mb-0"
        title={data.title}
        description={[data.customerName, countryName(data.country, locale)].join(" · ")}
        status={<Value entity={WORK} record={record} field="status" />}
        actions={
          <>
            {mayCancel ? button("cancel") : null}
            {mayWork && !hasOpenIssue && data.status === "queued" ? (
              <Button loading={busy} onClick={() => void advance()}>
                {text("startWork")}
              </Button>
            ) : null}
            {mayWork && !hasOpenIssue && data.status === "in_production" ? (
              <Button loading={busy} onClick={() => void advance()}>
                {text("markShipped")}
              </Button>
            ) : null}
          </>
        }
      />
      {blocked ? (
        <Alert variant="destructive" className="flex items-center justify-between gap-3">
          <span>
            {text("blocked")}: {valueLabel("blockCode", data.blockCode ?? "")}
          </span>
          {mayWork ? (
            <Button size="sm" onClick={() => setOpen("reroute")}>
              {actionLabel("reroute", "Choose a partner")}
            </Button>
          ) : null}
        </Alert>
      ) : null}
      {cancelled ? (
        <Alert>
          {text("cancelled")}: {data.cancelReason}
        </Alert>
      ) : null}
      <Related id={id} data={data} />
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <SectionCard
          title={text("work")}
          actions={
            cancelled ? null : (
              <>
                {mayChangePartner ? button("changePartner") : null}
                {button("plan")}
              </>
            )
          }
        >
          <Facts
            entity={WORK}
            record={record}
            fields={["partnerId", "assignee", "shipBy", "resolveIssueBy", "summary"]}
          />
        </SectionCard>
        <SectionCard
          title={text("shipment")}
          actions={blocked || cancelled ? null : button("ship")}
        >
          <Facts
            entity={WORK}
            record={record}
            fields={[
              "shipmentStatus",
              "carrier",
              "trackingNumber",
              "trackingUrl",
              "shippedAt",
              "deliveredAt",
              "shipmentNotes",
              ...(data.buyerSms ? ["buyerSms"] : []),
              ...(data.buyerMail ? ["buyerMail"] : []),
            ]}
            custom={{ trackingUrl: <TrackingLink url={data.trackingUrl} /> }}
          />
        </SectionCard>
        <SectionCard title={text("costs")} actions={button("settle")}>
          <Facts
            entity={WORK}
            record={record}
            fields={[
              "total",
              "fulfillmentCost",
              "shippingCost",
              "issueCost",
              ...(Number(data.issueRefund ?? 0) > 0 ? ["issueRefund"] : []),
              "margin",
              "settlementStatus",
              "settlementNotes",
            ]}
          />
        </SectionCard>
        <SectionCard
          title={text("issue")}
          actions={
            cancelled ? null : (
              <>
                {hasOpenIssue && data.status === "shipped" ? button("printAgain") : null}
                {hasOpenIssue ? button("setIssueStatus") : button("openIssue")}
                {hasIssue ? button("handleIssue") : null}
              </>
            )
          }
        >
          {hasIssue ? (
            <Facts
              entity={WORK}
              record={record}
              fields={[
                "issueType",
                "issueStatus",
                "issueResolution",
                "issueRefund",
                "issueCost",
                "issueNotes",
              ]}
            />
          ) : (
            <p className="text-sm text-muted-foreground">{text("noIssue")}</p>
          )}
        </SectionCard>
      </div>
      <SectionCard title={text("lines")}>
        <Lines by="fulfillmentId" id={id} currency={data.currency} />
      </SectionCard>
      <SectionCard title={text("history")}>
        <AuditTrail entityName={WORK} recordId={id} />
      </SectionCard>

      {open === "reroute" ? <Reroute {...choice(open)} /> : null}
      {open === "printAgain" ? (
        <PrintAgain {...choice(open)} artwork={data.issueType === "artwork_issue"} />
      ) : null}
      {open === "changePartner" ? (
        <AnotherPartner {...choice(open)} started={data.status === "in_production"} />
      ) : null}
      {open && open in FORMS ? (
        <ActionDialog
          entityName={WORK}
          recordId={id}
          action={open}
          title={actionLabel(open, open)}
          fields={FORMS[open as Form]}
          values={AFRESH.includes(open as Form) ? {} : data}
          choices={choicesOf(data)}
          onClose={() => setOpen(null)}
        />
      ) : null}
    </div>
  );
}

function TrackingLink({ url }: { url?: string | null }) {
  if (!url || !/^https?:\/\//i.test(url)) return <>—</>;
  return (
    <a href={url} target="_blank" rel="noreferrer" className="text-primary underline">
      {url}
    </a>
  );
}

/** The work that this one goes on for, and the work that goes on for it. */
function Related({ id, data }: { id: string; data: Data }) {
  const text = useText();
  const nav = useNavigationAdapter();
  const { valueLabel } = useEntityLabels(WORK);
  const { data: after = [] } = useRecords<Data>(WORK, { replaces: id }, 100, true, {
    sort: "createdAt",
  });
  const links = [
    ...(data.replaces
      ? [{ to: data.replaces, label: text("goesOnFor"), why: data.replaceReason }]
      : []),
    ...after.map((one) => ({ to: one.id, label: text("goesOnIn"), why: one.data.replaceReason })),
  ];
  if (links.length === 0) return null;
  return (
    <Alert className="flex flex-wrap gap-x-6 gap-y-1">
      {links.map(({ to, label, why }) => (
        <span key={to}>
          {valueLabel("replaceReason", String(why ?? ""))}:{" "}
          <nav.Link to={nav.toRecordDetail(WORK, to)} className="text-primary underline">
            {label}
          </nav.Link>
        </span>
      ))}
    </Alert>
  );
}
