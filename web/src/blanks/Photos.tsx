import { CSRF_HEADER_NAME, readCsrfCookie } from "@metap/platform-ui";
import {
  Alert,
  Button,
  Checkbox,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  EmptyState,
  SectionCard,
  Select,
  toast,
} from "@metap/ui";
import { useState, type ReactNode } from "react";
import { Corners } from "./Corners";
import { FileButton } from "./FileButton";
import {
  addView,
  changeView,
  hideSide,
  isUsable,
  removeView,
  replacePhoto,
  showSide,
  type Content,
  type Kind,
  type View,
} from "./product";
import { useBlankText } from "./texts";

const KINDS: Kind[] = ["angle", "detail", "scene"];

type Change = (change: (content: Content) => Content) => void;
type Props = { content: Content; links: Record<string, string>; onChange: Change };

/** The photos of the product, one at a time, and where each shows the print areas. */
export function Photos({ content, links, onChange }: Props) {
  const text = useBlankText();
  const [chosen, setChosen] = useState(0);
  const view = content.views[Math.min(chosen, content.views.length - 1)];
  const add = (
    <FileButton
      kind="photo"
      onUploaded={(made, name) => {
        onChange((before) => addView(before, name, made));
        setChosen(content.views.length);
      }}
    >
      {text("addPhoto")}
    </FileButton>
  );
  return (
    <SectionCard title={text("photos")} description={text("photosHint")} actions={add}>
      {view ? (
        <div className="flex flex-col gap-4">
          <div className="flex gap-2 overflow-x-auto p-0.5">
            {content.views.map((one, index) => (
              <button
                key={one.name}
                type="button"
                aria-pressed={one === view}
                onClick={() => setChosen(index)}
                className={`w-20 shrink-0 rounded-md border p-1 text-xs ${
                  one === view ? "border-primary ring-1 ring-primary" : "border-border"
                }`}
              >
                <img
                  src={links[one.base]}
                  alt=""
                  className="mb-1 aspect-square w-full rounded-sm bg-muted object-cover"
                />
                <span className="block truncate">{one.name}</span>
              </button>
            ))}
          </div>
          <Photo key={view.name} view={view} content={content} links={links} onChange={onChange} />
        </div>
      ) : (
        <EmptyState title={text("noPhotos")} description={text("noPhotosHint")} />
      )}
    </SectionCard>
  );
}

