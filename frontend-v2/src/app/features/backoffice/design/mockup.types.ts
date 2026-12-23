// The answers of MockupService and DesignService, see api/proto. URLs expire.
import type { WirePageInfo } from '../../../shared/services/collection-types';

export type Point = { x: number; y: number };

// A place for a print, such as `front` or `left-sleeve`, with the photo in which it is edited.
export type TemplateSide = {
  name: string;
  imageWidth: number;
  imageHeight: number;
  // Top left, top right, bottom right and bottom left, in pixels of the photo.
  printCorners: Point[];
  printWidthMm: number;
  printHeightMm: number;
  baseUrl: string;
  // Where the side takes ink.
  maskUrl: string;
  // Where the product is, which a color tints.
  productMaskUrl: string;
  shadingUrl: string;
  displacementUrl: string;
  displacementPx: number;
  // The view with this photo. It is always made when the side has a design.
  mainView: string;
  // Sides that cannot have a design at the same time.
  overlaps: string[];
};

export type TemplateView = { name: string; kind: 'angle' | 'detail' | 'scene'; sides: string[] };

export type TemplateColor = {
  name: string;
  hex: string;
  // Photos of sides that this color does not tint.
  baseUrls: Record<string, string>;
};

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

export type Design = Art & { id: string; status: DesignStatus; error: string };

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

export type PrintFile = { side: string; url: string };

export type DesignPage = { designs: Design[]; pageInfo?: WirePageInfo };

export const MAX_DESIGN_BYTES = 50 * 1024 * 1024;

export function sameName(a: string, b: string): boolean {
  return a.trim().toLowerCase() === b.trim().toLowerCase();
}
