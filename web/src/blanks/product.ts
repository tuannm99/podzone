/** A blank product as `catalog manage` keeps it, see internal/catalog/manage. Photos have 2000 x 2000 pixels. */

export const PRODUCTS = "cat.products";
export const PHOTO_SIZE = 2000;

export type Point = { x: number; y: number };
export type Color = { name: string; hex: string };
/** A place for a print. `view` is the photo that shows all of it. */
export type Side = {
  name: string;
  widthMm: number;
  heightMm: number;
  view: string;
  overlaps?: string[];
};
/** Where a photo shows a place: top left, top right, bottom right, bottom left. */
export type Surface = {
  side: string;
  corners: [Point, Point, Point, Point];
  mask: string;
  displacement: string;
  displacementPx: number;
};
export type Kind = "angle" | "detail" | "scene";
export type View = {
  name: string;
  kind: Kind;
  base: string;
  mask: string;
  shading: string;
  bases?: Record<string, string>;
  /** What bends a print, made of the photo. Each surface gets it. The server only reads those. */
  folds?: string;
  surfaces: Surface[];
};
export type Content = { colors: Color[]; sides: Side[]; views: View[] };

export type Product = Partial<{ [K in keyof Content]: Content[K] | null }> & {
  key: string;
  name: string;
  status: "draft" | "published" | "withdrawn";
  publishedVersion?: number | null;
};

/** What the server makes of an upload. Only a photo has the last two. */
export type Uploaded = { file: string; shading?: string; displacement?: string };

export function contentOf(product: Product): Content {
  return {
    colors: product.colors ?? [{ name: "White", hex: "#ffffff" }],
    sides: product.sides ?? [],
    views: product.views ?? [],
  };
}

/** Names of places and photos are part of the contract with designs: a to z, digits and dashes. */
export function slug(text: string): string {
  return text
    .toLowerCase()
    .normalize("NFD")
    .replace(/đ/g, "d")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 63);
}

/** `wanted`, or with a number when it is taken. */
export function freeName(wanted: string, taken: string[]): string {
  for (let number = 1; ; number++) {
    const name = number === 1 ? wanted : `${wanted}-${number}`;
    if (!taken.includes(name)) return name;
  }
}

/** A place in the middle of the photo with the shape of the print. */
export function cornersFor(side: Side): Surface["corners"] {
  const longest = Math.max(side.widthMm, side.heightMm, 1);
  const x = (side.widthMm / longest) * 400;
  const y = (side.heightMm / longest) * 400;
  const middle = PHOTO_SIZE / 2;
  return [
    { x: middle - x, y: middle - y },
    { x: middle + x, y: middle - y },
    { x: middle + x, y: middle + y },
    { x: middle - x, y: middle + y },
  ];
}

/** Clockwise and without a dent, as the server wants it. */
export function isUsable(corners: Surface["corners"]): boolean {
  return corners.every((corner, index) => {
    const next = corners[(index + 1) % 4]!;
    const after = corners[(index + 2) % 4]!;
    return (next.x - corner.x) * (after.y - next.y) - (next.y - corner.y) * (after.x - next.x) > 1;
  });
}

export function addView(content: Content, name: string, photo: Uploaded): Content {
  const view: View = {
    name: freeName(
      slug(name) || "photo",
      content.views.map((one) => one.name),
    ),
    kind: "angle",
    base: photo.file,
    mask: "",
    shading: photo.shading ?? "",
    folds: photo.displacement ?? "",
    surfaces: [],
  };
  // The first photo shows the first place, as with most products.
  const first = content.sides.find((side) => !side.view);
  const added = { ...content, views: [...content.views, view] };
  return first ? showSide(added, view.name, first.name) : added;
}

/** Another photo at the place of an old one. Everything that was made of the old one goes. */
export function replacePhoto(content: Content, name: string, photo: Uploaded): Content {
  return changeView(content, name, (view) => ({
    ...view,
    base: photo.file,
    shading: photo.shading ?? "",
    folds: photo.displacement ?? "",
    surfaces: view.surfaces.map((one) => ({ ...one, displacement: photo.displacement ?? "" })),
  }));
}

export function changeView(content: Content, name: string, change: (view: View) => View): Content {
  return {
    ...content,
    views: content.views.map((view) => (view.name === name ? change(view) : view)),
  };
}

/** The photo shows the place from now on. A place without a main photo takes this one. */
export function showSide(content: Content, view: string, side: string): Content {
  const place = content.sides.find((one) => one.name === side);
  if (!place) return content;
  const surface: Surface = {
    side,
    corners: cornersFor(place),
    mask: "",
    displacement: content.views.find((one) => one.name === view)?.folds ?? "",
    displacementPx: 6,
  };
  return {
    ...changeView(content, view, (one) => ({ ...one, surfaces: [...one.surfaces, surface] })),
    sides: content.sides.map((one) => (one.name === side && !one.view ? { ...one, view } : one)),
  };
}

export function hideSide(content: Content, view: string, side: string): Content {
  const changed = changeView(content, view, (one) => ({
    ...one,
    surfaces: one.surfaces.filter((surface) => surface.side !== side),
  }));
  return withMainViews(changed);
}

export function removeView(content: Content, name: string): Content {
  return withMainViews({ ...content, views: content.views.filter((view) => view.name !== name) });
}

export function removeSide(content: Content, name: string): Content {
  return {
    ...content,
    sides: content.sides
      .filter((side) => side.name !== name)
      .map((side) => ({ ...side, overlaps: side.overlaps?.filter((other) => other !== name) })),
    views: content.views.map((view) => ({
      ...view,
      surfaces: view.surfaces.filter((surface) => surface.side !== name),
    })),
  };
}

/** Two places that share a part of the product cannot have a print at the same time. */
export function setOverlap(content: Content, one: string, two: string, overlap: boolean): Content {
  const change = (side: Side, other: string): Side => {
    const others = (side.overlaps ?? []).filter((name) => name !== other);
    return { ...side, overlaps: overlap ? [...others, other] : others };
  };
  return {
    ...content,
    sides: content.sides.map((side) => {
      if (side.name === one) return change(side, two);
      return side.name === two ? change(side, one) : side;
    }),
  };
}

/** A color keeps its photos when it gets another name. */
export function renameColor(content: Content, index: number, name: string): Content {
  const old = content.colors[index]?.name;
  return {
    ...content,
    colors: content.colors.map((color, at) => (at === index ? { ...color, name } : color)),
    views: content.views.map((view) => {
      const { [old ?? ""]: photo, ...others } = view.bases ?? {};
      return photo ? { ...view, bases: { ...others, [name]: photo } } : view;
    }),
  };
}

export function removeColor(content: Content, index: number): Content {
  const old = content.colors[index]?.name ?? "";
  return {
    ...content,
    colors: content.colors.filter((_, at) => at !== index),
    views: content.views.map((view) => {
      const { [old]: _, ...bases } = view.bases ?? {};
      return { ...view, bases };
    }),
  };
}

/** A main photo that does not show its place any more gives way to another one that does. */
function withMainViews(content: Content): Content {
  const shows = (view: View, side: string) => view.surfaces.some((one) => one.side === side);
  return {
    ...content,
    sides: content.sides.map((side) =>
      content.views.some((view) => view.name === side.view && shows(view, side.name))
        ? side
        : { ...side, view: content.views.find((view) => shows(view, side.name))?.name ?? "" },
    ),
  };
}

/** Which files a page shows. */
export function filesOf(content: Content): string[] {
  const files = content.views.flatMap((view) => [view.base, ...Object.values(view.bases ?? {})]);
  return [...new Set(files)].filter(Boolean).sort();
}
