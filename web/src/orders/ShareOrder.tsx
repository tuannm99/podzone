import { ApiError, invokeAction, useInvalidateRecords } from "@metap/platform-ui";
import {
  Alert,
  Button,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  Input,
  toast,
} from "@metap/ui";
import { useState } from "react";
import { useText } from "../useText";

/** The page where the buyer follows the order: makes its link, copies it, and closes it. */
export function ShareOrder({ id, shareKey }: { id: string; shareKey: string }) {
  const text = useText();
  const invalidateRecords = useInvalidateRecords();
  const [open, setOpen] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const link = `${window.location.origin}/order/${shareKey}`;

  async function change(on: boolean) {
    setBusy(true);
    setError(null);
    try {
      await invokeAction("pod.orders", "share", { id, input: { open: on } });
      invalidateRecords();
    } catch (failure) {
      setError(failure);
    }
    setBusy(false);
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(link);
      toast(text("linkCopied"));
    } catch {
      // Without the right to the clipboard, the link can still be selected.
      toast(text("copyByHand"), { variant: "destructive" });
    }
  }

  return (
    <>
      <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
        {text("buyerPage")}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !busy && setOpen(next)}>
        <DialogContent aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle>{text("buyerPage")}</DialogTitle>
          </DialogHeader>
          <div className="mt-2 flex flex-col gap-4">
            <p className="text-sm text-muted-foreground">{text("buyerPageHint")}</p>
            {error ? (
              <Alert variant="destructive">
                {error instanceof ApiError ? error.message : text("failed")}
              </Alert>
            ) : null}
            {shareKey ? (
              <>
                <Input
                  label={text("linkForBuyer")}
                  readOnly
                  value={link}
                  onFocus={(event) => event.currentTarget.select()}
                />
                <div className="flex flex-wrap justify-end gap-2">
                  <Button variant="outline" loading={busy} onClick={() => void change(false)}>
                    {text("closeLink")}
                  </Button>
                  <Button onClick={() => void copy()}>{text("copyLink")}</Button>
                </div>
              </>
            ) : (
              <Button className="self-end" loading={busy} onClick={() => void change(true)}>
                {text("makeLink")}
              </Button>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
