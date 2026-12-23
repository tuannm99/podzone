/** A blank product, as `/public/product-templates` gives it. The links in it end after a while. */

export type Point = { x: number; y: number };

/** A place for a print, such as `front` or `left-sleeve`. */
export type TemplateSide = {
  name: string;
  widthMm: number;
  heightMm: number;
  /** The view that shows the side as a whole. It is always made when the side has a design. */
  view: string;
  /** Sides that cannot have a design at the same time. */
  overlaps?: string[];
};

/** Where a photo shows a side. */
export type TemplateSurface = {
  side: string;
  /** Top left, top right, bottom right and bottom left, in pixels of the photo. */
  corners: Point[];
  /** Where the side takes ink. */
  mask: string;
  displacement: string;
  displacementPx: number;
};

/** One photo of the product. All its layers have the same size. */
export type TemplateView = {
  name: string;
  kind: "angle" | "detail" | "scene";
  width: number;
  height: number;
  base: string;
  /** Photos of colors that do not tint the base. */
  bases?: Record<string, string>;
  /** Where the product is, which a color tints. */
  mask: string;
  shading: string;
  surfaces: TemplateSurface[];
};

export type TemplateColor = { name: string; hex: string };

export type Template = {
  id: string;
  name: string;
  productType: string;
  sides: TemplateSide[];
  colors: TemplateColor[];
  views: TemplateView[];
};

/** What a list of blank products has of each. */
export type TemplateSummary = Pick<Template, "id" | "name" | "productType" | "sides" | "colors"> & {
  photoUrl: string;
};

/** Such as `left sleeve`. */
export const words = (name: string) => name.replaceAll("-", " ");

export const sameName = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();
