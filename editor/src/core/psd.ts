// Reads Photoshop files: the layers with 8 bits for each color, and what of their settings a
// design has too. https://www.adobe.com/devnet-apps/photoshop/fileformatashtml/
import { t } from "../texts";
import { MAX_NAME, type Blend } from "./document";
import type { Pixels } from "./pixels";

type Settings = { name: string; hidden: boolean; opacity: number; blend: Blend };
// Positions are pixels of the file. The first of a list is at the bottom.
export type PsdLayer = Settings & {
  kind: "layer";
  left: number;
  top: number;
  width: number;
  height: number;
  clip: boolean;
  // Undefined when there is nothing to see. It is unpacked each time.
  pixels(): Pixels | undefined;
};
export type PsdGroup = Settings & { kind: "group"; layers: PsdNode[] };
export type PsdNode = PsdLayer | PsdGroup;
export type Psd = { width: number; height: number; layers: PsdNode[]; notes: string[] };

const BLEND_KEYS: Record<string, Blend> = {
  norm: "normal",
  pass: "normal",
  "mul ": "multiply",
  scrn: "screen",
  over: "overlay",
  dark: "darken",
  lite: "lighten",
  "div ": "color-dodge",
  idiv: "color-burn",
  hLit: "hard-light",
  sLit: "soft-light",
  diff: "difference",
  smud: "exclusion",
};
// Layers that change the colors below them.
const ADJUSTMENTS = new Set([
  "hue ",
  ..."levl curv hue2 brit blnc blwh expA selc mixr nvrt post thrs vibA phfl clrL grdm CgEd".split(
    " ",
  ),
]);
const EFFECTS = new Set(["lfx2", "lrFX", "lmfx"]);
const MODES: Record<number, string> = {
  0: "bitmap",
  2: "indexed",
  4: "CMYK",
  7: "multichannel",
  8: "duotone",
  9: "Lab",
};
const [GRAY, RGB] = [1, 3];
const [ALPHA, USER_MASK] = [-1, -2];
// A canvas and the server take no more.
const MAX_SIDE = 30_000;
const MAX_PIXELS = 100_000_000;
const DAMAGED = "This Photoshop file is damaged." as const;

class Reader {
  private readonly view: DataView;
  readonly bytes: Uint8Array;
  at: number;

  constructor(bytes: Uint8Array, at = 0) {
    this.bytes = bytes;
    this.at = at;
    this.view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  }

  private take(length: number): number {
    const at = this.at;
    if (length < 0 || at + length > this.bytes.length) throw new Error(t(DAMAGED));
    this.at += length;
    return at;
  }

  skip = (length: number) => void this.take(length);
  u8 = () => this.view.getUint8(this.take(1));
  u16 = () => this.view.getUint16(this.take(2));
  i16 = () => this.view.getInt16(this.take(2));
  u32 = () => this.view.getUint32(this.take(4));
  i32 = () => this.view.getInt32(this.take(4));
  text = (length: number) => String.fromCharCode(...this.slice(length));
  slice(length: number): Uint8Array {
    const at = this.take(length);
    return this.bytes.subarray(at, at + length);
  }
  // A part with its length before it.
  part = () => new Reader(this.slice(this.u32()));
  get left() {
    return this.bytes.length - this.at;
  }
}

export const isPsd = (bytes: Uint8Array) => String.fromCharCode(...bytes.subarray(0, 4)) === "8BPS";

type Rect = { left: number; top: number; right: number; bottom: number };
type Channel = { id: number; data: Uint8Array };
type Mask = Rect & { outside: number; invert: boolean };
type LayerRecord = Rect &
  Settings & {
    clip: boolean;
    channels: { id: number; length: number }[];
    mask?: Mask;
    // 1 and 2 are groups, and 3 is where a group begins.
    section: number;
    keys: Set<string>;
  };

export function readPsd(buffer: ArrayBuffer): Psd {
  const file = new Reader(new Uint8Array(buffer));
  if (file.left < 26 || file.text(4) !== "8BPS")
    throw new Error(t("This is not a Photoshop file."));
  if (file.u16() !== 1) {
    throw new Error(t("Large Photoshop files (PSB) are not supported. Save it as PSD."));
  }
  file.skip(6);
  const count = file.u16();
  const [height, width, depth, mode] = [file.u32(), file.u32(), file.u16(), file.u16()];
  if (mode !== RGB && mode !== GRAY) {
    throw new Error(
      t("This Photoshop file has other colors ({mode}). Change it to RGB and save again.", {
        mode: MODES[mode] ?? "?",
      }),
    );
  }
  if (depth !== 8) {
    throw new Error(
      t("This Photoshop file has {depth} bits for a color. Change it to 8 bits.", { depth }),
    );
  }
  if (!width || !height || Math.max(width, height) > MAX_SIDE || width * height > MAX_PIXELS) {
    throw new Error(t("This Photoshop file has too many pixels. It may have 100 million."));
  }
  file.part();
  file.part();
  const size = { width, height };
  const layers = file.part();
  const notes = new Set<string>();
  const { nodes, transparent } =
    layers.left > 4
      ? readLayers(layers.part(), size, mode, notes)
      : { nodes: [], transparent: false };
  if (nodes.length > 0) return { ...size, layers: nodes, notes: [...notes] };
  const whole = { left: 0, top: 0, right: width, bottom: height };
  const pixels = () => flat(new Reader(file.bytes, file.at), size, count, mode, transparent);
  const settings = { name: "Picture", hidden: false, opacity: 1, blend: "normal" as const };
  const layer: PsdLayer = { ...settings, ...boxOf(whole), kind: "layer", clip: false, pixels };
  return { ...size, layers: [layer], notes: [...notes] };
}

