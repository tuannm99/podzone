import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { emptyDocument, imageLayer, withPlace } from "../core/document";
import { BLANKS } from "../testing";
import { GuestHome, SESSION_MS } from "./GuestHome";
import { isUsed } from "./handOver";
import { readPicture } from "./pictureFile";
import type { TrialPicture, TrialStorage, TrialWork } from "./storage";
import { picturesIn, withPictures } from "./takeOver";

class Memory implements TrialStorage {
  kept: TrialWork | undefined;
  files: TrialPicture[] = [];
  work = async () => this.kept;
  saveWork = async (work: TrialWork) => void (this.kept = structuredClone(work));
  pictures = async () => this.files;
  addPicture = async (picture: TrialPicture) => void this.files.push(picture);
  clear = async () => {
    this.kept = undefined;
    this.files = [];
  };
}

function png(width: number, height: number): File {
  const head = new DataView(new ArrayBuffer(24));
  [0x89504e47, 0x0d0a1a0a, 13, 0x49484452, width, height].forEach((value, index) =>
    head.setUint32(index * 4, value),
  );
  return new File([head.buffer], "cat.png", { type: "image/png" });
}

const box = { x: 10, y: 10, width: 20, height: 20, rotation: 0 };
const used = withPlace(emptyDocument, "left", {
  layers: [imageLayer("here", "cat", box)],
  guides: [],
});

let memory: Memory;
beforeEach(() => {
  vi.useFakeTimers();
  memory = new Memory();
  vi.stubGlobal("fetch", async () => Response.json({ data: BLANKS }));
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("lasts 30 minutes, and then keeps the work without changes", async () => {
  const home = new GuestHome(memory);
  await home.resume();
  expect(home.canEdit).toBe(false);
  await home.start();
  const stop = home.tick();
  home.choose(BLANKS[0]);
  await home.save({ templateId: "mug-1", document: used });
  expect(memory.kept).toMatchObject({ templateId: "mug-1", name: "Mug", document: used });
  expect([home.canEdit, home.secondsLeft.value]).toEqual([true, 1800]);

  await vi.advanceTimersByTimeAsync(SESSION_MS + 1000);
  expect(home.ended.value).toBe(true);
  home.close();
  expect(home.canEdit).toBe(false);
  stop();
});

it("goes on after a reload, but not after the end", async () => {
  await new GuestHome(memory).start();
  const again = new GuestHome(memory);
  await again.resume();
  expect([again.canEdit, again.late.value]).toEqual([true, false]);

  vi.advanceTimersByTime(SESSION_MS);
  const late = new GuestHome(memory);
  await late.resume();
  expect([late.canEdit, late.late.value]).toEqual([false, true]);
});

it("works in a browser that keeps nothing, and says so", async () => {
  const refuse = async () => Promise.reject(new Error("no"));
  Object.assign(memory, { work: refuse, saveWork: refuse, clear: refuse });
  const home = new GuestHome(memory);
  await home.resume();
  await home.start();
  home.choose(BLANKS[0]);
  expect(home.canEdit).toBe(true);
  await expect(home.save({ templateId: "mug-1", document: used })).rejects.toThrow("Do not close");
});

it("reads the size of a picture before it is unpacked", async () => {
  expect(await readPicture(png(1200, 900))).toMatchObject({ width: 1200, height: 900 });
  await expect(readPicture(png(6000, 5000))).rejects.toThrow("25 million pixels");
  await expect(readPicture(png(0, 5000))).rejects.toThrow("Choose a PNG file.");
  await expect(readPicture(new File(["no"], "a.png"))).rejects.toThrow("Choose a PNG file.");
});

it("points the design to the pictures of the store", () => {
  expect([isUsed(emptyDocument), isUsed(used)]).toEqual([false, true]);
  expect([...picturesIn(used)]).toEqual(["here"]);
  const moved = withPictures(used, { here: "there" });
  expect([...picturesIn(moved)]).toEqual(["there"]);
  expect([...picturesIn(used)]).toEqual(["here"]);
});
