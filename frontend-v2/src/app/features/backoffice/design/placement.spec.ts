import type { Placement, TemplateSide } from './mockup.types';
import {
  apply,
  applyInverse,
  corners,
  coverage,
  dpi,
  fit,
  heightMm,
  moveTo,
  resizeTo,
  samePlacements,
  toPhoto,
  turnTo,
  viewOf,
  withRotation,
  withWidth,
} from './placement';

const SIDE: TemplateSide = {
  name: 'front',
  imageWidth: 2000,
  imageHeight: 2000,
  printCorners: [
    { x: 600, y: 500 },
    { x: 1400, y: 520 },
    { x: 1390, y: 1580 },
    { x: 590, y: 1560 },
  ],
  printWidthMm: 300,
  printHeightMm: 400,
  baseUrl: '',
  maskUrl: '',
  productMaskUrl: '',
  shadingUrl: '',
  displacementUrl: '',
  displacementPx: 0,
  mainView: 'front',
  overlaps: [],
};
const WIDE = { width: 3000, height: 1000 };
const PLACED: Placement = {
  side: 'front',
  designId: 'd1',
  centerXMm: 150,
  centerYMm: 200,
  widthMm: 120,
  rotationDegrees: 0,
};

describe('placement', () => {
  it('fits wide and tall designs into the print area', () => {
    const wide = fit('d1', WIDE, SIDE);
    expect(wide).toEqual({ ...PLACED, widthMm: 300 });
    expect(heightMm(wide, WIDE)).toBe(100);
    const tall = fit('d1', { width: 1000, height: 3000 }, SIDE);
    expect(tall.widthMm).toBe(133.3);
    expect(coverage(tall, { width: 1000, height: 3000 }, SIDE)).toBe('inside');
  });

  it('computes the resolution of the print', () => {
    expect(dpi({ ...PLACED, widthMm: 254 }, WIDE)).toBe(300);
  });

  it('tells when the print area cuts the design', () => {
    expect(coverage(PLACED, WIDE, SIDE)).toBe('inside');
    expect(coverage({ ...PLACED, centerXMm: 50 }, WIDE, SIDE)).toBe('cut');
    expect(coverage({ ...PLACED, centerXMm: -60 }, WIDE, SIDE)).toBe('outside');
    // Turned, the design is 40 wide and 120 high.
    const turned = { ...PLACED, centerXMm: 20, rotationDegrees: 90 };
    expect(coverage(turned, WIDE, SIDE)).toBe('inside');
  });

  it('keeps the center on the print area while moving', () => {
    expect(moveTo(PLACED, { x: -40, y: 90.04 }, SIDE)).toMatchObject({
      centerXMm: 0,
      centerYMm: 90,
    });
  });

  it('resizes to the pointer, also when turned', () => {
    const turned = { ...PLACED, rotationDegrees: 30 };
    const corner = corners({ ...turned, widthMm: 200 }, WIDE)[2];
    expect(resizeTo(turned, corner, WIDE, SIDE)).toEqual({ ...turned, widthMm: 200 });
    expect(withWidth(PLACED, 9999, SIDE).widthMm).toBe(1200);
    expect(withWidth(PLACED, -5, SIDE).widthMm).toBe(1);
  });

  it('turns clockwise and stops at right angles', () => {
    expect(turnTo(PLACED, { x: 150, y: 0 }).rotationDegrees).toBe(0);
    expect(turnTo(PLACED, { x: 300, y: 203 }).rotationDegrees).toBe(90);
    expect(turnTo(PLACED, { x: 250, y: 100 }).rotationDegrees).toBe(45);
    expect(withRotation(PLACED, 270).rotationDegrees).toBe(-90);
    expect(withRotation(PLACED, -180).rotationDegrees).toBe(180);
  });

  it('maps the print area onto the photo and back', () => {
    const matrix = toPhoto(SIDE);
    expect(apply(matrix, { x: 300, y: 0 })).toEqual({ x: 1400, y: 520 });
    const back = applyInverse(matrix, apply(matrix, { x: 120, y: 80 }));
    expect(back.x).toBeCloseTo(120);
    expect(back.y).toBeCloseTo(80);
  });

  it('shows the print area with a margin, within the photo', () => {
    const view = viewOf(SIDE);
    expect(view.width).toBeCloseTo(1512);
    expect(view.x + view.width / 2).toBeCloseTo(995);
    expect(view.y + view.height / 2).toBeCloseTo(1040);
    const high = SIDE.printCorners.map(({ x, y }) => ({ x, y: y - 450 }));
    expect(viewOf({ ...SIDE, printCorners: high }).y).toBe(0);
    expect(viewOf({ ...SIDE, imageHeight: 1600 })).toMatchObject({ height: 1512, y: 88 });
  });

  it('compares placements without order and without the resolution', () => {
    const back = { ...PLACED, side: 'back' };
    const answered = { ...PLACED, dpi: 200 };
    expect(samePlacements([PLACED, back], [back, answered])).toBe(true);
    expect(samePlacements([PLACED], [{ ...PLACED, widthMm: 121 }])).toBe(false);
    expect(samePlacements([PLACED], [])).toBe(false);
  });
});
