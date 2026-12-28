import {
  ApiError,
  invokeAction,
  useCanAccessEntity,
  useEntityLabels,
  useInvalidateRecords,
  useRecords,
  type ApiRecord,
} from "@metap/platform-ui";
import {
  Alert,
  Button,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  Input,
  SectionCard,
  toast,
} from "@metap/ui";
import { useState } from "react";
import { useText } from "../useText";
import { BUYER_FIELDS, REQUIRED_BUYER_FIELDS, type BuyerField } from "./draft";
import { REMOVED } from "./again";
import { ForgetBuyer } from "./ForgetBuyer";
import { Facts } from "./parts";

const ORDERS = "pod.orders";
const CONTACTS = "pod.order_contacts";
const ADDRESS_FIELDS = BUYER_FIELDS.filter(
  (field) => field !== "customerName" && field !== "country",
);
/** The country decides who makes the order, so it stays. */
const EDITABLE = BUYER_FIELDS.filter((field) => field !== "country");

/** How to reach the buyer. Only those who work on orders may read it. */
export function Contact({ order, parts }: { order: ApiRecord; parts: ApiRecord[] }) {
  const text = useText();
  const allowed = useCanAccessEntity(CONTACTS);
  const [open, setOpen] = useState(false);
  const { data } = useRecords(CONTACTS, { orderId: order.id }, 1, allowed);
  const contact = data?.[0];
  if (!contact) return null;
  const mails = ["buyerMail", "cancelMail"].filter((field) => order.data[field]);
  const removed = order.data.customerName === REMOVED;
  const mayCorrect = order.capabilities.canUpdate && order.data.status !== "cancelled" && !removed;
  const done = parts.every(
    ({ data }) =>
      (data.status === "cancelled" || data.shipmentStatus === "delivered") &&
      !["open", "escalated"].includes(String(data.issueStatus)),
  );
  return (
    <SectionCard
      title={text("contact")}
      actions={
        <>
          {mayCorrect ? (
            <Button variant="outline" size="sm" onClick={() => setOpen(true)}>
              {text("editContact")}
            </Button>
          ) : null}
          {order.capabilities.canUpdate && parts.length > 0 && done && !removed ? (
            <ForgetBuyer order={order.id} />
          ) : null}
        </>
      }
    >
      {removed ? (
        <p className="text-sm text-muted-foreground">{text("buyerRemoved")}</p>
      ) : (
        <Facts
          entity={CONTACTS}
          record={contact}
          fields={ADDRESS_FIELDS.filter((field) => contact.data[field])}
        />
      )}
      {mails.length > 0 ? (
        <div className="mt-3 flex flex-col gap-3 border-t pt-3">
          <Facts entity={ORDERS} record={order} fields={mails} />
          {order.capabilities.canUpdate &&
          order.data.buyerMail &&
          order.data.shareKey &&
          order.data.buyerMail !== "waiting" ? (
            <MailAgain order={order.id} />
          ) : null}
        </div>
      ) : null}
      {open ? (
        <EditContact
          order={order.id}
          values={{ ...contact.data, customerName: order.data.customerName }}
          onClose={() => setOpen(false)}
        />
      ) : null}
    </SectionCard>
  );
}

/** For a corrected address, or a buyer who cannot find the mail. */
function MailAgain({ order }: { order: string }) {
  const text = useText();
  const invalidateRecords = useInvalidateRecords();
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  async function send() {
    setBusy(true);
    setError(null);
    try {
      await invokeAction(ORDERS, "mailAgain", { id: order, input: {} });
      toast(text("mailAgainSent"));
      invalidateRecords();
    } catch (failure) {
      setError(failure);
    }
    setBusy(false);
  }

  return (
    <>
      {error ? (
        <Alert variant="destructive">
          {error instanceof ApiError ? error.message : text("failed")}
        </Alert>
      ) : null}
      <Button
        variant="outline"
        size="sm"
        className="self-start"
        loading={busy}
        onClick={() => void send()}
      >
        {text("mailAgain")}
      </Button>
    </>
  );
}

function EditContact({
  order,
  values,
  onClose,
}: {
  order: string;
  values: Record<string, unknown>;
  onClose: () => void;
}) {
  const text = useText();
  const orderLabels = useEntityLabels(ORDERS);
  const contactLabels = useEntityLabels(CONTACTS);
  const invalidateRecords = useInvalidateRecords();
  const [input, setInput] = useState(() =>
    Object.fromEntries(EDITABLE.map((field) => [field, String(values[field] ?? "")])),
  );
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const fieldErrors = (error instanceof ApiError && error.fieldErrors) || {};
  const label = (field: BuyerField) =>
    (field === "customerName" ? orderLabels : contactLabels).fieldLabel(field, field) +
    (REQUIRED_BUYER_FIELDS.has(field) ? " *" : "");

  async function save() {
    setBusy(true);
    setError(null);
    try {
      await invokeAction(ORDERS, "changeContact", { id: order, input });
      invalidateRecords();
      onClose();
    } catch (failure) {
      setError(failure);
      setBusy(false);
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
      <DialogContent aria-describedby={undefined} className="max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{text("contact")}</DialogTitle>
        </DialogHeader>
        <form
          className="mt-2 flex flex-col gap-4"
          onSubmit={(event) => {
            event.preventDefault();
            void save();
          }}
        >
          <p className="text-sm text-muted-foreground">{text("editContactHint")}</p>
          {error && Object.keys(fieldErrors).length === 0 ? (
            <Alert variant="destructive">
              {error instanceof ApiError ? error.message : text("failed")}
            </Alert>
          ) : null}
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            {EDITABLE.map((field) => (
              <Input
                key={field}
                label={label(field)}
                type={field === "email" ? "email" : "text"}
                required={REQUIRED_BUYER_FIELDS.has(field)}
                value={input[field]}
                onChange={(event) => {
                  const { value } = event.currentTarget;
                  setInput((before) => ({ ...before, [field]: value }));
                }}
                error={fieldErrors[field]?.join(", ")}
              />
            ))}
          </div>
          <div className="flex justify-end">
            <Button type="submit" loading={busy}>
              {text("save")}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
