import { t } from "../texts";
import { help } from "../worker/client";
import type { TrialPicture } from "./storage";

export const MAX_TRIAL_BYTES = 20 * 1024 * 1024;
export const MAX_TRIAL_PIXELS = 25_000_000;
// Like the previews of the server.
const PREVIEW_PX = 2000;

const SIGNATURE = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];

/** Reads the size of a PNG from its first bytes, before the browser unpacks it. */
export async function readPicture(file: File): Promise<TrialPicture> {
  if (file.size > MAX_TRIAL_BYTES) throw new Error(t("The trial takes files of at most 20 MB."));
  const head = new DataView(await file.slice(0, 24).arrayBuffer());
  if (head.byteLength < 24 || SIGNATURE.some((byte, at) => head.getUint8(at) !== byte)) {
    throw new Error(t("Choose a PNG file."));
  }
  const [width, height] = [head.getUint32(16), head.getUint32(20)];
  if (width === 0 || height === 0) throw new Error(t("Choose a PNG file."));
  if (width * height > MAX_TRIAL_PIXELS) {
    throw new Error(
      t("The trial takes pictures of at most 25 million pixels, such as 5000 × 5000."),
    );
  }
  return { id: crypto.randomUUID(), name: file.name, width, height, file };
}

/** A copy that is quick to draw. */
export const smaller = (file: Blob, width: number, height: number): Promise<Blob> =>
  Math.max(width, height) <= PREVIEW_PX
    ? Promise.resolve(file)
    : help("smaller", { file, side: PREVIEW_PX });
