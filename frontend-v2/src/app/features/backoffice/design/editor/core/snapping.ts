import type { Place, Size } from './document';
import { boundsOf, type Bounds, type Point } from './geometry';
import { allLayers, isImage } from './document';

// Positions that attract the edges and the center of what is moved.
export type Targets = { x: number[]; y: number[] };

export const GRID_MM = 10;

export function targetsOf(place: Place, area: Size, moving: ReadonlySet<string>): Targets {
  const targets: Targets = {
    x: [0, area.width / 2, area.width],
    y: [0, area.height / 2, area.height],
  };
  for (const guide of place.guides) targets[guide.axis].push(guide.at);
  for (const layer of allLayers(place.layers)) {
    if (!isImage(layer) || layer.hidden || moving.has(layer.id)) continue;
    const { left, right, top, bottom } = boundsOf([layer])!;
    targets.x.push(left, (left + right) / 2, right);
    targets.y.push(top, (top + bottom) / 2, bottom);
  }
  return targets;
}

// The shortest way from one of the positions to a target, and that target.
function nearest(positions: number[], targets: number[], reach: number, grid: boolean) {
  let best: { by: number; at: number } | undefined;
  const offer = (from: number, at: number) => {
    const by = at - from;
    if (Math.abs(by) <= reach && (!best || Math.abs(by) < Math.abs(best.by) - 1e-6)) {
      best = { by, at };
    }
  };
  for (const position of positions) {
    for (const target of targets) offer(position, target);
  }
  if (!best && grid) {
    for (const position of positions) offer(position, Math.round(position / GRID_MM) * GRID_MM);
  }
  return best;
}

// `lines` are where something was hit.
export type Snap = { by: Point; lines: { axis: 'x' | 'y'; at: number }[] };

// `reach` is in millimeters.
export function snap(bounds: Bounds, targets: Targets, reach: number, grid: boolean): Snap {
  const { left, right, top, bottom } = bounds;
  const x = nearest([left, (left + right) / 2, right], targets.x, reach, grid);
  const y = nearest([top, (top + bottom) / 2, bottom], targets.y, reach, grid);
  return {
    by: { x: x?.by ?? 0, y: y?.by ?? 0 },
    lines: [
      ...(x ? [{ axis: 'x' as const, at: x.at }] : []),
      ...(y ? [{ axis: 'y' as const, at: y.at }] : []),
    ],
  };
}
