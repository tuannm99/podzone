import { Injectable, computed, inject, signal } from '@angular/core';

import { solid, type Line } from './core/art';
import type { Art, Place, ShapeLayer } from './core/document';
import type { Point } from './core/geometry';
import {
  MAX_NODES,
  corner,
  flatten,
  moveNode,
  nodesInPlace,
  splitAt,
  toggleNode,
  withNodes,
  type Node,
  type NodePart,
} from './core/path';
import * as commands from './core/commands';
import { EditorService } from './editor.service';
import { PixelTools } from './pixel-tools.service';

const TOO_MANY = 'A path has at most 200 points. Start another one.';

export type NodeDrag = { start: Place; layer: ShapeLayer; index: number; part: NodePart };

// The pen (PZEP-0028): draws a path point by point, and changes the points of the selected one.
// Points are millimeters of the place.
@Injectable()
export class PenTool {
  private readonly editor = inject(EditorService);
  private readonly pixels = inject(PixelTools);

  // Makes a shape, or a mask of the selected layer.
  readonly purpose = signal<'shape' | 'mask'>('shape');
  readonly width = signal(1.5);

  // What is being drawn.
  readonly nodes = signal<Node[]>([]);
  readonly drawing = computed(() => this.nodes().length > 0);

  // The path whose points can be changed.
  readonly path = computed<ShapeLayer | undefined>(() => {
    const layer = this.editor.single();
    if (this.drawing() || this.purpose() === 'mask' || this.editor.readOnly()) return undefined;
    return layer?.type === 'shape' && layer.shape.path && !this.editor.locked() ? layer : undefined;
  });

  add(at: Point): boolean {
    if (this.nodes().length >= MAX_NODES) {
      this.editor.failure.set(TOO_MANY);
      return false;
    }
    this.nodes.update((nodes) => [...nodes, corner(at)]);
    return true;
  }

  // While the pointer is still down.
  changeLast(node: Node) {
    this.nodes.update((nodes) => [...nodes.slice(0, -1), node]);
  }

  back() {
    this.nodes.update((nodes) => nodes.slice(0, -1));
  }

  clear() {
    this.nodes.set([]);
  }

  finish(closed: boolean) {
    const nodes = this.nodes();
    this.clear();
    if (nodes.length < 2) return;
    const { editor } = this;
    if (this.purpose() === 'mask') {
      this.pixels.lasso(flatten(nodes, true));
      return;
    }
    const { width, height } = editor.area();
    const color = editor.nextColor();
    const area = { x: width / 2, y: height / 2, width, height, rotation: 0 };
    const blank = editor.makeShape('path', area);
    const shape = closed
      ? { ...blank.shape, fill: solid(color), border: null }
      : { ...blank.shape, fill: null, border: { width: this.width(), color } };
    editor.addArt(this.tidy({ ...blank, name: 'Path', shape }, nodes, closed));
  }

  private tidy(layer: ShapeLayer, nodes: Node[], closed: boolean): Art {
    return commands.setArt(
      { layers: [layer], guides: [] },
      layer.id,
      () => withNodes(layer, nodes, closed) as Art,
      this.editor.area(),
    ).layers[0] as Art;
  }

  // ---- The selected path.

  private commit(label: string, layer: ShapeLayer, nodes: Node[], closed?: boolean, merge = false) {
    const whole = closed ?? layer.shape.path!.closed;
    const { editor } = this;
    const change = () => withNodes(layer, nodes, whole) as Art;
    const place = commands.setArt(editor.place(), layer.id, change, editor.area());
    editor.commit(label, place, merge);
  }

  // Shows it, until the pointer is let go.
  drag({ start, layer, index, part }: NodeDrag, to: Point, alone: boolean) {
    const { editor } = this;
    const nodes = nodesInPlace(layer);
    nodes[index] = moveNode(nodes[index], part, to, alone);
    const change = () => withNodes(layer, nodes, layer.shape.path!.closed) as Art;
    editor.preview(commands.setArt(start, layer.id, change, editor.area()));
  }

  toggle(index: number) {
    const layer = this.path();
    if (!layer) return;
    const nodes = nodesInPlace(layer);
    nodes[index] = toggleNode(nodes, index, layer.shape.path!.closed);
    this.commit('Bend the path', layer, nodes);
  }

  remove(index: number) {
    const layer = this.path();
    if (!layer) return;
    const nodes = nodesInPlace(layer).filter((_, at) => at !== index);
    if (nodes.length < 2) this.editor.remove();
    else this.commit('Remove a point', layer, nodes);
  }

  // Adds a point where the path is near enough. Returns whether it did.
  split(at: Point, near: number): boolean {
    const layer = this.path();
    if (!layer) return false;
    const nodes = splitAt(nodesInPlace(layer), layer.shape.path!.closed, at, near);
    if (!nodes) return false;
    if (nodes.length > MAX_NODES) this.editor.failure.set(TOO_MANY);
    else this.commit('Add a point', layer, nodes);
    return true;
  }

  setWidth(layer: ShapeLayer, border: Line | null, merge: boolean) {
    const { shape } = layer;
    // Something has to be left to see.
    const fill = border ? shape.fill : (shape.fill ?? solid(shape.border?.color ?? '#1a1a1a'));
    const changed = { ...layer, shape: { ...shape, border, fill } };
    this.commit('Border', changed, nodesInPlace(layer), undefined, merge);
  }

  close(closed: boolean) {
    const layer = this.path() ?? this.editor.single();
    if (layer?.type !== 'shape' || !layer.shape.path) return;
    const { shape } = layer;
    // A closed path without a fill would look the same.
    const fill = closed && !shape.fill ? solid(shape.border?.color ?? '#1a1a1a') : shape.fill;
    const nodes = nodesInPlace(layer);
    this.commit(
      closed ? 'Close the path' : 'Open the path',
      { ...layer, shape: { ...shape, fill } },
      nodes,
      closed,
    );
  }
}
