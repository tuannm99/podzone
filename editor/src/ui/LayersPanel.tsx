import { Input } from "@metap/ui";
import {
  ArrowDown,
  ArrowUp,
  Brush,
  ChevronDown,
  ChevronRight,
  Copy,
  CornerLeftDown,
  Eye,
  EyeOff,
  FolderMinus,
  FolderPlus,
  Lock,
  LockOpen,
  Shapes,
  Trash2,
  Type,
} from "lucide-react";
import { useState, type DragEvent, type MouseEvent } from "react";
import { drop, reorder } from "../core/commands";
import { MAX_NAME, subtree, type Layer, type Place } from "../core/document";
import { t } from "../texts";
import { cn } from "./cn";
import { useDesk } from "./context";
import { Note, ToolButton } from "./controls";

export type LayerRow = { layer: Layer; depth: number };

/** The topmost layer first. Those in a closed group are left out. */
export function rowsOf(layers: Layer[], closed: ReadonlySet<string>, depth = 0): LayerRow[] {
  return [...layers]
    .reverse()
    .flatMap((layer) => [
      { layer, depth },
      ...(layer.type === "group" && !closed.has(layer.id)
        ? rowsOf(layer.layers, closed, depth + 1)
        : []),
    ]);
}

/** Puts a layer in the gap above the row with this number. */
export function dropAt(
  place: Place,
  rows: LayerRow[],
  id: string,
  gap: number,
  closed: ReadonlySet<string>,
): Place {
  const moved = rows.find((row) => row.layer.id === id)?.layer;
  if (!moved) return place;
  // The rows of a group move with it.
  const inside = new Set(subtree(moved).map((layer) => layer.id));
  const above = rows.slice(0, gap).findLast((row) => !inside.has(row.layer.id))?.layer;
  if (!above) return drop(place, id, "top");
  const into = above.type === "group" && !closed.has(above.id);
  return drop(place, id, into ? { into: above.id } : { below: above.id });
}

/** The layers of the shown side. */
export function LayersPanel() {
  const { editor } = useDesk();
  const [closed, setClosed] = useState<ReadonlySet<string>>(new Set());
  const [renaming, setRenaming] = useState("");
  const [dragged, setDragged] = useState("");
  const [gap, setGap] = useState<number>();

  const place = editor.settled.value;
  const rows = rowsOf(place.layers, closed);
  const selection = editor.selection.value;
  const readOnly = editor.readOnly.value;

  function toggle(id: string) {
    const next = new Set(closed);
    if (!next.delete(id)) next.add(id);
    setClosed(next);
  }
  // With Shift or Ctrl the layer joins the selection or leaves it.
  function pick(id: string, event: MouseEvent) {
    if (!event.shiftKey && !event.ctrlKey && !event.metaKey) editor.select([id]);
    else if (selection.includes(id)) editor.select(selection.filter((item) => item !== id));
    else editor.select([...selection, id]);
  }
  function over(event: DragEvent<HTMLElement>, index: number) {
    if (!dragged) return;
    event.preventDefault();
    const { top, height } = event.currentTarget.getBoundingClientRect();
    setGap(event.clientY > top + height / 2 ? index + 1 : index);
  }
  function endDrag(done: boolean) {
    if (done && dragged && gap !== undefined) {
      const next = dropAt(place, rows, dragged, gap, closed);
      if (next !== place) editor.commit(t("Change the order"), next);
    }
    setDragged("");
    setGap(undefined);
  }

  return (
    <>
      <LayerTools />
      {rows.length === 0 && (
        <Note>
          {t("Nothing is printed on this side. Add a picture, a text or a shape to begin.")}
        </Note>
      )}
      <ul className="flex flex-col gap-0.5">
        {rows.map(({ layer, depth }, index) => (
          <li
            key={layer.id}
            draggable={!readOnly && renaming !== layer.id}
            onDragStart={(event) => {
              event.dataTransfer.effectAllowed = "move";
              setDragged(layer.id);
            }}
            onDragOver={(event) => over(event, index)}
            onDrop={(event) => {
              event.preventDefault();
              endDrag(true);
            }}
            onDragEnd={() => endDrag(false)}
            style={{ paddingLeft: `${0.25 + depth}rem` }}
            className={cn(
              "flex min-h-10 items-center gap-1 rounded-md border-y-2 border-transparent",
              selection.includes(layer.id) && "bg-primary/10",
              gap === index && "border-t-primary",
              gap === index + 1 && index === rows.length - 1 && "border-b-primary",
            )}
          >
            <ToolButton
              icon={layer.hidden ? EyeOff : Eye}
              label={t(layer.hidden ? "Show {name}" : "Hide {name}", { name: layer.name })}
              disabled={readOnly}
              onClick={() =>
                editor.configure(layer.hidden ? t("Show") : t("Hide"), [layer.id], {
                  hidden: !layer.hidden,
                })
              }
            />
            {layer.type === "group" ? (
              <ToolButton
                icon={closed.has(layer.id) ? ChevronRight : ChevronDown}
                label={t("Layers in {name}", { name: layer.name })}
                aria-expanded={!closed.has(layer.id)}
                onClick={() => toggle(layer.id)}
              />
            ) : (
              <Thumb layer={layer} />
            )}
            {renaming === layer.id ? (
              <NameInput
                layer={layer}
                onDone={(name) => {
                  setRenaming("");
                  if (name && name !== layer.name) {
                    editor.configure(t("Rename"), [layer.id], { name });
                  }
                }}
              />
            ) : (
              <button
                type="button"
                className={cn(
                  "h-9 min-w-0 flex-1 truncate text-left text-sm focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring",
                  layer.hidden && "opacity-50",
                )}
                aria-pressed={selection.includes(layer.id)}
                title={t("{name} (double click to rename)", { name: layer.name })}
                onClick={(event) => pick(layer.id, event)}
                onDoubleClick={() => !readOnly && setRenaming(layer.id)}
                onKeyDown={(event) => {
                  if (event.key === "F2" && !readOnly) setRenaming(layer.id);
                }}
              >
                {layer.name || t("Layer")}
              </button>
            )}
            <ToolButton
              icon={layer.locked ? Lock : LockOpen}
              className={layer.locked ? undefined : "opacity-40"}
              label={t(layer.locked ? "Unlock {name}" : "Lock {name}", { name: layer.name })}
              disabled={readOnly}
              onClick={() =>
                editor.configure(layer.locked ? t("Unlock") : t("Lock"), [layer.id], {
                  locked: !layer.locked,
                })
              }
            />
          </li>
        ))}
      </ul>
    </>
  );
}

