import { emptyDocument } from "./core/document";
import type { TemplateSummary } from "./core/template";
import {
  ChangedElsewhereError,
  type Blank,
  type Home,
  type Picture,
  type Work,
} from "./state/home";

/** Data and stand-ins for the tests. */

const side = (name: string, overlaps: string[] = [], view = name) => ({
  name,
  widthMm: 300,
  heightMm: 400,
  view,
  overlaps,
});
const view = (name: string, kind: "angle" | "detail" | "scene", ...sides: string[]) => ({
  name,
  kind,
  width: 2000,
  height: 2000,
  base: "http://files/base",
  mask: "http://files/product",
  shading: "http://files/shading",
  surfaces: sides.map((name) => ({
    side: name,
    corners: [
      { x: 600, y: 500 },
      { x: 1400, y: 500 },
      { x: 1400, y: 1567 },
      { x: 600, y: 1567 },
    ],
    mask: "http://files/mask",
    displacement: "http://files/displacement",
    displacementPx: 10,
  })),
});
const limits = { minDpi: 75, warnDpi: 150, expiresAt: "2099-01-01T00:00:00Z" };

export const MUG: Blank = {
  ...limits,
  id: "mug-1",
  name: "Mug",
  productType: "Mug",
  sides: [side("left", ["around"]), side("around", ["left"], "front")],
  views: [view("left", "angle", "left", "around"), view("front", "angle", "around")],
  colors: [{ name: "White", hex: "#ffffff" }],
};
export const TEE: Blank = {
  ...limits,
  id: "tee-2",
  name: "Basic Tee",
  productType: "T-shirt",
  sides: [side("front"), side("back"), side("left-sleeve")],
  views: [
    view("front", "angle", "front", "left-sleeve"),
    view("back", "angle", "back"),
    view("left-sleeve", "angle", "left-sleeve"),
    view("collar", "detail", "front"),
    view("front-worn", "scene", "front", "left-sleeve"),
    view("back-worn", "scene", "back"),
  ],
  colors: [
    { name: "White", hex: "#ffffff" },
    { name: "Black", hex: "#1a1a1a" },
  ],
};
export const BLANKS: TemplateSummary[] = [MUG, TEE].map((blank) => ({ ...blank, photoUrl: "" }));

export const MOON: Picture = {
  id: "moon-1",
  name: "moon",
  status: "ready",
  problem: "",
  width: 3000,
  height: 3000,
  previewUrl: "",
  originalUrl: "",
};

/** Keeps the work in memory, like a server with one design. */
export class MemoryHome implements Home {
  canEdit = true;
  productColors: string[] = [];
  published = false;
  work: Work = { templateId: TEE.id, document: emptyDocument };
  saves: Work[] = [];
  /** What the next save fails with. */
  refusal: Error | undefined;

  open = async () => ({
    ...this.work,
    title: "Moon Tee",
    productColors: this.productColors,
    pictures: [MOON],
    published: this.published,
  });
  listBlanks = async () => BLANKS;
  getBlank = async (id: string) => ({ ...(id === MUG.id ? MUG : TEE) });
  save = async (work: Work) => {
    if (this.refusal) throw this.refusal;
    this.work = work;
    this.saves.push(work);
  };
  changeElsewhere(work: Work) {
    this.work = work;
    this.refusal = new ChangedElsewhereError("changed");
  }
  ignoreOther = async () => {
    this.refusal = undefined;
  };
  photo = { side: 1, bytes: 1 };
  upload: Home["upload"] = async () => MOON;
  getPicture = async () => MOON;
}
