import type { Size } from "../core/document";

const SIGNATURE = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];

/** Reads the size of a PNG from its first bytes, before anybody unpacks it. Undefined for another file. */
export async function pngSize(file: Blob): Promise<Size | undefined> {
  const head = new DataView(await file.slice(0, 24).arrayBuffer());
  if (head.byteLength < 24 || SIGNATURE.some((byte, at) => head.getUint8(at) !== byte)) {
    return undefined;
  }
  const [width, height] = [head.getUint32(16), head.getUint32(20)];
  return width > 0 && height > 0 ? { width, height } : undefined;
}
