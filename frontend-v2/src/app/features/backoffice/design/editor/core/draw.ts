// The only place that draws layers: for the editor, for the previews and for the print.
import { shapePath, styleOf, type Text } from './art';
import type { Art, Layer, ShapeLayer, TextLayer } from './document';
import type { TextLayout } from './text';

type Context = CanvasRenderingContext2D;

// What layers need from outside. Undefined while it is loading, and then the layer is left out.
export type Sources = {
  image(designId: string): CanvasImageSource | undefined;
  text(text: Text): { font: string; layout: TextLayout } | undefined;
};
// The size of the letters in `font` above.
export const FONT_PX = 100;

// An empty canvas with the same size and transform.
function another(context: Context): Context {
  const canvas = document.createElement('canvas');
  canvas.width = context.canvas.width;
  canvas.height = context.canvas.height;
  const out = canvas.getContext('2d')!;
  out.setTransform(context.getTransform());
  out.imageSmoothingQuality = 'high';
  return out;
}

// Pixel by pixel, without the transform.
function put(
  context: Context,
  layer: Context,
  opacity: number,
  operation: GlobalCompositeOperation,
) {
  context.save();
  context.resetTransform();
  context.globalAlpha = opacity;
  context.globalCompositeOperation = operation;
  context.drawImage(layer.canvas, 0, 0);
  context.restore();
}

const operationOf = (layer: Layer): GlobalCompositeOperation =>
  layer.blend === 'normal' ? 'source-over' : layer.blend;

// Draws from bottom to top. The transform of the context takes millimeters.
export function drawLayers(context: Context, layers: Layer[], sources: Sources) {
  for (const layer of layers) {
    if (layer.hidden || layer.opacity === 0) continue;
    if (layer.type !== 'group') {
      drawArt(context, layer, sources);
    } else if (layer.blend !== 'normal') {
      const inner = another(context);
      drawLayers(inner, layer.layers, sources);
      put(context, inner, layer.opacity, operationOf(layer));
    } else if (layer.opacity === 1) {
      drawLayers(context, layer.layers, sources);
    } else {
      // The layers in the group blend with what is below it, and the result fades.
      const inner = another(context);
      put(inner, context, 1, 'source-over');
      drawLayers(inner, layer.layers, sources);
      context.save();
      context.resetTransform();
      context.globalCompositeOperation = 'destination-in';
      context.globalAlpha = 1 - layer.opacity;
      context.fillRect(0, 0, context.canvas.width, context.canvas.height);
      context.restore();
      put(context, inner, layer.opacity, 'lighter');
    }
  }
}

// Whether a part of the layer covers another part of it. These must become one before the layer
// blends or fades.
const hasParts = (layer: Art) =>
  (layer.type === 'text' && !!layer.text.outline) ||
  (layer.type === 'shape' && !!layer.shape.border && !!layer.shape.fill);

function drawArt(context: Context, layer: Art, sources: Sources) {
  const simple = layer.opacity === 1 && layer.blend === 'normal';
  const target = hasParts(layer) && !simple ? another(context) : context;
  target.save();
  if (target === context) {
    target.globalAlpha = layer.opacity;
    target.globalCompositeOperation = operationOf(layer);
  }
  target.translate(layer.x, layer.y);
  target.rotate((layer.rotation * Math.PI) / 180);
  target.scale(layer.flipX ? -1 : 1, layer.flipY ? -1 : 1);
  drawContent(target, layer, sources);
  target.restore();
  if (target !== context) put(context, target, layer.opacity, operationOf(layer));
}

// The middle of the layer is at 0, 0.
function drawContent(context: Context, layer: Art, sources: Sources) {
  switch (layer.type) {
    case 'image': {
      const image = sources.image(layer.designId);
      const { width, height } = layer;
      if (image) context.drawImage(image, -width / 2, -height / 2, width, height);
      break;
    }
    case 'text':
      drawText(context, layer, sources);
      break;
    case 'shape':
      drawShape(context, layer);
      break;
  }
}

function drawShape(context: Context, { shape, width, height }: ShapeLayer) {
  shapePath(context, shape, width, height);
  if (shape.fill) {
    context.fillStyle = styleOf(context, shape.fill, width, height);
    context.fill();
  }
  if (shape.border) {
    // Half of a line is outside of its path, so twice the width ends at the edge.
    context.save();
    context.clip();
    context.strokeStyle = shape.border.color;
    context.lineWidth = shape.border.width * 2;
    context.stroke();
    context.restore();
  }
}

function drawText(context: Context, layer: TextLayer, sources: Sources) {
  const source = sources.text(layer.text);
  if (!source) return;
  const { layout, font } = source;
  const { fill, outline, arc } = layer.text;
  const [width, height] = [layout.width * FONT_PX, layout.height * FONT_PX];
  const letters = (target: Context, how: 'fillText' | 'strokeText') => {
    target.font = font;
    for (const { text, x, y, width, angle } of layout.glyphs) {
      if (angle === 0) {
        target[how](text, x * FONT_PX, y * FONT_PX);
        continue;
      }
      target.save();
      target.translate((x + width / 2) * FONT_PX, y * FONT_PX);
      target.rotate(angle);
      target[how](text, (-width / 2) * FONT_PX, 0);
      target.restore();
    }
  };
  context.scale(layer.width / width, layer.height / height);
  if (outline) {
    context.strokeStyle = outline.color;
    context.lineWidth = outline.width * 2 * FONT_PX;
    context.lineJoin = 'round';
    letters(context, 'strokeText');
  }
  if (arc === 0 || fill.kind === 'solid') {
    context.fillStyle = styleOf(context, fill, width, height);
    letters(context, 'fillText');
    return;
  }
  // A gradient would turn with each letter, so it is poured into all of them at once.
  const inner = another(context);
  letters(inner, 'fillText');
  inner.globalCompositeOperation = 'source-in';
  inner.fillStyle = styleOf(inner, fill, width, height);
  inner.fillRect(-width, -height, 2 * width, 2 * height);
  put(context, inner, context.globalAlpha, context.globalCompositeOperation);
}
