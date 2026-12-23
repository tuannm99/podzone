// Small things that everything that draws needs.
import type { Pixels } from './pixels';

export type Context = CanvasRenderingContext2D;

const LEVELS = 24;

export function newContext(width: number, height: number, read = false): Context {
  const canvas = document.createElement('canvas');
  canvas.width = Math.max(1, Math.round(width));
  canvas.height = Math.max(1, Math.round(height));
  const context = canvas.getContext('2d', { willReadFrequently: read })!;
  context.imageSmoothingQuality = 'high';
  return context;
}

export const readAll = (context: Context): Pixels & ImageData =>
  context.getImageData(0, 0, context.canvas.width, context.canvas.height);

// ---- Lines with soft edges.

export type Line = { points: number[]; size: number; hardness: number; opacity: number };

// Many lines in each other, from wide to narrow, that together become as opaque as they should.
export function drawLine(context: Context, { points, size, hardness, opacity }: Line) {
  context.lineCap = 'round';
  context.lineJoin = 'round';
  context.beginPath();
  context.moveTo(points[0], points[1]);
  // A line without length would not be seen.
  if (points.length === 2) context.lineTo(points[0] + size / 1000, points[1]);
  for (let at = 2; at < points.length; at += 2) context.lineTo(points[at], points[at + 1]);
  const levels = hardness >= 1 ? 1 : LEVELS;
  let clear = 1;
  for (let level = 1; level <= levels; level++) {
    const at = level / levels;
    const next = 1 - opacity * at * at * (3 - 2 * at);
    context.globalAlpha = clear > 0 ? 1 - next / clear : 0;
    context.lineWidth = size * (levels === 1 ? 1 : 1 - (1 - hardness) * ((level - 1) / levels));
    context.stroke();
    clear = next;
  }
  context.globalAlpha = 1;
}
