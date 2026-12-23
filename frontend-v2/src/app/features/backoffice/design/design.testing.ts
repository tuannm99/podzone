import { HttpTestingController, type TestRequest } from '@angular/common/http/testing';
import type { RouterTestingHarness } from '@angular/router/testing';
import { vi } from 'vitest';

// Data and helpers for the specs of the design screens.

const side = (name: string, overlaps: string[] = [], mainView = name) => ({
  name,
  printWidthMm: 300,
  printHeightMm: 400,
  mainView,
  overlaps,
});
const surface = (name: string) => ({
  side: name,
  printCorners: [
    { x: 600, y: 500 },
    { x: 1400, y: 500 },
    { x: 1400, y: 1567 },
    { x: 600, y: 1567 },
  ],
  maskUrl: 'http://files/mask',
  displacementUrl: 'http://files/displacement',
  displacementPx: 10,
});
const view = (name: string, kind: string, ...sides: string[]) => ({
  name,
  kind,
  imageWidth: 2000,
  imageHeight: 2000,
  baseUrl: 'http://files/base',
  colorUrls: {},
  maskUrl: 'http://files/product',
  shadingUrl: 'http://files/shading',
  surfaces: sides.map(surface),
});

export const CATALOG = {
  warnDpi: 150,
  minDpi: 75,
  templates: [
    {
      id: 'mug-1',
      name: 'Mug',
      productType: 'mug',
      sides: [side('left', ['around']), side('around', ['left'], 'front')],
      views: [view('left', 'angle', 'left', 'around'), view('front', 'angle', 'around')],
      colors: [{ name: 'White', hex: '#ffffff' }],
    },
    {
      id: 'tee-2',
      name: 'Basic Tee',
      productType: 'T-Shirt',
      sides: [side('front'), side('back'), side('left-sleeve')],
      views: [
        view('front', 'angle', 'front', 'left-sleeve'),
        view('back', 'angle', 'back'),
        view('left-sleeve', 'angle', 'left-sleeve'),
        view('collar', 'detail', 'front'),
        view('front-worn', 'scene', 'front', 'left-sleeve'),
        view('back-worn', 'scene', 'back'),
      ],
      colors: [
        { name: 'White', hex: '#ffffff' },
        { name: 'Black', hex: '#1a1a1a' },
      ],
    },
  ],
};

export const DESIGN = {
  id: 'd1',
  name: 'moon.png',
  status: 'ready',
  error: '',
  width: 3000,
  height: 3000,
  previewUrl: 'http://files/moon',
  imageUrl: 'http://files/original',
};

export const PLACEMENT = {
  side: 'front',
  designId: 'd1',
  centerXMm: 150,
  centerYMm: 200,
  widthMm: 300,
  rotationDegrees: 0,
};

export const render = (
  kind: string,
  color: string,
  status: string,
  error = '',
  view = 'front',
) => ({
  kind,
  side: kind === 'print' ? 'front' : '',
  view: kind === 'print' ? '' : view,
  color,
  status,
  error,
  url: status === 'done' ? `http://files/${kind}` : '',
});

export const revision = (id: string, ...renders: ReturnType<typeof render>[]) => ({
  id,
  templateId: 'tee-2',
  placements: [
    {
      ...PLACEMENT,
      dpi: 254,
      art: { name: 'moon.png', width: 3000, height: 3000, previewUrl: 'http://files/moon' },
    },
  ],
  renders,
});
export const READY = revision('r1', render('mockup', 'Black', 'done'), render('print', '', 'done'));

export const variant = (color: string) => ({
  id: color,
  sku: color,
  color,
  size: 'M',
  baseCost: null,
  retailPrice: null,
  archived: false,
});
export const PRODUCT = {
  id: 'p1',
  version: 1,
  title: 'Moon Tee',
  description: '',
  productType: 't-shirt',
  preferredPartnerId: null,
  currency: 'USD',
  status: 'active',
  approvedDesignRevisionId: null as string | null,
  variants: [variant('black')],
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
};

// Answers requests and works the page like a person.
export function driver(backend: HttpTestingController, harness: () => RouterTestingHarness) {
  const root = () => harness().routeNativeElement!;
  const settle = async () => {
    // Not whenStable: the pictures of the stage never load here.
    for (let round = 0; round < 3; round++) {
      await new Promise((resolve) => setTimeout(resolve));
      harness().detectChanges();
    }
  };
  const next = (method: string, path: string): Promise<TestRequest> =>
    vi.waitFor(
      () => backend.expectOne((r) => r.method === method && r.url.endsWith(path)),
      // Longer than one poll.
      { timeout: 4000 },
    );
  const button = (label: string) =>
    [...root().querySelectorAll('button')].find(
      (item) => (item.getAttribute('aria-label') ?? item.textContent?.trim()) === label,
    )!;
  const input = (label: string) =>
    [...root().querySelectorAll('label')]
      .find((item) => item.textContent?.trim().startsWith(label))!
      .querySelector<HTMLInputElement>('input, select')!;
  return {
    root,
    settle,
    next,
    button,
    input,
    text: () => (root().textContent ?? '').replace(/\s+/g, ' '),
    answer: async (method: string, path: string, body: object) => {
      const request = await next(method, path);
      request.flush(body);
      await settle();
      return request.request;
    },
    click: async (label: string) => {
      button(label).click();
      await settle();
    },
    enter: async (label: string, value: string) => {
      input(label).value = value;
      input(label).dispatchEvent(new Event('change'));
      await settle();
    },
  };
}
