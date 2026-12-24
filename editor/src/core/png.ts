// Writes a PNG strip by strip. A canvas for a whole print is larger than some phones allow.

import { paethFast } from "./kernels";

export type Strip = { width: number; height: number; data: Uint8ClampedArray };

const CRC_TABLE = Uint32Array.from({ length: 256 }, (_, index) => {
  let value = index;
  for (let bit = 0; bit < 8; bit++) value = value & 1 ? 0xedb88320 ^ (value >>> 1) : value >>> 1;
  return value;
});

function chunk(kind: string, body: Uint8Array<ArrayBuffer>): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(body.length + 12);
  const view = new DataView(out.buffer);
  view.setUint32(0, body.length);
  for (let index = 0; index < 4; index++) out[4 + index] = kind.charCodeAt(index);
  out.set(body, 8);
  let crc = 0xffffffff;
  for (let index = 4; index < body.length + 8; index++) {
    crc = CRC_TABLE[(crc ^ out[index]) & 0xff] ^ (crc >>> 8);
  }
  view.setUint32(body.length + 8, ~crc >>> 0);
  return out;
}

function numbers(...values: number[]): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(values.length * 4);
  const view = new DataView(out.buffer);
  values.forEach((value, index) => view.setUint32(index * 4, value));
  return out;
}

const BYTES = 4;

// The filter "Paeth" of PNG, which keeps photos small. `above` is the row before.
function filterRow(
  out: Uint8Array,
  at: number,
  row: Uint8ClampedArray,
  above: Uint8ClampedArray | undefined,
) {
  out[at++] = 4;
  for (let index = 0; index < row.length; index++) {
    const left = index >= BYTES ? row[index - BYTES] : 0;
    const up = above ? above[index] : 0;
    const corner = above && index >= BYTES ? above[index - BYTES] : 0;
    const toLeft = Math.abs(up - corner);
    const toUp = Math.abs(left - corner);
    const toCorner = Math.abs(left + up - 2 * corner);
    const guess = toLeft <= toUp && toLeft <= toCorner ? left : toUp <= toCorner ? up : corner;
    out[at++] = row[index] - guess;
  }
}

// The strips are from top to bottom, each drawn when it is needed.
export async function encodePng(
  width: number,
  height: number,
  dpi: number,
  strips: Iterable<Strip>,
): Promise<Blob> {
  const compressor = new CompressionStream("deflate");
  const written = (async () => {
    const writer = compressor.writable.getWriter();
    let above: Uint8ClampedArray | undefined;
    for (const strip of strips) {
      const length = strip.width * BYTES;
      const filtered = new Uint8Array((length + 1) * strip.height);
      if (!paethFast(filtered, strip.data, above, length)) {
        for (let y = 0; y < strip.height; y++) {
          const row = strip.data.subarray(y * length, (y + 1) * length);
          filterRow(filtered, y * (length + 1), row, above);
          above = row;
        }
      }
      above = strip.data.subarray((strip.height - 1) * length);
      await writer.write(filtered);
      // Lets the page answer in between.
      await new Promise((resolve) => setTimeout(resolve));
    }
    await writer.close();
  })();
  const parts: Uint8Array<ArrayBuffer>[] = [
    Uint8Array.of(0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a),
    // 8 bits, red green blue and alpha.
    chunk("IHDR", Uint8Array.of(...numbers(width, height), 8, 6, 0, 0, 0)),
    chunk("sRGB", Uint8Array.of(0)),
    chunk("pHYs", Uint8Array.of(...numbers(...Array(2).fill(Math.round(dpi / 0.0254))), 1)),
  ];
  const reader = compressor.readable.getReader();
  for (let read = await reader.read(); !read.done; read = await reader.read()) {
    parts.push(chunk("IDAT", new Uint8Array(read.value)));
  }
  await written;
  parts.push(chunk("IEND", new Uint8Array()));
  return new Blob(parts, { type: "image/png" });
}
