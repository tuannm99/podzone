import { errorReason } from "@metap/platform-ui";
import { FileButton, toast, type ButtonProps } from "@metap/ui";
import { useState } from "react";
import { upload } from "./files";
import type { Uploaded } from "./product";
import { useBlankText } from "./texts";

/** Picks a picture, sends it, and hands over what the server made of it. */
export function UploadButton({
  kind,
  onUploaded,
  children,
}: Pick<ButtonProps, "children"> & {
  kind: "photo" | "mask";
  onUploaded: (made: Uploaded, name: string) => void;
}) {
  const text = useBlankText();
  const [busy, setBusy] = useState(false);

  async function send(file: File) {
    setBusy(true);
    try {
      onUploaded(await upload(file, kind), file.name.replace(/\.[^.]+$/, ""));
    } catch (failure) {
      const unreadable = failure instanceof DOMException;
      toast(unreadable ? text("notAPicture") : (errorReason(failure) ?? text("failed")));
    }
    setBusy(false);
  }

  return (
    <FileButton
      variant="outline"
      size="sm"
      loading={busy}
      accept="image/png,image/jpeg,image/webp"
      onFiles={([file]) => file && void send(file)}
    >
      {children}
    </FileButton>
  );
}
