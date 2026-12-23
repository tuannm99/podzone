import { describe, expect, it } from "vitest";
import { readPsd, type PsdGroup, type PsdLayer } from "./psd";

// Writes small Photoshop files.
class Writer {
  readonly bytes: number[] = [];
  text(value: string) {
    this.bytes.push(...Array.from(value, (letter) => letter.charCodeAt(0)));
    return this;
  }
  u8(...values: number[]) {
    this.bytes.push(...values.map((value) => value & 255));
    return this;
  }
  u16(...values: number[]) {
    for (const value of values) this.u8(value >> 8, value);
    return this;
  }
  u32(...values: number[]) {
    for (const value of values) this.u8(value >> 24, value >> 16, value >> 8, value);
    return this;
  }
  part(...values: number[]) {
    return this.u32(values.length).add(values);
  }
  add(values: number[]) {
    for (const value of values) this.bytes.push(value);
    return this;
  }
}

type Item = {
  name: string;
  box?: [top: number, left: number, bottom: number, right: number];
  // The planes: transparency, red, green, blue. The last one may be a mask.
  planes?: number[][];
  packed?: boolean;
  opacity?: number;
  blend?: string;
  clip?: boolean;
  flags?: number;
  section?: number;
  extra?: string;
  mask?: number[];
  // Without the name in Unicode, as some programs write it.
  plainName?: boolean;
};

const packRow = (row: number[]) => row.flatMap((value) => [0, value]);

function layerBytes(items: Item[]): number[] {
  const records = new Writer().u16(items.length);
  const data = new Writer();
  for (const item of items) {
    const box = item.box ?? [0, 0, 0, 0];
    const planes = (item.planes ?? [[], [], [], []]).map((plane) => {
      if (!item.packed || plane.length === 0) return new Writer().u16(0).add(plane).bytes;
      const width = box[3] - box[1];
      const rows = Array.from({ length: plane.length / width }, (_, row) =>
        // Two equal numbers become one, the others stay.
        row === 0 && new Set(plane.slice(0, width)).size === 1
          ? [257 - width, plane[0]]
          : packRow(plane.slice(row * width, (row + 1) * width)),
      );
      return new Writer().u16(1, ...rows.map((row) => row.length)).add(rows.flat()).bytes;
    });
    records.u32(...box).u16(planes.length);
    planes.forEach((plane, index) => {
      records.u16([0xffff, 0, 1, 2, 0xfffe][index]).u32(plane.length);
      data.add(plane);
    });
    records.text("8BIM").text(item.blend ?? "norm");
    records.u8(item.opacity ?? 255, item.clip ? 1 : 0, item.flags ?? 0, 0);
    const name = item.plainName ? [...new TextEncoder().encode(item.name)] : [];
    const extra = new Writer().part(...(item.mask ?? [])).u32(0);
    if (name.length > 0) extra.u8(name.length).add(name);
    else extra.u8(item.name.length).text(item.name);
    const length = name.length || item.name.length;
    extra.add(Array.from({ length: (4 - ((length + 1) % 4)) % 4 }, () => 0));
    const unicode = new Writer().u32(item.name.length);
    unicode.u16(...Array.from(item.name, (letter) => letter.charCodeAt(0)));
    if (!item.plainName) extra.text("8BIMluni").part(...unicode.bytes);
    if (item.section) extra.text("8BIMlsct").part(...new Writer().u32(item.section).bytes);
    if (item.extra) extra.text("8BIM").text(item.extra).part(0, 0);
    records.part(...extra.bytes);
  }
  return [...records.bytes, ...data.bytes];
}

function psd(items: Item[], { depth = 8, mode = 3, version = 1, flat = [] as number[] } = {}) {
  const file = new Writer().text("8BPS").u16(version).u8(0, 0, 0, 0, 0, 0).u16(3);
  file.u32(4, 4).u16(depth, mode).u32(0, 0);
  if (items.length > 0) file.part(...new Writer().part(...layerBytes(items)).bytes);
  else file.u32(0);
  file.u16(0).add(flat);
  return new Uint8Array(file.bytes).buffer;
}

