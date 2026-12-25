import { effect, signal } from "@preact/signals-react";
import { placeOf } from "../core/document";
import { ProductPainter } from "../core/product";
import { areaOf, type Editor } from "./editor";
import { Loader } from "./signals";

const DRAW_AFTER_MS = 150;

// Across the picture, so that it cannot be cut off.
function drawMark(canvas: HTMLCanvasElement, text: string) {
  const context = canvas.getContext("2d")!;
  context.resetTransform();
  context.translate(canvas.width / 2, canvas.height / 2);
  context.rotate(-Math.PI / 6);
  context.font = `700 ${canvas.width / 6}px sans-serif`;
  context.textAlign = "center";
  context.textBaseline = "middle";
  context.lineWidth = canvas.width / 300;
  context.fillStyle = "rgb(255 255 255 / 0.22)";
  context.strokeStyle = "rgb(0 0 0 / 0.16)";
  context.fillText(text, 0, 0);
  context.strokeText(text, 0, 0);
  context.resetTransform();
}

// One drawing for each picture of the screen, so that all of them together do not stop the page.
const waiting = new Set<() => void>();
function drawInTurn(draw: () => void): () => void {
  if (waiting.size === 0) requestAnimationFrame(next);
  waiting.add(draw);
  return () => void waiting.delete(draw);
}

function next() {
  const [draw] = waiting;
  if (!draw) return;
  try {
    draw();
  } finally {
    waiting.delete(draw);
    if (waiting.size > 0) requestAnimationFrame(next);
  }
}

export type ThumbOptions = { view: string; size: number; mark: string };

/** Another photo of the product with the present design, drawn into the canvas. Returns what stops it. */
export function showThumb(
  editor: Editor,
  canvas: HTMLCanvasElement,
  { view: name, size, mark }: ThumbOptions,
): () => void {
  // Photos that are never scrolled into view are not loaded.
  const seen = signal(false);
  const observer = new IntersectionObserver((entries) => {
    if (!entries.some((entry) => entry.isIntersecting)) return;
    seen.value = true;
    observer.disconnect();
  });
  observer.observe(canvas);
  const photo = new Loader(
    () => {
      const blank = editor.template.value;
      const view = blank?.views.find((item) => item.name === name);
      return seen.value && view
        ? { id: blank!.id, view, color: editor.colorName.value }
        : undefined;
    },
    async ({ id, view, color }) =>
      new ProductPainter(await editor.photos.load(id, view, color, size)),
  );
  function draw(painter: ProductPainter) {
    const { view } = painter.photo;
    const color = editor.color.peek();
    if (!color) return;
    const { document } = editor.committed.peek();
    canvas.width = size;
    canvas.height = Math.round((size * view.height) / view.width);
    const camera = { scale: size / view.width, x: 0, y: 0 };
    const printOf = (sideName: string) => {
      const side = editor.template.peek()?.sides.find((item) => item.name === sideName);
      return side && { area: areaOf(side), layers: placeOf(document, sideName).layers };
    };
    painter.paint(canvas, camera, color, printOf, editor.sources);
    if (mark) drawMark(canvas, mark);
  }
  const stops = [
    photo.start(),
    effect(() => {
      // Drawn again when these change, or when more pictures or fonts have arrived.
      void editor.committed.value;
      void editor.color.value;
      void editor.previews.all;
      void editor.fonts.loaded.value;
      void editor.subjects.found.value;
      const loaded = photo.value;
      // The next drag comes first.
      if (!loaded || editor.dragging.value) return;
      let cancel = () => {};
      const timer = setTimeout(() => {
        cancel = drawInTurn(() => draw(loaded));
      }, DRAW_AFTER_MS);
      return () => {
        clearTimeout(timer);
        cancel();
      };
    }),
  ];
  return () => {
    observer.disconnect();
    stops.forEach((stop) => stop());
  };
}
