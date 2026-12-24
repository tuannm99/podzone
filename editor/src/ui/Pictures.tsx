import { Button } from "@metap/ui";
import { Trash2, Upload } from "lucide-react";
import { useRef } from "react";
import { nameOfPlace } from "../names";
import type { Picture } from "../state/home";
import { PICTURE_TYPES } from "../state/importPicture";
import { t } from "../texts";
import { useDesk } from "./context";
import { Note } from "./controls";

/** The places with a design that share a part of the product with the shown one. */
function useConflicts() {
  const { editor } = useDesk();
  return editor.conflicts(editor.sideName.value).map(nameOfPlace).join(", ");
}

/** Whether no picture can be put on the shown side now. */
function useBlocked() {
  const { editor } = useDesk();
  const conflicts = useConflicts();
  return editor.readOnly.value || !!editor.busy.value || !!conflicts;
}

/** Puts a file on the shown side. */
export function UploadPicture({ onUploaded }: { onUploaded?: () => void }) {
  const { editor } = useDesk();
  const input = useRef<HTMLInputElement>(null);
  const conflicts = useConflicts();
  const blocked = useBlocked();
  return (
    <>
      {conflicts && (
        <Note role="status">
          {t(
            "This place shares a part of the product with: {places}. Remove the design there to print here.",
            { places: conflicts },
          )}
        </Note>
      )}
      <Button
        variant="outline"
        size="sm"
        className="flex-none"
        loading={editor.busy.value === "upload"}
        disabled={blocked}
        onClick={() => input.current?.click()}
      >
        <Upload className="mr-2 h-4 w-4" aria-hidden />
        {t("Upload a picture")}
      </Button>
      <input
        ref={input}
        type="file"
        hidden
        accept={PICTURE_TYPES}
        aria-label={t("Picture file")}
        onChange={async (event) => {
          const file = event.target.files?.[0];
          // So that choosing the same file again is noticed.
          event.target.value = "";
          if (file && (await editor.upload(file))) onUploaded?.();
        }}
      />
    </>
  );
}

export function PictureGrid({
  pictures,
  onDelete,
}: {
  pictures: Picture[];
  onDelete?: (picture: Picture) => void;
}) {
  const { editor } = useDesk();
  const blocked = useBlocked();
  return (
    <ul className="grid grid-cols-[repeat(auto-fill,minmax(5.5rem,1fr))] gap-2">
      {pictures.map((picture) => (
        <li key={picture.id} className="group relative">
          <button
            type="button"
            className="flex w-full flex-col gap-1 rounded-lg border border-border p-1.5 text-xs enabled:hover:border-primary disabled:opacity-60 focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
            disabled={blocked}
            title={picture.name}
            onClick={() => editor.addPicture(picture)}
          >
            {/* The editor loads the same address with CORS, and browsers may reuse this answer. */}
            <img
              className="h-[4.5rem] w-full rounded bg-muted object-contain"
              src={picture.previewUrl}
              crossOrigin="anonymous"
              alt=""
              loading="lazy"
            />
            <span className="w-full truncate">{picture.name}</span>
          </button>
          {onDelete && !editor.readOnly.value && (
            <button
              type="button"
              className="absolute right-1 top-1 rounded bg-background/90 p-1 text-muted-foreground opacity-0 hover:text-destructive focus-visible:opacity-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring group-hover:opacity-100 [@media(pointer:coarse)]:opacity-100"
              disabled={blocked}
              aria-label={t("Delete {name}", { name: picture.name })}
              title={t("Delete {name}", { name: picture.name })}
              onClick={() => onDelete(picture)}
            >
              <Trash2 className="h-3.5 w-3.5" aria-hidden />
            </button>
          )}
        </li>
      ))}
    </ul>
  );
}
