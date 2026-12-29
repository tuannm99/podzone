import {
  ApiError,
  formatAmount,
  invokeAction,
  useCanAccessEntity,
  useInvalidateRecords,
  useLocale,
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
  Textarea,
} from "@metap/ui";
import { useState, type ReactNode } from "react";
import { useText } from "../useText";
import { Value } from "./parts";
import { dayOf, dayText, openOf, REFUNDS, type Owing } from "./refund";

type Payment = {
  amount: string;
  currency: string;
  paidOn: string;
  reference?: string | null;
  status: "paid" | "taken_back";
  takenBackReason?: string | null;
  buyerMail?: string | null;
};

/** What goes back to the buyer of an order, and each payment. Nothing when nothing does. */
export function Refund({ order }: { order: ApiRecord }) {
  const text = useText();
  const { locale } = useLocale();
  const maySee = useCanAccessEntity(REFUNDS);
  const data = order.data as unknown as Owing;
  const { data: payments = [] } = useRecords<Payment>(
    REFUNDS,
    { orderId: order.id },
    100,
    maySee && Boolean(data.refundStatus),
    { sort: "-createdAt" },
  );
  if (!data.refundStatus) return null;
  return (
    <SectionCard
      title={text("moneyBack")}
      actions={<Value entity="pod.orders" record={order} field="refundStatus" />}
    >
      <div className="flex flex-col gap-3">
        {data.refundStatus === "owed" ? (
          <div className="flex items-center justify-between gap-3">
            <p className="text-lg font-semibold tabular-nums">
              {formatAmount(openOf(data), locale, data.currency)}
            </p>
            {order.capabilities.canUpdate ? <PayBack order={order.id} owing={data} /> : null}
          </div>
        ) : null}
        {payments.length > 0 ? (
          <ul className="flex flex-col divide-y divide-border text-sm">
            {payments.map((payment) => (
              <li key={payment.id} className="flex items-start justify-between gap-3 py-2">
                <div className="min-w-0">
                  <p className={payment.data.status === "taken_back" ? "line-through" : ""}>
                    {formatAmount(payment.data.amount, locale, payment.data.currency)} ·{" "}
                    {dayText(payment.data.paidOn, locale)}
                  </p>
                  <p className="break-words text-xs text-muted-foreground">
                    {payment.data.status === "taken_back"
                      ? text("takenBack", { reason: payment.data.takenBackReason ?? "" })
                      : payment.data.reference}
                  </p>
                  {payment.data.status === "paid" && payment.data.buyerMail ? (
                    <p className="text-xs text-muted-foreground">
                      {text("mailToBuyer")}:{" "}
                      <Value entity={REFUNDS} record={payment} field="buyerMail" />
                    </p>
                  ) : null}
                </div>
                {payment.data.status === "paid" && order.capabilities.canUpdate ? (
                  <TakeBack payment={payment.id} />
                ) : null}
              </li>
            ))}
          </ul>
        ) : null}
      </div>
    </SectionCard>
  );
}

/** Notes that a person paid the buyer all that is open. */
export function PayBack({ order, owing }: { order: string; owing: Owing }) {
  const text = useText();
  const { locale } = useLocale();
  const [payment, setPayment] = usePayment();
  const open = openOf(owing);
  return (
    <Ask
      button={text("markPaidBack")}
      title={text("markPaidBack")}
      submit={text("markPaidBack")}
      ready={payment.paidOn !== ""}
      run={() =>
        invokeAction("pod.orders", "payBack", {
          id: order,
          input: { amount: String(open), ...payment },
        })
      }
    >
      <p className="text-lg font-semibold tabular-nums">
        {formatAmount(open, locale, owing.currency)}
      </p>
      <p className="text-sm text-muted-foreground">{text("markPaidBackHint")}</p>
      <PaymentFields payment={payment} onChange={setPayment} />
    </Ask>
  );
}

export const usePayment = () => useState(() => ({ paidOn: dayOf(new Date()), reference: "" }));
type Paid = ReturnType<typeof usePayment>[0];

/** When it was paid, and with which number. */
export function PaymentFields({
  payment,
  onChange,
}: {
  payment: Paid;
  onChange: (payment: Paid) => void;
}) {
  const text = useText();
  return (
    <>
      <Input
        type="date"
        label={text("paidOn")}
        required
        value={payment.paidOn}
        onChange={(event) => onChange({ ...payment, paidOn: event.currentTarget.value })}
      />
      <Input
        label={text("paymentNumber")}
        helperText={text("noNamesHere")}
        maxLength={100}
        value={payment.reference}
        onChange={(event) => onChange({ ...payment, reference: event.currentTarget.value })}
      />
    </>
  );
}

function TakeBack({ payment }: { payment: string }) {
  const text = useText();
  const [reason, setReason] = useState("");
  return (
    <Ask
      button={text("takeBack")}
      title={text("takeBack")}
      submit={text("takeBack")}
      destructive
      ready={reason.trim() !== ""}
      run={() => invokeAction(REFUNDS, "takeBack", { id: payment, input: { reason } })}
    >
      <p className="text-sm text-muted-foreground">{text("takeBackHint")}</p>
      <Textarea
        label={text("whyTakeBack")}
        required
        maxLength={2000}
        value={reason}
        onChange={(event) => setReason(event.currentTarget.value)}
      />
    </Ask>
  );
}

/** A button that asks for something in a dialog and then does it. */
export function Ask({
  button,
  title,
  submit,
  ready,
  destructive = false,
  outline = false,
  run,
  children,
}: {
  button: string;
  title: string;
  submit: string;
  ready: boolean;
  destructive?: boolean;
  outline?: boolean;
  run: () => Promise<unknown>;
  children: ReactNode;
}) {
  const text = useText();
  const invalidateRecords = useInvalidateRecords();
  const [open, setOpen] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  async function go() {
    setBusy(true);
    setError(null);
    try {
      await run();
      setOpen(false);
    } catch (failure) {
      setError(failure);
    }
    // Also after a refusal: somebody else may have been faster.
    invalidateRecords();
    setBusy(false);
  }

  return (
    <>
      <Button
        size="sm"
        variant={destructive ? "ghost" : outline ? "outline" : "default"}
        onClick={() => {
          setError(null);
          setOpen(true);
        }}
      >
        {button}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !busy && setOpen(next)}>
        <DialogContent aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
          </DialogHeader>
          <form
            className="mt-2 flex flex-col gap-4"
            onSubmit={(event) => {
              event.preventDefault();
              void go();
            }}
          >
            {children}
            {error ? (
              <Alert variant="destructive">
                {error instanceof ApiError ? error.message : text("failed")}
              </Alert>
            ) : null}
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                disabled={busy}
                onClick={() => setOpen(false)}
              >
                {text("notNow")}
              </Button>
              <Button
                type="submit"
                variant={destructive ? "destructive" : "default"}
                loading={busy}
                disabled={!ready}
              >
                {submit}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
