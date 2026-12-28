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
} from "@metap/platform-ui";
import {
  Alert,
  Button,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  PageHeader,
  SectionCard,
} from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Loading } from "../Loading";
import { useText } from "../useText";
import { countryName } from "./draft";
import { Facts, Lines, PartnerOptions, Value, type PartnerOption } from "./parts";

const WORK = "pod.fulfillments";

type Data = {
  orderId: string;
  title: string;
  customerName: string;
  country: string;
  currency: string;
  status: string;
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
  const [open, setOpen] = useState<Form | "reroute" | null>(null);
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

  const button = (form: Form) =>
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
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <SectionCard title={text("work")} actions={cancelled ? null : button("plan")}>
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

      {open === "reroute" ? <Reroute id={id} onClose={() => setOpen(null)} /> : null}
      {open && open !== "reroute" ? (
        <ActionDialog
          entityName={WORK}
          recordId={id}
          action={open}
          title={actionLabel(open, open)}
          fields={FORMS[open]}
          values={AFRESH.includes(open) ? {} : data}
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

/** Gives blocked work to a partner that a person picks. */
function Reroute({ id, onClose }: { id: string; onClose: () => void }) {
  const text = useText();
  const { actionLabel } = useEntityLabels(WORK);
  const invalidateRecords = useInvalidateRecords();
  const { busy, run } = useAsyncAction();
  const { data, error } = useQuery({
    queryKey: ["record", WORK, id, "partnerOptions"],
    queryFn: () =>
      invokeAction<{ currency: string; options: PartnerOption[] }>(WORK, "partnerOptions", { id }),
  });
  const choose = (partnerId: string) =>
    run(async () => {
      await invokeAction(WORK, "reroute", { id, input: { partnerId } });
      invalidateRecords();
      onClose();
    });
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent aria-describedby={undefined} className="max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{actionLabel("reroute", "Choose a partner")}</DialogTitle>
        </DialogHeader>
        <div className="mt-2">
          {error ? <ApiErrorMessage error={error} /> : null}
          {!data && !error ? <Loading /> : null}
          {data ? (
            <PartnerOptions
              options={data.options}
              currency={data.currency}
              action={(option) => (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!option.eligible || busy}
                  onClick={() => void choose(option.partnerId)}
                >
                  {text("choose")}
                </Button>
              )}
            />
          ) : null}
        </div>
      </DialogContent>
    </Dialog>
  );
}
