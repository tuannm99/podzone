// Where the letters of a text are. All lengths are parts of the size of the font.
import type { Text } from './art';
import type { Size } from './document';

// The width of a text, and how far its letters reach above and below the line.
export type Measure = (text: string) => { width: number; ascent: number; descent: number };

// A letter, or a whole line when nothing separates its letters. `x` is its left end on the base
// line, before it is turned around the middle of that line.
export type Glyph = { text: string; x: number; y: number; width: number; angle: number };
// The middle of the text is at 0, 0.
export type TextLayout = Size & { glyphs: Glyph[] };

const MIN_RADIUS = 0.3;

// What a person sees as one letter, such as `ế` made of three characters.
export function lettersOf(text: string): string[] {
  return [...new Intl.Segmenter(undefined, { granularity: 'grapheme' }).segment(text)].map(
    ({ segment }) => segment,
  );
}

export function layoutText(text: Text, measure: Measure): TextLayout {
  // Composed letters are the ones that fonts have.
  const lines = text.content.normalize('NFC').split('\n');
  const { ascent, descent } = measure('Ấg');
  const spacing = text.letterSpacing;
  const whole = text.arc === 0 && spacing === 0;
  const rows = lines.map((line) => {
    if (whole) {
      const { width } = measure(line);
      return { width, letters: line ? [{ text: line, at: 0, width }] : [] };
    }
    let before = '';
    let at = 0;
    const letters = lettersOf(line).map((letter, index) => {
      // Of the whole beginning, so that pairs like `AV` stay close.
      before += letter;
      const end = measure(before).width + index * spacing;
      const placed = { text: letter, at, width: end - at };
      at = end + spacing;
      return placed;
    });
    return { width: letters.length > 0 ? at - spacing : 0, letters };
  });
  const width = Math.max(...rows.map((row) => row.width), 0.1);
  const height = lines.length * text.lineHeight;
  const startOf = (row: number) => {
    const free = width - rows[row].width;
    return text.align === 'left' ? 0 : text.align === 'right' ? free : free / 2;
  };
  const baseOf = (row: number) =>
    (row + 0.5) * text.lineHeight + (ascent - descent) / 2 - height / 2;

  if (text.arc === 0) {
    const glyphs = rows.flatMap((row, index) =>
      row.letters.map((letter) => ({
        text: letter.text,
        width: letter.width,
        x: startOf(index) + letter.at - width / 2,
        y: baseOf(index),
        angle: 0,
      })),
    );
    return { width, height, glyphs };
  }

  // The widest line covers the arc. Other lines are on circles with the same middle.
  const direction = Math.sign(text.arc);
  const radius = width / ((Math.abs(text.arc) * Math.PI) / 180);
  const placed = rows.flatMap((row, index) => {
    const own = Math.max(radius - direction * baseOf(index), MIN_RADIUS);
    return row.letters.map((letter) => {
      const along = startOf(index) + letter.at + letter.width / 2 - width / 2;
      const angle = (along / radius) * direction;
      return {
        text: letter.text,
        width: letter.width,
        x: Math.sin(angle) * own * direction,
        y: -Math.cos(angle) * own * direction,
        angle,
      };
    });
  });
  // The box around all letters.
  const xs: number[] = [];
  const ys: number[] = [];
  for (const { x, y, width, angle } of placed) {
    const [cos, sin] = [Math.cos(angle), Math.sin(angle)];
    for (const side of [-width / 2, width / 2]) {
      for (const up of [-ascent, descent]) {
        xs.push(x + side * cos - up * sin);
        ys.push(y + side * sin + up * cos);
      }
    }
  }
  const [left, right] = [Math.min(...xs), Math.max(...xs)];
  const [top, bottom] = [Math.min(...ys), Math.max(...ys)];
  return {
    width: Math.max(right - left, 0.1),
    height: Math.max(bottom - top, 0.1),
    glyphs: placed.map((glyph) => ({
      ...glyph,
      x: glyph.x - (left + right) / 2 - glyph.width / 2,
      y: glyph.y - (top + bottom) / 2,
    })),
  };
}
