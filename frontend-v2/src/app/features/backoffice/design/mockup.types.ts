// The answers of MockupService and DesignService, see api/proto. URLs expire.
import type { WirePageInfo } from '../../../shared/services/collection-types';

export type Point = { x: number; y: number };

// A place for a print, such as `front` or `left-sleeve`.
export type TemplateSide = {
  name: string;
  printWidthMm: number;
  printHeightMm: number;
  // The view that shows the side as a whole. It is always made when the side has a design.
  mainView: string;
  // Sides that cannot have a design at the same time.
  overlaps: string[];
};

// Where a photo shows a side.
export type TemplateSurface = {
  side: string;
  // Top left, top right, bottom right and bottom left, in pixels of the photo.
  printCorners: Point[];
  // Where the side takes ink.
  maskUrl: string;
  displacementUrl: string;
  displacementPx: number;
};

// One photo of the product. All its layers have the same size.
export type TemplateView = {
  name: string;
  kind: 'angle' | 'detail' | 'scene';
  imageWidth: number;
  imageHeight: number;
  baseUrl: string;
  // Photos of colors that do not tint the base.
  colorUrls: Record<string, string>;
  // Where the product is, which a color tints.
  maskUrl: string;
  shadingUrl: string;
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

export type TemplateCatalog = { templates: Template[]; warnDpi: number; minDpi: number };

export type DesignStatus = 'uploading' | 'checking' | 'ready' | 'rejected';

// What is needed to draw a design on a product.
export type Art = { name: string; width: number; height: number; previewUrl: string };

export type Design = Art & {
  id: string;
  status: DesignStatus;
  error: string;
  // The file itself.
  imageUrl: string;
};

// Millimeters from the top left corner of the print area; the center of the design.
export type Placement = {
  side: string;
  designId: string;
  centerXMm: number;
  centerYMm: number;
  widthMm: number;
  rotationDegrees: number;
};

export type Render = {
  kind: 'mockup' | 'print';
  // Only of a print file.
  side: string;
  // Only of a mockup: the name of the photo.
  view: string;
  color: string;
  status: 'queued' | 'running' | 'done' | 'failed';
  error: string;
  url: string;
};

export type Revision = {
  id: string;
  templateId: string;
  // The art is a copy, so it can differ from the design of today.
  placements: (Placement & { art: Art })[];
  renders: Render[];
};

// The document is JSON, see editor/core/document.ts. Without a draft the number is 0.
export type Draft = {
  templateId: string;
  document: string;
  number: number;
  // The revision that was made of exactly this draft.
  revisionId: string;
  designs: Design[];
};

export type PrintFile = { side: string; url: string };

export type DesignPage = { designs: Design[]; pageInfo?: WirePageInfo };

export const MAX_DESIGN_BYTES = 50 * 1024 * 1024;

// Such as `left sleeve`.
export const words = (name: string) => name.replaceAll('-', ' ');

export function sameName(a: string, b: string): boolean {
  return a.trim().toLowerCase() === b.trim().toLowerCase();
}
