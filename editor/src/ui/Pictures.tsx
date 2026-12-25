import { FileButton, IconButton, SelectableItem } from "@metap/ui";
import { Trash2, Upload } from "lucide-react";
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
      <FileButton
        variant="outline"
        size="sm"
        className="flex-none"
        loading={editor.busy.value === "upload"}
        disabled={blocked}
        accept={PICTURE_TYPES}
        onFiles={async ([file]) => {
          if (file && (await editor.upload(file))) onUploaded?.();
        }}
      >
        <Upload className="mr-2 h-4 w-4" aria-hidden />
        {t("Upload a picture")}
      </FileButton>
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
          <SelectableItem
            variant="tile"
            className="flex flex-col gap-1 border border-border p-1.5"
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
          </SelectableItem>
          {onDelete && !editor.readOnly.value && (
            <IconButton
              type="button"
              variant="ghost"
              size="xs"
              className="absolute right-1 top-1 bg-background/90 text-muted-foreground opacity-0 hover:text-destructive focus-visible:opacity-100 group-hover:opacity-100 [@media(pointer:coarse)]:opacity-100"
              disabled={blocked}
              aria-label={t("Delete {name}", { name: picture.name })}
              title={t("Delete {name}", { name: picture.name })}
              onClick={() => onDelete(picture)}
              icon={<Trash2 className="h-3.5 w-3.5" aria-hidden />}
            />
          )}
        </li>
      ))}
    </ul>
  );
}
