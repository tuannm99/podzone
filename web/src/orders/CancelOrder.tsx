import { ApiError, invokeAction, useInvalidateRecords } from "@metap/platform-ui";
import {
  Alert,
  Button,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  Textarea,
} from "@metap/ui";
import { useState } from "react";
import { useText } from "../useText";

/** Cancels all parts of an order, while no partner has started. */
export function CancelOrder({ id }: { id: string }) {
  const text = useText();
  const invalidateRecords = useInvalidateRecords();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  async function cancel() {
    setBusy(true);
    setError(null);
    try {
      await invokeAction("pod.orders", "cancel", { id, input: { cancelReason: reason } });
      setOpen(false);
      invalidateRecords();
    } catch (failure) {
      setError(failure);
    }
    setBusy(false);
  }

  return (
    <>
      <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
        {text("cancelOrder")}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !busy && setOpen(next)}>
        <DialogContent aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle>{text("cancelOrder")}</DialogTitle>
          </DialogHeader>
          <form
            className="mt-2 flex flex-col gap-4"
            onSubmit={(event) => {
              event.preventDefault();
              void cancel();
            }}
          >
            <p className="text-sm text-muted-foreground">{text("cancelOrderHint")}</p>
            {error ? (
              <Alert variant="destructive">
                {error instanceof ApiError ? error.message : text("failed")}
              </Alert>
            ) : null}
            <Textarea
              label={text("cancelReason")}
              required
              maxLength={2000}
              value={reason}
              onChange={(event) => setReason(event.currentTarget.value)}
            />
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                disabled={busy}
                onClick={() => setOpen(false)}
              >
                {text("keepOrder")}
              </Button>
              <Button
                type="submit"
                variant="destructive"
                loading={busy}
                disabled={reason.trim() === ""}
              >
                {text("cancelOrder")}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
