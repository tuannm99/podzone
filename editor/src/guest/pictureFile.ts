import { pngSize } from "../state/pngSize";
import { t } from "../texts";
import type { TrialPicture } from "./storage";

export const MAX_TRIAL_BYTES = 20 * 1024 * 1024;
export const MAX_TRIAL_PIXELS = 25_000_000;
/** Reads the size of a PNG from its first bytes, before the browser unpacks it. */
export async function readPicture(file: File): Promise<TrialPicture> {
  if (file.size > MAX_TRIAL_BYTES) throw new Error(t("The trial takes files of at most 20 MB."));
  const size = await pngSize(file);
  if (!size) throw new Error(t("Choose a PNG file."));
  const { width, height } = size;
  if (width * height > MAX_TRIAL_PIXELS) {
    throw new Error(
      t("The trial takes pictures of at most 25 million pixels, such as 5000 × 5000."),
    );
  }
  return { id: crypto.randomUUID(), name: file.name, width, height, file };
}
