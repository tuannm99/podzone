import { Button, toast, type ButtonProps } from "@metap/ui";
import { useRef, useState } from "react";
import { reasonOf } from "../reason";
import { upload } from "./files";
import type { Uploaded } from "./product";
import { useBlankText } from "./texts";

/** Picks a picture, sends it, and hands over what the server made of it. */
export function FileButton({
  kind,
  onUploaded,
  ...look
}: Pick<ButtonProps, "children" | "variant" | "size" | "aria-label"> & {
  kind: "photo" | "mask";
  onUploaded: (made: Uploaded, name: string) => void;
}) {
  const text = useBlankText();
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);

  async function send(file: File) {
    setBusy(true);
    try {
      onUploaded(await upload(file, kind), file.name.replace(/\.[^.]+$/, ""));
    } catch (failure) {
      const unreadable = failure instanceof DOMException;
      toast(unreadable ? text("notAPicture") : (reasonOf(failure) ?? text("failed")));
    }
    setBusy(false);
  }

  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        {...look}
        loading={busy}
        disabled={busy}
        onClick={() => input.current?.click()}
      />
      <input
        ref={input}
        type="file"
        hidden
        accept="image/png,image/jpeg,image/webp"
        onChange={(event) => {
          const file = event.currentTarget.files?.[0];
          event.currentTarget.value = "";
          if (file) void send(file);
        }}
      />
    </>
  );
}