function LayerTools() {
  const { editor } = useDesk();
  const fixed = editor.readOnly.value || editor.selection.value.length === 0;
  const shift = (label: string, by: 1 | -1) =>
    editor.commit(label, reorder(editor.settled.value, editor.selection.value, by));
  return (
    <div className="flex flex-wrap" role="toolbar" aria-label={t("Layers")}>
      <ToolButton
        icon={ArrowUp}
        label={t("Move up")}
        hint={`${t("Move up")} (Ctrl+])`}
        disabled={fixed}
        onClick={() => shift(t("Move up"), 1)}
      />
      <ToolButton
        icon={ArrowDown}
        label={t("Move down")}
        hint={`${t("Move down")} (Ctrl+[)`}
        disabled={fixed}
        onClick={() => shift(t("Move down"), -1)}
      />
      <ToolButton
        icon={Copy}
        label={t("Duplicate")}
        hint={`${t("Duplicate")} (Ctrl+J)`}
        disabled={fixed}
        onClick={() => editor.duplicate()}
      />
      <ToolButton
        icon={FolderPlus}
        label={t("Group")}
        hint={`${t("Group")} (Ctrl+G)`}
        disabled={fixed}
        onClick={() => editor.group()}
      />
      <ToolButton
        icon={FolderMinus}
        label={t("Ungroup")}
        hint={`${t("Ungroup")} (Ctrl+Shift+G)`}
        disabled={fixed}
        onClick={() => editor.ungroup()}
      />
      <ToolButton
        icon={Trash2}
        label={t("Delete")}
        hint={`${t("Delete")} (Del)`}
        disabled={fixed || editor.locked.value}
        onClick={() => editor.remove()}
      />
    </div>
  );
}

function Thumb({ layer }: { layer: Exclude<Layer, { type: "group" }> }) {
  const { editor } = useDesk();
  const box = "grid h-8 w-8 flex-none place-items-center rounded text-muted-foreground";
  const icon = { text: Type, shape: Shapes, paint: Brush };
  const Icon = layer.type === "image" ? undefined : icon[layer.type];
  return (
    <>
      {layer.clip && (
        <CornerLeftDown
          className="h-4 w-4 flex-none text-muted-foreground"
          aria-label={t("Shown only on the layer below")}
        />
      )}
      {Icon ? (
        <span className={box}>
          <Icon className="h-[18px] w-[18px]" aria-hidden />
        </span>
      ) : (
        <img
          className={cn(box, "bg-muted object-contain", layer.hidden && "opacity-50")}
          src={
            layer.type === "image" ? editor.pictures.value[layer.pictureId]?.previewUrl : undefined
          }
          crossOrigin="anonymous"
          alt=""
        />
      )}
    </>
  );
}

function NameInput({ layer, onDone }: { layer: Layer; onDone: (name: string) => void }) {
  return (
    <div className="min-w-0 flex-1">
      {" "}
      <Input
        density="compact"
        aria-label={t("Name of the layer")}
        autoFocus
        maxLength={MAX_NAME}
        defaultValue={layer.name}
        onKeyDown={(event) => {
          const input = event.currentTarget;
          if (event.key === "Escape") input.value = layer.name;
          if (event.key === "Escape" || event.key === "Enter") input.blur();
        }}
        onBlur={(event) => onDone(event.target.value.trim().slice(0, MAX_NAME))}
      />
    </div>
  );
}
