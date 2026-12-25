import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Photo } from "../core/product";
import type { TemplateView } from "../core/template";
import { LargePhotos, photoKey } from "./photos";

const viewOf = (name: string): TemplateView => ({
  name,
  kind: "angle",
  width: 10,
  height: 10,
  base: "",
  bases: { Black: "black.jpg" },
  mask: "",
  shading: "",
  surfaces: [],
});

let started: { name: string; stop: AbortSignal; done: () => void; fail: () => void }[];
let dropped: string[];
let photos: LargePhotos;
beforeEach(() => {
  vi.stubGlobal(
    "OffscreenCanvas",
    class {
      getContext = () => ({});
    },
  );
  started = [];
  dropped = [];
  photos = new LargePhotos(
    (view, _color, stop) =>
      new Promise((resolve, reject) => {
        const done = () => resolve({ view } as Photo);
        started.push({ name: view.name, stop, done, fail: () => reject(new Error("no")) });
      }),
    (photo) => dropped.push(photo.view.name),
  );
});
afterEach(() => void vi.unstubAllGlobals());

const show = (name: string, color = "White") => photos.show("tee", viewOf(name), color);
const want = (name: string) => photos.want("tee", viewOf(name), "White");
const names = () => started.map(({ name }) => name);
const settled = () => new Promise((resolve) => setTimeout(resolve));

it("does not load a photo again for coming back or for a color that tints it", async () => {
  const front = show("front");
  started[0].done();
  await settled();
  show("back");
  expect(show("front", "Red")).toBe(front);
  expect(front.painter.value).toBeDefined();
  expect(names()).toEqual(["front", "back"]);
  expect(show("front", "Black")).not.toBe(front);
  expect(photoKey("tee", viewOf("front"), "Red")).toBe(photoKey("tee", viewOf("front"), "White"));
});

it("keeps three photos, and the shown one however many are pointed at", async () => {
  show("front");
  want("back");
  started.forEach((item) => item.done());
  await settled();
  want("left");
  want("right");
  want("collar");
  expect(dropped).toEqual(["back"]);
  expect(started.filter(({ stop }) => stop.aborted).map(({ name }) => name)).toEqual([
    "back",
    "left",
  ]);
  show("front");
  expect(names()).toEqual(["front", "back", "left", "right", "collar"]);
  // It arrives too late.
  started[2].done();
  await settled();
  expect(dropped).toEqual(["back", "left"]);
});

it("tries again after a failure", async () => {
  const front = show("front");
  started[0].fail();
  await settled();
  expect(front.error.value?.message).toBe("no");
  show("front");
  expect(names()).toEqual(["front", "front"]);
});