const plain = (value: number, count = 4) => Array.from({ length: count }, () => value);
const dot: Item = {
  name: "Dot",
  box: [1, 1, 3, 3],
  planes: [[255, 0, 128, 255], plain(10), plain(20), plain(30)],
};

describe("Photoshop files", () => {
  it("have layers with their settings", () => {
    const { width, height, layers, notes } = readPsd(
      psd([
        dot,
        {
          ...dot,
          name: "Áo thun",
          packed: true,
          opacity: 128,
          blend: "mul ",
          clip: true,
          flags: 2,
        },
      ]),
    );
    expect([width, height, notes.length]).toEqual([4, 4, 0]);
    const [first, second] = layers as PsdLayer[];
    expect(first).toMatchObject({ name: "Dot", left: 1, top: 1, width: 2, height: 2 });
    expect(Array.from(first.pixels()!.data)).toEqual([
      ...[10, 20, 30, 255],
      ...[0, 0, 0, 0],
      ...[10, 20, 30, 128],
      ...[10, 20, 30, 255],
    ]);
    expect(second).toMatchObject({
      name: "Áo thun",
      opacity: 0.5,
      blend: "multiply",
      clip: true,
      hidden: true,
    });
    expect(second.pixels()!.data).toEqual(first.pixels()!.data);
  });

  it("have names in UTF-8 when another program wrote them", () => {
    const { layers } = readPsd(psd([{ ...dot, name: "Cà phê", plainName: true }]));
    expect(layers[0].name).toBe("Cà phê");
  });

  it("have groups, and layers that a design does not have", () => {
    const { layers, notes } = readPsd(
      psd([
        { name: "</Layer group>", section: 3 },
        { ...dot, extra: "lfx2" },
        { name: "Folder", section: 1, blend: "pass" },
        { name: "Curves", box: [0, 0, 4, 4], extra: "curv" },
      ]),
    );
    const [folder, curves] = layers as [PsdGroup, PsdLayer];
    expect(folder).toMatchObject({ kind: "group", name: "Folder", blend: "normal" });
    expect(folder.layers.map((layer) => layer.name)).toEqual(["Dot"]);
    expect(curves.pixels()).toBeUndefined();
    expect(notes).toHaveLength(2);
  });

  it("keep only what is on the canvas and in the mask", () => {
    const [layer] = readPsd(
      psd([
        {
          ...dot,
          box: [-1, 3, 1, 5],
          planes: [plain(255), [1, 2, 3, 4], plain(0), plain(0), [200]],
          // One pixel at 3, 0, and nothing around it.
          mask: new Writer().u32(0, 3, 1, 4).u8(0, 0, 0, 0).bytes,
        },
      ]),
    ).layers as PsdLayer[];
    expect(layer).toMatchObject({ left: 3, top: 0, width: 1, height: 1 });
    expect(Array.from(layer.pixels()!.data)).toEqual([3, 0, 0, 200]);
  });

  it("are one picture without layers", () => {
    const [layer] = readPsd(psd([], { flat: [...plain(7, 16), ...plain(8, 16), ...plain(9, 16)] }))
      .layers as PsdLayer[];
    expect(layer).toMatchObject({ width: 4, height: 4 });
    expect(Array.from(layer.pixels()!.data.slice(0, 4))).toEqual([7, 8, 9, 255]);
  });

  it("are refused with a reason", () => {
    expect(() => readPsd(new ArrayBuffer(40))).toThrow("not a Photoshop file");
    expect(() => readPsd(psd([dot], { mode: 4 }))).toThrow("CMYK");
    expect(() => readPsd(psd([dot], { depth: 16 }))).toThrow("16 bits");
    expect(() => readPsd(psd([dot], { version: 2 }))).toThrow("PSB");
    expect(() => readPsd(psd([dot]).slice(0, 90))).toThrow("damaged");
  });
});
