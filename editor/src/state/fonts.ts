import { signal } from "@preact/signals-react";

import { FONT_PARTS, fontOf, type Text } from "../core/art";
import { newContext, type Context } from "../core/canvas";
import { FONT_PX } from "../core/draw";
import { t } from "../texts";
import { layoutText, type Measure, type TextLayout } from "../core/text";

type WorkerScope = { fonts: FontFaceSet };

const nameOf = ({ font, weight, italic }: Text) =>
  `${font}-${weight}-${italic ? "italic" : "normal"}`;

// Our own files, so that a text looks the same on every computer and in the print.
export class Fonts {
  readonly loaded = signal<ReadonlySet<string>>(new Set());
  readonly failure = signal("");
  private readonly loading = new Map<string, Promise<void>>();
  private readonly layouts = new WeakMap<Text, TextLayout>();
  private context: Context | undefined;

  // Asks again for a file that did not arrive before.
  load(text: Text): Promise<void> {
    const name = nameOf(text);
    let loading = this.loading.get(name);
    if (!loading) {
      loading = this.fetch(text).then(
        () => {
          this.failure.value = "";
          this.loaded.value = new Set([...this.loaded.peek(), name]);
        },
        (error: unknown) => {
          this.loading.delete(name);
          const message = t("The font {name} could not be loaded. Try again.", {
            name: fontOf(text.font).name,
          });
          this.failure.value = message;
          throw new Error(message, { cause: error });
        },
      );
      this.loading.set(name, loading);
    }
    return loading;
  }

  private async fetch({ font, weight, italic }: Text) {
    const style = italic ? "italic" : "normal";
    const faces = FONT_PARTS.map(({ name, range }) => {
      const file = `${import.meta.env.BASE_URL}fonts/${font}/${name}-${weight}-${style}.woff2`;
      return new FontFace(this.familyOf(font), `url(${file})`, {
        weight: String(weight),
        style,
        unicodeRange: range,
      });
    });
    await Promise.all(faces.map((face) => face.load()));
    // A worker has its own.
    const { fonts } = typeof document === "undefined" ? (self as unknown as WorkerScope) : document;
    for (const face of faces) fonts.add(face);
  }

  // Not the name of a font that the computer may have too.
  private readonly familyOf = (font: string) => `podzone-${font}`;

  // Undefined until the font is there.
  readonly get = (text: Text): { font: string; layout: TextLayout } | undefined => {
    if (!this.loaded.value.has(nameOf(text))) return undefined;
    const { font: id, weight, italic } = text;
    const font = `${italic ? "italic " : ""}${weight} ${FONT_PX}px "${this.familyOf(id)}"`;
    let layout = this.layouts.get(text);
    if (!layout) {
      layout = layoutText(text, this.measureWith(font));
      this.layouts.set(text, layout);
    }
    return { font, layout };
  };

  protected measureWith(font: string): Measure {
    this.context ??= newContext(1, 1);
    const { context } = this;
    context.font = font;
    return (text) => {
      const { width, fontBoundingBoxAscent, fontBoundingBoxDescent } = context.measureText(text);
      return {
        width: width / FONT_PX,
        ascent: fontBoundingBoxAscent / FONT_PX,
        descent: fontBoundingBoxDescent / FONT_PX,
      };
    };
  }
}
