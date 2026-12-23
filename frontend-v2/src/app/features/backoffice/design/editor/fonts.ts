import { Injectable, signal } from '@angular/core';

import { FONT_PARTS, fontOf, type Text } from './core/art';
import { FONT_PX } from './core/draw';
import { layoutText, type Measure, type TextLayout } from './core/text';

const nameOf = ({ font, weight, italic }: Text) =>
  `${font}-${weight}-${italic ? 'italic' : 'normal'}`;

// Our own files, so that a text looks the same on every computer and in the print.
@Injectable({ providedIn: 'root' })
export class Fonts {
  readonly loaded = signal<ReadonlySet<string>>(new Set());
  readonly failure = signal('');
  private readonly loading = new Map<string, Promise<void>>();
  private readonly layouts = new WeakMap<Text, TextLayout>();
  private context: CanvasRenderingContext2D | undefined;

  // Asks again for a file that did not arrive before.
  load(text: Text): Promise<void> {
    const name = nameOf(text);
    let loading = this.loading.get(name);
    if (!loading) {
      loading = this.fetch(text).then(
        () => {
          this.failure.set('');
          this.loaded.update((all) => new Set([...all, name]));
        },
        (error: unknown) => {
          this.loading.delete(name);
          const message = `The font ${fontOf(text.font).name} could not be loaded. Try again.`;
          this.failure.set(message);
          throw new Error(message, { cause: error });
        },
      );
      this.loading.set(name, loading);
    }
    return loading;
  }

  private async fetch({ font, weight, italic }: Text) {
    const style = italic ? 'italic' : 'normal';
    const faces = FONT_PARTS.map(({ name, range }) => {
      const file = new URL(`fonts/${font}/${name}-${weight}-${style}.woff2`, document.baseURI);
      return new FontFace(this.familyOf(font), `url(${file})`, {
        weight: String(weight),
        style,
        unicodeRange: range,
      });
    });
    await Promise.all(faces.map((face) => face.load()));
    for (const face of faces) document.fonts.add(face);
  }

  // Not the name of a font that the computer may have too.
  private readonly familyOf = (font: string) => `podzone-${font}`;

  // Undefined until the font is there.
  readonly get = (text: Text): { font: string; layout: TextLayout } | undefined => {
    if (!this.loaded().has(nameOf(text))) return undefined;
    const { font: id, weight, italic } = text;
    const font = `${italic ? 'italic ' : ''}${weight} ${FONT_PX}px "${this.familyOf(id)}"`;
    let layout = this.layouts.get(text);
    if (!layout) {
      layout = layoutText(text, this.measureWith(font));
      this.layouts.set(text, layout);
    }
    return { font, layout };
  };

  protected measureWith(font: string): Measure {
    this.context ??= document.createElement('canvas').getContext('2d')!;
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