const boxOf = ({ left, top, right, bottom }: Rect) => ({
  left,
  top,
  width: right - left,
  height: bottom - top,
});

function readLayers(
  info: Reader,
  size: { width: number; height: number },
  mode: number,
  notes: Set<string>,
) {
  if (info.left < 2) return { nodes: [], transparent: false };
  // Less than 0 when the whole picture has transparency.
  const count = info.i16();
  const records = Array.from({ length: Math.abs(count) }, () => readRecord(info));
  const stack: PsdNode[][] = [[]];
  for (const record of records) {
    const channels = record.channels.map(({ id, length }) => ({ id, data: info.slice(length) }));
    const { name, hidden, opacity, blend, clip, section } = record;
    const settings = { name, hidden, opacity, blend };
    if (section === 3) {
      stack.push([]);
    } else if (section === 1 || section === 2) {
      const layers = stack.length > 1 ? stack.pop()! : [];
      if (clip) notes.add(t("Groups that were clipped to a layer are shown whole."));
      if (layers.length > 0) stack.at(-1)!.push({ ...settings, kind: "group", layers });
    } else {
      noteOf(record, notes);
      // Only what is on the canvas.
      const shown = {
        left: Math.max(record.left, 0),
        top: Math.max(record.top, 0),
        right: Math.min(record.right, size.width),
        bottom: Math.min(record.bottom, size.height),
      };
      if (shown.right <= shown.left || shown.bottom <= shown.top) continue;
      const pixels = () => pixelsOf(record, channels, shown, mode);
      stack.at(-1)!.push({ ...settings, ...boxOf(shown), kind: "layer", clip, pixels });
    }
  }
  while (stack.length > 1) stack.at(-2)!.push(...stack.pop()!);
  return { nodes: stack[0], transparent: count < 0 };
}

function noteOf({ keys }: LayerRecord, notes: Set<string>) {
  for (const key of keys) {
    if (ADJUSTMENTS.has(key)) notes.add(t("Adjustment layers were left out."));
    if (EFFECTS.has(key)) notes.add(t("Layer styles, such as shadows and strokes, were left out."));
    if (key === "TySh") notes.add(t("Texts became pictures."));
    if (key.startsWith("blend "))
      notes.add(t("Some blend modes are not known here and became normal."));
  }
}

function readRecord(info: Reader): LayerRecord {
  const [top, left, bottom, right] = [info.i32(), info.i32(), info.i32(), info.i32()];
  const channels = Array.from({ length: info.u16() }, () => ({
    id: info.i16(),
    length: info.u32(),
  }));
  info.skip(4);
  const key = info.text(4);
  const [opacity, clipping, flags] = [info.u8(), info.u8(), info.u8()];
  info.skip(1);
  const extra = info.part();
  const mask = readMask(extra.part());
  extra.part();
  const length = extra.u8();
  let name = readName(extra.slice(length));
  // Padded to 4 bytes with its length.
  extra.skip((4 - ((length + 1) % 4)) % 4);
  const keys = new Set<string>();
  let [section, blend, fill] = [0, key, 1];
  while (extra.left >= 12) {
    extra.skip(4);
    const kind = extra.text(4);
    const block = extra.part();
    if (block.left % 2 && extra.left > 0) extra.skip(1);
    keys.add(kind);
    if (kind === "luni") name = readUnicode(block);
    if (kind === "iOpa") fill = block.u8() / 255;
    if (kind === "lsct" && block.left >= 4) {
      section = block.u32();
      if (block.left >= 8) {
        block.skip(4);
        blend = block.text(4);
      }
    }
  }
  if (!BLEND_KEYS[blend]) keys.add(`blend ${blend}`);
  return {
    left,
    top,
    right,
    bottom,
    channels,
    mask,
    section,
    keys,
    name: name.replace(/\0/g, "").trim().slice(0, MAX_NAME) || t("Layer"),
    hidden: (flags & 2) !== 0,
    opacity: Math.round((opacity / 255) * fill * 100) / 100,
    blend: BLEND_KEYS[blend] ?? "normal",
    clip: clipping === 1,
  };
}

