import {
  invokeAction,
  RecordWorkspace,
  updateRecord,
  useInvalidateRecords,
  useRecord,
  type ApiRecord,
} from "@metap/platform-ui";
import {
  Alert,
  Button,
  Checkbox,
  Input,
  NumberInput,
  SectionCard,
  StickyActionBar,
  toast,
} from "@metap/ui";
import { useState } from "react";
import { useParams } from "react-router-dom";
import { Loading } from "../Loading";
import { reasonOf } from "../reason";
import { HIDDEN } from "./hidden";
import { useLinks } from "./files";
import { Photos } from "./Photos";
import {
  contentOf,
  filesOf,
  freeName,
  PRODUCTS,
  removeColor,
  removeSide,
  renameColor,
  setOverlap,
  slug,
  type Content,
  type Product,
  type Side,
} from "./product";
import { useBlankText } from "./texts";

export function BlankProductPage() {
  const { id = "" } = useParams();
  const { data: record } = useRecord<Product>(PRODUCTS, id);
  if (!record) return <Loading />;
  return <Page key={id} record={record} />;
}

function Page({ record }: { record: ApiRecord<Product> }) {
  const text = useBlankText();
  const invalidateRecords = useInvalidateRecords();
  /** What is not saved yet. */
  const [draft, setDraft] = useState<Content>();
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const content = draft ?? contentOf(record.data);
  const links = useLinks(filesOf(content)) ?? {};
  const { status, publishedVersion } = record.data;
  const mayChange = record.capabilities.canUpdate;
  const behind = status === "published" && publishedVersion !== record.version;

  const change = (by: (content: Content) => Content) =>
    setDraft((before) => by(before ?? contentOf(record.data)));

  async function run(work: () => Promise<unknown>, done: string) {
    setBusy(true);
    setError(null);
    try {
      await work();
      toast(done);
    } catch (failure) {
      setError(failure);
    }
    invalidateRecords();
    setBusy(false);
  }

  async function save() {
    await updateRecord(PRODUCTS, record.id, record.version, content);
    setDraft(undefined);
  }

  async function publish() {
    // A new product shows a first color that nobody saved.
    if (draft || !record.data.colors) await save();
    await invokeAction(PRODUCTS, "publish", { id: record.id });
  }

  const problem = error ? (
    <Alert variant="destructive">{reasonOf(error) ?? text("failed")}</Alert>
  ) : null;
  return (
    <>
      <RecordWorkspace
        entityName={PRODUCTS}
        id={record.id}
        hiddenFields={HIDDEN.filter((field) => field !== "status" && field !== "publishedAt")}
        actions={
          mayChange ? (
            <>
              {status === "published" ? (
                <Button
                  variant="outline"
                  disabled={busy}
                  onClick={() =>
                    void run(
                      () => invokeAction(PRODUCTS, "withdraw", { id: record.id }),
                      text("withdrawn"),
                    )
                  }
                >
                  {text("withdraw")}
                </Button>
              ) : null}
              {status !== "published" || behind || draft ? (
                <Button disabled={busy} onClick={() => void run(publish, text("publishedNow"))}>
                  {text(status === "published" ? "publishAgain" : "publish")}
                </Button>
              ) : null}
            </>
          ) : null
        }
        overview={
          <fieldset disabled={!mayChange} className="contents">
            {problem}
            {behind ? <Alert>{text("notPublished")}</Alert> : null}
            <Photos content={content} links={links} onChange={change} />
          </fieldset>
        }
        aside={
          <fieldset disabled={!mayChange} className="contents">
            <Sides content={content} onChange={change} />
            <Colors content={content} onChange={change} />
          </fieldset>
        }
      />
      <StickyActionBar visible={!!draft} message={text("unsaved")} className="mt-4">
        <Button variant="ghost" disabled={busy} onClick={() => setDraft(undefined)}>
          {text("discard")}
        </Button>
        <Button disabled={busy} loading={busy} onClick={() => void run(save, text("saved"))}>
          {text("save")}
        </Button>
      </StickyActionBar>
    </>
  );
}

type PartProps = { content: Content; onChange: (change: (content: Content) => Content) => void };

