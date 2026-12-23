// The answers of MockupService and DesignService, see api/proto. URLs expire.
import type { WirePageInfo } from '../../../shared/services/collection-types';

export type Point = { x: number; y: number };

export type TemplateSide = {
  name: string;
  imageWidth: number;
  imageHeight: number;
  // Top left, top right, bottom right and bottom left, in pixels of the photo.
  printCorners: Point[];
  printWidthMm: number;
  printHeightMm: number;
  baseUrl: string;
  maskUrl: string;
  shadingUrl: string;
  displacementUrl: string;
  displacementPx: number;
};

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
  side: string;
  // Another photo of the side, such as `worn`; empty for the main one.
  scene: string;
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
