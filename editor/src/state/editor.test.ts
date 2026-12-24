import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { emptyDocument } from "../core/document";
import { MOON, MUG, MemoryHome, TEE } from "../testing";
import { Editor } from "./editor";
import { PixelTools } from "./pixelTools";

let home: MemoryHome;
let editor: Editor;
let stop = () => {};

beforeEach(() => {
  vi.useFakeTimers();
  home = new MemoryHome();
});
afterEach(() => {
  stop();
  vi.useRealTimers();
});

async function open() {
  editor = new Editor(home);
  stop = editor.start();
  await vi.advanceTimersByTimeAsync(0);
}
const names = () => editor.place.value.layers.map((layer) => layer.name);
const onSide = (name: string) => (editor.sideName.value = name);
const later = () => vi.advanceTimersByTimeAsync(2000);

it("adds a picture that fits, and saves a moment after each step", async () => {
  await open();
  expect(editor.cannotGenerate.value).toContain("Add a picture");
  editor.addPicture(MOON);
  expect(editor.single.value).toMatchObject({ width: 300, height: 300, x: 150, y: 200 });
  expect(editor.quality(editor.single.value as never)).toBe(254);
  expect(editor.saveState.value).toBe("waiting");
  expect(home.saves).toEqual([]);
  await later();
  expect(editor.saveState.value).toBe("saved");
  expect(home.saves).toHaveLength(1);
  expect(home.work.document.places.front.layers).toMatchObject([{ pictureId: "moon-1" }]);
  expect(editor.cannotGenerate.value).toBe("");
});

it("undoes and redoes every step", async () => {
  await open();
  editor.addPicture(MOON);
  await later();
  editor.duplicate();
  editor.selectAll();
  editor.group();
  expect(editor.place.value.layers).toMatchObject([{ name: "Group", type: "group" }]);
  editor.remove();
  expect(names()).toEqual([]);
  editor.undo();
  editor.undo();
  expect(names()).toHaveLength(2);
  editor.undo();
  expect(names()).toEqual(["moon"]);
  editor.redo();
  expect(names()).toHaveLength(2);
  editor.goTo(0);
  expect(names()).toEqual([]);
  editor.undo();
  expect(editor.history.value.at).toBe(0);
});

it("joins small steps that follow each other fast", async () => {
  await open();
  editor.addPicture(MOON);
  const { length } = editor.history.value.steps;
  for (let count = 0; count < 5; count++) editor.nudge(1, 0);
  expect(editor.single.value?.x).toBe(155);
  expect(editor.history.value.steps).toHaveLength(length + 1);
});

it("changes pixels with settings that can be taken back", async () => {
  await open();
  editor.addPicture(MOON);
  const pixels = new PixelTools(editor);
  const area = { x: 0.1, y: 0.1, width: 0.8, height: 0.8 };
  pixels.addStep("Mask", editor.single.value!, { op: "only", kind: "ellipse", area });
  expect(editor.single.value).toMatchObject({ mask: [{ kind: "ellipse", area }] });
  pixels.change("Mask", editor.single.value!.id, () => ({ mask: [] }));
  expect(editor.single.value).not.toHaveProperty("mask");
});

it("never replaces what somebody else saved without asking", async () => {
  await open();
  editor.addPicture(MOON);
  home.changeElsewhere({ templateId: MUG.id, document: emptyDocument });
  await later();
  expect(editor.saveState.value).toBe("changed-elsewhere");
  expect(await editor.save()).toBe(false);

  await editor.keepMine();
  expect(editor.saveState.value).toBe("saved");
  expect(home.work.templateId).toBe(TEE.id);

  editor.nudge(0, 1);
  home.changeElsewhere({ templateId: MUG.id, document: emptyDocument });
  await later();
  editor.loadOther();
  await vi.advanceTimersByTimeAsync(0);
  expect(editor.template.value?.id).toBe(MUG.id);
  expect(names()).toEqual([]);
});

it("tells why a save failed and tries again when asked", async () => {
  await open();
  home.refusal = new Error("The server is away.");
  editor.addPicture(MOON);
  await later();
  expect([editor.saveState.value, editor.saveError.value]).toEqual([
    "failed",
    "The server is away.",
  ]);
  home.refusal = undefined;
  expect(await editor.save()).toBe(true);
});

it("refuses what cannot be printed", async () => {
  home.work = { templateId: MUG.id, document: emptyDocument };
  await open();
  editor.addPicture(MOON);
  editor.change("Resize", (place) => ({
    ...place,
    layers: place.layers.map((layer) => ({ ...layer, width: 1200, height: 1200 })),
  }));
  expect(editor.cannotGenerate.value).toContain("has 63 DPI");
  editor.fit();
  editor.nudge(-400, 0);
  expect(editor.cannotGenerate.value).toContain("outside the print area");
  editor.fit();
  expect(editor.cannotGenerate.value).toBe("");
  onSide("around");
  expect(editor.conflicts("around")).toEqual(["left"]);
});

it("offers the photos that show a design", async () => {
  await open();
  const shown = () =>
    editor.views.value.flatMap(({ view, shown, chosen }) =>
      shown ? [view.name + (chosen ? " x" : "")] : [],
    );
  expect(shown()).toEqual([]);
  onSide("left-sleeve");
  editor.addPicture(MOON);
  expect(shown()).toEqual(["front", "left-sleeve x", "front-worn x"]);
  onSide("front");
  editor.addPicture(MOON);
  editor.chooseView("collar", true);
  editor.chooseView("front-worn", false);
  expect(shown()).toEqual(["front x", "left-sleeve x", "collar x", "front-worn"]);
});

it("matches the colors of the product", async () => {
  home.productColors = ["black", "Pink"];
  await open();
  expect(editor.colors.value).toEqual({ matched: ["Black"], missing: ["Pink"] });
  expect(editor.colorName.value).toBe("Black");
});

it("knows whether the images show the present design", async () => {
  home.published = true;
  await open();
  expect(editor.outdated.value).toBe(false);
  editor.addPicture(MOON);
  expect(editor.outdated.value).toBe(true);
  editor.undo();
  expect(editor.outdated.value).toBe(false);
});

it("shows a picture while it is uploaded, and saves when it has arrived", async () => {
  await open();
  const file = new File([], "sun.png", { type: "image/png" });
  const sun = { ...MOON, id: "sun-1", name: "sun" };
  let end = { arrive: () => {}, fail: () => {} };
  home.upload = (_, hooks) =>
    new Promise((resolve, reject) => {
      hooks?.started?.({ ...sun, status: "checking" });
      end = { arrive: () => resolve(sun), fail: () => reject(new Error("no line")) };
    });
  const uploading = editor.upload(file);
  await vi.waitFor(() => expect(names()).toEqual(["sun"]));
  const saving = editor.save();
  await Promise.resolve();
  expect(home.saves).toHaveLength(0);
  end.arrive();
  expect(await uploading).toBe(true);
  expect(await saving).toBe(true);
  expect(home.saves).toHaveLength(1);
  expect(editor.pictures.value["sun-1"].status).toBe("ready");

  const failing = editor.upload(file);
  await vi.waitFor(() => expect(names()).toHaveLength(2));
  const kept = editor.save();
  end.fail();
  expect(await failing).toBe(false);
  expect(editor.failure.value).toBe("no line");
  expect(await kept).toBe(true);
  expect(names()).toEqual([]);
});

it("changes nothing for somebody who may not edit", async () => {
  home.canEdit = false;
  await open();
  editor.addPicture(MOON);
  expect(names()).toEqual([]);
  expect(await editor.upload(new File([], "a.png"))).toBe(false);
});
