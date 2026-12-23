// The only place that draws layers: for the editor, for the previews and for the print.
import type { Layer } from './document';

type Context = CanvasRenderingContext2D;
export type Images = (designId: string) => CanvasImageSource | undefined;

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

// Draws from bottom to top. The transform of the context takes millimeters.
export function drawLayers(context: Context, layers: Layer[], images: Images) {
  for (const layer of layers) {
    if (layer.hidden || layer.opacity === 0) continue;
    const operation = layer.blend === 'normal' ? 'source-over' : layer.blend;
    if (layer.type === 'image') {
      const image = images(layer.designId);
      if (!image) continue;
      context.save();
      context.globalAlpha = layer.opacity;
      context.globalCompositeOperation = operation;
      context.translate(layer.x, layer.y);
      context.rotate((layer.rotation * Math.PI) / 180);
      context.scale(layer.flipX ? -1 : 1, layer.flipY ? -1 : 1);
      context.drawImage(image, -layer.width / 2, -layer.height / 2, layer.width, layer.height);
      context.restore();
    } else if (layer.blend !== 'normal') {
      const inner = another(context);
      drawLayers(inner, layer.layers, images);
      put(context, inner, layer.opacity, operation);
    } else if (layer.opacity === 1) {
      drawLayers(context, layer.layers, images);
    } else {
      // The layers in the group blend with what is below it, and the result fades.
      const inner = another(context);
      put(inner, context, 1, 'source-over');
      drawLayers(inner, layer.layers, images);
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
