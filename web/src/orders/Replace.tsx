import {
  ApiErrorMessage,
  invokeAction,
  useAsyncAction,
  useInvalidateRecords,
  useNavigationAdapter,
  useRecords,
} from "@metap/platform-ui";
import {
  Button,
  Checkbox,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  Input,
  Textarea,
} from "@metap/ui";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { Loading } from "../Loading";
import { useText } from "../useText";
import { asked, currentFirst } from "./again";
import { PartnerOptions, type PartnerOption } from "./parts";

const WORK = "pod.fulfillments";

/** A dialog with the partners that can do the work. The action goes to the work that goes on, if it is a new one. */
function ChooseDialog({
  id,
  title,
  action,
  input,
  lines,
  ready = true,
  current,
  leaveOutCurrent = false,
  children,
  onClose,
}: {
  id: string;
  title: string;
  action: string;
  /** What the action takes next to the partner. */
  input?: Record<string, unknown>;
  /** What to print again. Empty means the work as it is. */
  lines?: { lineId: string; quantity: number }[];
  /** Whether the form is filled in. */
  ready?: boolean;
  /** The partner that has the work now. */
  current?: string;
  leaveOutCurrent?: boolean;
  children?: ReactNode;
  onClose: () => void;
}) {
  const text = useText();
  const nav = useNavigationAdapter();
  const invalidateRecords = useInvalidateRecords();
  const { busy, run } = useAsyncAction();
  const { data, error } = useQuery({
    queryKey: ["record", WORK, id, "partnerOptions", lines],
    queryFn: () =>
      invokeAction<{ currency: string; options: PartnerOption[] }>(WORK, "partnerOptions", {
        id,
        input: lines ? { lines } : {},
      }),
    enabled: lines === undefined || lines.length > 0,
    placeholderData: keepPreviousData,
  });
  const choose = (partnerId: string) =>
    run(async () => {
      const next = await invokeAction<{ id: string }>(WORK, action, {
        id,
        input: { ...input, partnerId },
      });
      invalidateRecords();
      onClose();
      if (next.id !== id) nav.navigate(nav.toRecordDetail(WORK, next.id));
    });
  return (
    <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
      <DialogContent aria-describedby={undefined} className="max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <div className="mt-2 flex flex-col gap-4">
          {children}
          {error ? <ApiErrorMessage error={error} /> : null}
          {!data && !error && lines?.length !== 0 ? <Loading /> : null}
          {data ? (
            <PartnerOptions
              options={currentFirst(data.options, current, leaveOutCurrent)}
              currency={data.currency}
              action={(option) => (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!option.eligible || !ready || busy || lines?.length === 0}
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

/** Gives blocked work to a partner that a person picks. */
export function Reroute(props: { id: string; title: string; onClose: () => void }) {
  return <ChooseDialog {...props} action="reroute" />;
}

/** Gives work to another partner. One that started may still ask for money. */
export function AnotherPartner({
  started,
  ...props
}: {
  id: string;
  title: string;
  current: string;
  started: boolean;
  onClose: () => void;
}) {
  const text = useText();
  const [reason, setReason] = useState("");
  const [cost, setCost] = useState("");
  return (
    <ChooseDialog
      {...props}
      action="changePartner"
      input={started ? { reason, fulfillmentCost: cost || null } : {}}
      ready={!started || reason.trim() !== ""}
      leaveOutCurrent
    >
      <p className="text-sm text-muted-foreground">
        {text(started ? "otherPartnerStarted" : "otherPartnerHint")}
      </p>
      {started ? (
        <>
          <Textarea
            label={text("otherPartnerWhy")}
            required
            rows={2}
            maxLength={2000}
            value={reason}
            onChange={(event) => setReason(event.currentTarget.value)}
          />
          <Input
            label={text("stillAsked")}
            inputMode="decimal"
            placeholder="0"
            value={cost}
            onChange={(event) => setCost(event.currentTarget.value)}
          />
        </>
      ) : null}
    </ChooseDialog>
  );
}

type Line = {
  title: string;
  sku: string;
  color?: string | null;
  size?: string | null;
  quantity: number;
};

/** Prints lines of shipped work once more for the buyer, who pays nothing for it. */
export function PrintAgain({
  artwork,
  ...props
}: {
  id: string;
  title: string;
  current: string;
  /** Whether the design was wrong. The one that is approved now is right then. */
  artwork: boolean;
  onClose: () => void;
}) {
  const text = useText();
  const { data: lines } = useRecords<Line>(
    "pod.order_lines",
    { fulfillmentId: props.id },
    100,
    true,
    {
      sort: "position",
    },
  );
  const [pieces, setPieces] = useState<Record<string, string>>({});
  const [newDesign, setNewDesign] = useState(artwork);
  if (!lines) return <Loading />;
  const chosen = asked(lines, pieces);
  return (
    <ChooseDialog
      {...props}
      action="printAgain"
      lines={chosen ?? []}
      ready={chosen !== null}
      input={{ lines: chosen, newDesign }}
    >
      <p className="text-sm text-muted-foreground">{text("printAgainHint")}</p>
      <ul className="flex flex-col gap-3">
        {lines.map(({ id, data }) => (
          <li key={id} className="flex items-center justify-between gap-4 text-sm">
            <span className="min-w-0">
              {data.title}
              <span className="block text-xs text-muted-foreground">
                {[data.sku, data.color, data.size].filter(Boolean).join(" / ")}
              </span>
            </span>
            <span className="flex shrink-0 items-center gap-2">
              <Input
                type="number"
                min={0}
                max={data.quantity}
                className="w-20 text-right"
                aria-label={text("piecesOf", { name: data.sku })}
                value={pieces[id] ?? String(data.quantity)}
                onChange={(event) => {
                  const { value } = event.currentTarget;
                  setPieces((before) => ({ ...before, [id]: value }));
                }}
              />
              <span className="text-muted-foreground">/ {data.quantity}</span>
            </span>
          </li>
        ))}
      </ul>
      <label className="flex items-center gap-2 text-sm">
        <Checkbox checked={newDesign} onCheckedChange={(on) => setNewDesign(on === true)} />
        {text("newDesign")}
      </label>
    </ChooseDialog>
  );
}