// Photoshop also writes the name in Unicode. Others do not always, and many use UTF-8 here.
function readName(bytes: Uint8Array): string {
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return String.fromCharCode(...bytes);
  }
}

function readUnicode(block: Reader): string {
  const length = Math.min(block.u32(), Math.floor(block.left / 2));
  return Array.from({ length }, () => String.fromCharCode(block.u16())).join("");
}

function readMask(part: Reader): Mask | undefined {
  if (part.left < 18) return undefined;
  const [top, left, bottom, right] = [part.i32(), part.i32(), part.i32(), part.i32()];
  const [outside, flags] = [part.u8(), part.u8()];
  if (flags & 2) return undefined;
  return { left, top, right, bottom, outside, invert: (flags & 4) !== 0 };
}

// ---- Pixels.

// Packed rows, each of them with its own length.
function unpack(rows: Reader, lengths: number[], width: number): Uint8Array {
  const out = new Uint8Array(width * lengths.length);
  lengths.forEach((length, row) => {
    const packed = rows.slice(length);
    const end = (row + 1) * width;
    let to = row * width;
    for (let at = 0; at < packed.length && to < end;) {
      const count = packed[at++];
      if (count < 128) {
        const some = packed.subarray(at, at + Math.min(count + 1, end - to));
        out.set(some, to);
        to += some.length;
        at += count + 1;
      } else if (count > 128) {
        out.fill(packed[at++], to, Math.min(to + 257 - count, end));
        to += 257 - count;
      }
    }
  });
  return out;
}

function planesOf(reader: Reader, width: number, height: number, count: number): Uint8Array[] {
  const packing = reader.u16();
  const planes = Array.from({ length: count });
  if (packing === 0) return planes.map(() => reader.slice(width * height));
  if (packing !== 1) {
    throw new Error(
      t("This Photoshop file is packed in an unusual way. Save it again in Photoshop."),
    );
  }
  const lengths = planes.map(() => Array.from({ length: height }, () => reader.u16()));
  return lengths.map((rows) => unpack(reader, rows, width));
}

const planeOf = (
  channel: Channel | undefined,
  { width, height }: { width: number; height: number },
) =>
  channel && channel.data.length > 2 && width > 0 && height > 0
    ? planesOf(new Reader(channel.data), width, height, 1)[0]
    : undefined;

function pixelsOf(record: LayerRecord, channels: Channel[], shown: Rect, mode: number) {
  const box = boxOf(record);
  const plane = (id: number) =>
    planeOf(
      channels.find((channel) => channel.id === id),
      box,
    );
  const gray = mode === GRAY;
  const [red, green, blue] = [0, 1, 2].map((id) => plane(gray ? 0 : id));
  // For example an adjustment, which has a box but no colors.
  if (!red || !green || !blue) return undefined;
  const alpha = plane(ALPHA);
  const { mask } = record;
  const maskBox = mask && boxOf(mask);
  const hides =
    maskBox &&
    planeOf(
      channels.find((channel) => channel.id === USER_MASK),
      maskBox,
    );
  const { width, height } = boxOf(shown);
  const data = new Uint8ClampedArray(width * height * 4);
  let seen = false;
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const [column, row] = [x + shown.left, y + shown.top];
      const from = (row - record.top) * box.width + column - record.left;
      let share = alpha ? alpha[from] : 255;
      if (mask && maskBox) {
        const inside =
          hides &&
          column >= mask.left &&
          column < mask.right &&
          row >= mask.top &&
          row < mask.bottom;
        const value = inside
          ? hides[(row - mask.top) * maskBox.width + column - mask.left]
          : mask.outside;
        share = Math.round((share * (mask.invert ? 255 - value : value)) / 255);
      }
      if (share === 0) continue;
      seen = true;
      const to = (y * width + x) * 4;
      data[to] = red[from];
      data[to + 1] = green[from];
      data[to + 2] = blue[from];
      data[to + 3] = share;
    }
  }
  return seen ? { data, width, height } : undefined;
}

// The picture of everything together, for files without layers.
function flat(
  reader: Reader,
  { width, height }: { width: number; height: number },
  count: number,
  mode: number,
  transparent: boolean,
): Pixels {
  const colors = mode === GRAY ? 1 : 3;
  if (count < colors) throw new Error(t(DAMAGED));
  const planes = planesOf(reader, width, height, count);
  const alpha = transparent ? planes[colors] : undefined;
  const data = new Uint8ClampedArray(width * height * 4);
  for (let at = 0; at < width * height; at++) {
    const share = alpha ? alpha[at] : 255;
    for (let channel = 0; channel < 3; channel++) {
      const value = planes[colors === 1 ? 0 : channel][at];
      // The colors were mixed with white.
      data[at * 4 + channel] = share > 0 ? 255 - ((255 - value) * 255) / share : 0;
    }
    data[at * 4 + 3] = share;
  }
  return { data, width, height };
}
