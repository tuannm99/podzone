import { ApiError, invokeAction, useInvalidateRecords } from "@metap/platform-ui";
import { Alert, Button, Dialog, DialogContent, DialogHeader, DialogTitle } from "@metap/ui";
import { useState } from "react";
import { useText } from "../useText";

/** Takes who ordered out of an order that is done. */
export function ForgetBuyer({ order }: { order: string }) {
  const text = useText();
  const invalidateRecords = useInvalidateRecords();
  const [open, setOpen] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  async function forget() {
    setBusy(true);
    setError(null);
    try {
      await invokeAction("pod.orders", "forgetBuyer", { id: order, input: {} });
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
        {text("forgetBuyer")}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !busy && setOpen(next)}>
        <DialogContent aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle>{text("forgetBuyer")}</DialogTitle>
          </DialogHeader>
          <form
            className="mt-2 flex flex-col gap-4"
            onSubmit={(event) => {
              event.preventDefault();
              void forget();
            }}
          >
            <p className="text-sm text-muted-foreground">{text("forgetBuyerHint")}</p>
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
                {text("keepBuyer")}
              </Button>
              <Button type="submit" variant="destructive" loading={busy}>
                {text("forgetBuyer")}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