function Sides({ content, onChange }: PartProps) {
  const text = useBlankText();
  const [name, setName] = useState("");
  const set = (side: string, part: Partial<Side>) =>
    onChange((before) => ({
      ...before,
      sides: before.sides.map((one) => (one.name === side ? { ...one, ...part } : one)),
    }));
  return (
    <SectionCard title={text("sides")} description={text("sidesHint")}>
      <div className="flex flex-col gap-4">
        {content.sides.map((side) => (
          <div key={side.name} className="flex flex-col gap-2">
            <div className="flex items-center justify-between text-sm font-medium">
              {side.name}
              <Button
                size="sm"
                variant="ghost"
                onClick={() => onChange((before) => removeSide(before, side.name))}
              >
                {text("remove")}
              </Button>
            </div>
            <div className="grid grid-cols-2 gap-2">
              <NumberInput
                label={text("width")}
                min={10}
                value={side.widthMm}
                onChange={(widthMm) => set(side.name, { widthMm })}
              />
              <NumberInput
                label={text("height")}
                min={10}
                value={side.heightMm}
                onChange={(heightMm) => set(side.name, { heightMm })}
              />
            </div>
            {content.sides.length > 1 ? (
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                {text("notWith")}
                {content.sides
                  .filter((other) => other !== side)
                  .map((other) => (
                    <Checkbox
                      key={other.name}
                      label={other.name}
                      checked={!!side.overlaps?.includes(other.name)}
                      onCheckedChange={(overlaps) =>
                        onChange((before) =>
                          setOverlap(before, side.name, other.name, overlaps === true),
                        )
                      }
                    />
                  ))}
              </div>
            ) : null}
            <p className="text-xs text-muted-foreground">
              {side.view ? text("mainPhoto", { name: side.view }) : text("noMainPhoto")}
            </p>
          </div>
        ))}
        <form
          className="flex items-end gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            const wanted = slug(name);
            if (!wanted) return;
            onChange((before) => ({
              ...before,
              sides: [
                ...before.sides,
                {
                  name: freeName(
                    wanted,
                    before.sides.map((one) => one.name),
                  ),
                  widthMm: 300,
                  heightMm: 400,
                  view: "",
                },
              ],
            }));
            setName("");
          }}
        >
          <Input
            label={text("addSide")}
            placeholder="front"
            value={name}
            onChange={(event) => setName(event.currentTarget.value)}
          />
          <Button type="submit" variant="outline" disabled={!slug(name)}>
            {text("add")}
          </Button>
        </form>
      </div>
    </SectionCard>
  );
}

function Colors({ content, onChange }: PartProps) {
  const text = useBlankText();
  return (
    <SectionCard title={text("colors")}>
      <div className="flex flex-col gap-2">
        {content.colors.map((color, index) => (
          <div key={index} className="flex items-center gap-2">
            <input
              type="color"
              aria-label={text("colorValue")}
              value={color.hex}
              className="h-9 w-10 shrink-0 cursor-pointer rounded-md border border-input bg-background p-1"
              onChange={(event) => {
                const hex = event.currentTarget.value;
                onChange((before) => ({
                  ...before,
                  colors: before.colors.map((one, at) => (at === index ? { ...one, hex } : one)),
                }));
              }}
            />
            <Input
              aria-label={text("colorName")}
              value={color.name}
              onChange={(event) => {
                const name = event.currentTarget.value;
                onChange((before) => renameColor(before, index, name));
              }}
            />
            <Button
              size="sm"
              variant="ghost"
              disabled={content.colors.length === 1}
              onClick={() => onChange((before) => removeColor(before, index))}
            >
              {text("remove")}
            </Button>
          </div>
        ))}
        <Button
          size="sm"
          variant="outline"
          className="self-start"
          onClick={() =>
            onChange((before) => ({
              ...before,
              colors: [
                ...before.colors,
                {
                  name: freeName(
                    "Color",
                    before.colors.map((one) => one.name),
                  ),
                  hex: "#808080",
                },
              ],
            }))
          }
        >
          {text("addColor")}
        </Button>
      </div>
    </SectionCard>
  );
}
