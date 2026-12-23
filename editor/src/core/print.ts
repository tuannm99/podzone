import type { Place, Size } from "./document";
import { drawLayers, type Sources } from "./draw";
import { encodePng, type Strip } from "./png";

export const PRINT_DPI = 300;
const STRIP_ROWS = 256;

// The same as PrintSize in internal/podzone/media/render/render.go.
export const printSize = (area: Size): Size => ({
  width: Math.round((area.width / 25.4) * PRINT_DPI),
  height: Math.round((area.height / 25.4) * PRINT_DPI),
});

// The print area with its layers, in the resolution of the print.
export function printFile(place: Place, area: Size, sources: Sources): Promise<Blob> {
  const size = printSize(area);
  const canvas = document.createElement("canvas");
  canvas.width = size.width;
  canvas.height = STRIP_ROWS;
  const context = canvas.getContext("2d", { willReadFrequently: true })!;
  context.imageSmoothingQuality = "high";
  function* strips(): Generator<Strip> {
    for (let top = 0; top < size.height; top += STRIP_ROWS) {
      const rows = Math.min(STRIP_ROWS, size.height - top);
      context.resetTransform();
      context.clearRect(0, 0, size.width, STRIP_ROWS);
      context.setTransform(size.width / area.width, 0, 0, size.height / area.height, 0, -top);
      drawLayers(context, place.layers, sources);
      yield context.getImageData(0, 0, size.width, rows);
    }
  }
  return encodePng(size.width, size.height, PRINT_DPI, strips());
}