function Photo({ view, content, links, onChange }: Props & { view: View }) {
  const text = useBlankText();
  const [drawn, setDrawn] = useState<string>();
  const [drawing, setDrawing] = useState(false);
  const set = (part: Partial<View>) =>
    onChange((before) => changeView(before, view.name, (one) => ({ ...one, ...part })));
  const setSurface = (side: string, part: object) =>
    onChange((before) =>
      changeView(before, view.name, (one) => ({
        ...one,
        surfaces: one.surfaces.map((old) => (old.side === side ? { ...old, ...part } : old)),
      })),
    );
  const usable = view.surfaces.every((one) => isUsable(one.corners));

  async function testPrint() {
    setDrawing(true);
    try {
      const response = await fetch("/blank-products/test-print", {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json", [CSRF_HEADER_NAME]: readCsrfCookie() ?? "" },
        body: JSON.stringify({
          view: { ...view, folds: undefined },
          sides: content.sides,
          color: { name: "" },
        }),
      });
      if (!response.ok) {
        const refused = (await response.json()) as { error?: { message?: string } };
        throw new Error(refused.error?.message);
      }
      setDrawn(URL.createObjectURL(await response.blob()));
    } catch (failure) {
      toast((failure instanceof Error && failure.message) || text("failed"));
    }
    setDrawing(false);
  }

  function close() {
    if (drawn) URL.revokeObjectURL(drawn);
    setDrawn(undefined);
  }

  return (
    <div className="grid items-start gap-6 md:grid-cols-5">
      <div className="flex flex-col gap-2 md:col-span-3">
        <Corners
          photo={links[view.base]}
          surfaces={view.surfaces}
          onChange={(side, corners) => setSurface(side, { corners })}
        />
        {usable ? null : <Alert variant="destructive">{text("notUsable")}</Alert>}
        <p className="text-xs text-muted-foreground">{text("corners")}</p>
        <div className="flex flex-wrap gap-2">
          <Button
            size="sm"
            variant="outline"
            loading={drawing}
            disabled={drawing || !usable || view.surfaces.length === 0}
            onClick={() => void testPrint()}
          >
            {text("testPrint")}
          </Button>
          <FileButton
            kind="photo"
            onUploaded={(made) => onChange((before) => replacePhoto(before, view.name, made))}
          >
            {text("replacePhoto")}
          </FileButton>
          <Button
            size="sm"
            variant="ghost"
            onClick={() => onChange((before) => removeView(before, view.name))}
          >
            {text("removePhoto")}
          </Button>
        </div>
      </div>
      <div className="flex flex-col gap-5 md:col-span-2">
        <Select
          label={text("kind")}
          options={KINDS.map((value) => ({ value, label: text(value) }))}
          value={view.kind}
          onValueChange={(kind) => kind && set({ kind: kind as Kind })}
        />
        <Group title={text("shows")}>
          {content.sides.map((side) => {
            const surface = view.surfaces.find((one) => one.side === side.name);
            return (
              <Checkbox
                key={side.name}
                label={side.name}
                checked={!!surface}
                onCheckedChange={(shown) =>
                  onChange((before) =>
                    shown
                      ? showSide(before, view.name, side.name)
                      : hideSide(before, view.name, side.name),
                  )
                }
              />
            );
          })}
        </Group>
        {content.colors.length > 1 ? (
          <Group title={text("colorPhotos")} hint={text("colorPhotosHint")}>
            {content.colors.slice(1).map((color) => (
              <Slot
                key={color.name}
                label={color.name}
                kind="photo"
                file={view.bases?.[color.name]}
                onChange={(file) => {
                  const { [color.name]: _, ...others } = view.bases ?? {};
                  set({ bases: file ? { ...others, [color.name]: file } : others });
                }}
              />
            ))}
          </Group>
        ) : null}
        <Group title={text("masks")} hint={text("masksHint")}>
          <Slot
            label={text("productMask")}
            kind="mask"
            file={view.mask}
            onChange={(mask) => set({ mask })}
          />
          {view.surfaces.map((surface) => (
            <Slot
              key={surface.side}
              label={text("inkMask", { side: surface.side })}
              kind="mask"
              file={surface.mask}
              onChange={(mask) => setSurface(surface.side, { mask })}
            />
          ))}
        </Group>
        {view.surfaces.map((surface) => (
          <label key={surface.side} className="flex flex-col gap-1.5 text-sm">
            {text("bend", { side: surface.side })}
            <input
              type="range"
              min={0}
              max={40}
              value={surface.displacementPx}
              className="accent-primary"
              onChange={(event) =>
                setSurface(surface.side, { displacementPx: Number(event.currentTarget.value) })
              }
            />
          </label>
        ))}
      </div>
      <Dialog open={!!drawn} onOpenChange={(open) => !open && close()}>
        <DialogContent className="max-w-2xl">
          <DialogHeader>
            <DialogTitle>{text("testPrint")}</DialogTitle>
            <DialogDescription>{text("testPrintHint")}</DialogDescription>
          </DialogHeader>
          <img src={drawn} alt={text("testPrint")} className="w-full rounded-md" />
        </DialogContent>
      </Dialog>
    </div>
  );
}

function Group({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-1 text-sm font-medium">{title}</legend>
      {hint ? <p className="text-xs text-muted-foreground">{hint}</p> : null}
      {children}
    </fieldset>
  );
}

function Slot({
  label,
  kind,
  file,
  onChange,
}: {
  label: string;
  kind: "photo" | "mask";
  file: string | undefined;
  onChange: (file: string) => void;
}) {
  const text = useBlankText();
  return (
    <div className="flex items-center justify-between gap-2 text-sm">
      <span className="min-w-0 truncate">
        {label}
        {file ? <span className="text-muted-foreground"> · {text("given")}</span> : null}
      </span>
      <span className="flex shrink-0 gap-1">
        {file ? (
          <Button size="sm" variant="ghost" onClick={() => onChange("")}>
            {text("remove")}
          </Button>
        ) : null}
        <FileButton kind={kind} onUploaded={(made) => onChange(made.file)}>
          {text(file ? "replace" : "add")}
        </FileButton>
      </span>
    </div>
  );
}
