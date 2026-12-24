import { listRecords } from "@metap/platform-ui";
import { act } from "../api";
import { smaller } from "../state/importPicture";
import type { Picture, UploadHooks } from "../state/home";
import { pngSize } from "../state/pngSize";
import { t } from "../texts";

const PICTURES = "/api/pod.pictures";
export const MAX_PICTURE_BYTES = 200 * 1024 * 1024;
const MAX_PICTURE_PIXELS = 100_000_000;
const PARTS_AT_ONCE = 3;
// Before a part is sent again.
const PAUSES_MS = [1000, 3000, 9000, 20_000];
const LOOK_AGAIN_MS = 700;
const CHECKED_WITHIN_MS = 5 * 60 * 1000;

/** The pictures with links that work for one hour. Those that do not exist are left out. */
export async function picturesOf(ids: string[]): Promise<Picture[]> {
  if (ids.length === 0) return [];
  const { pictures } = await act<{ pictures: Picture[] }>(`${PICTURES}/actions/links`, { ids });
  return pictures;
}

type Upload = { id: string; partBytes: number; urls: string[] };

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

// Straight to the storage, so without the session. A bad line costs this part and not the file.
async function sendPart(url: string, part: Blob): Promise<void> {
  for (const pause of [...PAUSES_MS, undefined]) {
    const answer = await fetch(url, { method: "PUT", body: part }).catch(() => undefined);
    if (answer?.ok) return;
    // The storage does not want it, now or later.
    if (pause === undefined || (answer && answer.status < 500)) break;
    await wait(pause);
  }
  throw new Error(t("The file could not be uploaded. Try again."));
}

async function sendParts({ partBytes, urls }: Upload, file: Blob, sent: (share: number) => void) {
  let next = 0;
  let done = 0;
  const work = async () => {
    while (next < urls.length) {
      const at = next++;
      // Without a type, as the links are not made for one.
      await sendPart(urls[at], file.slice(at * partBytes, (at + 1) * partBytes));
      done++;
      sent(done / urls.length);
    }
  };
  try {
    await Promise.all(Array.from({ length: PARTS_AT_ONCE }, work));
  } catch (error) {
    // The others stop after the part that they are at.
    next = urls.length;
    throw error;
  }
}

/** Uploads a PNG file and waits until the server has checked it. */
export async function uploadPicture(
  storeId: string,
  file: File,
  { started, progress, drawn = false }: UploadHooks & { drawn?: boolean } = {},
): Promise<Picture> {
  if (file.size > MAX_PICTURE_BYTES) throw new Error(t("The file is larger than 200 MB."));
  const size = await pngSize(file);
  if (!size) throw new Error(t("Choose a PNG file."));
  if (size.width * size.height > MAX_PICTURE_PIXELS) {
    throw new Error(t("A picture may have at most 100 million pixels, such as 10000 × 10000."));
  }
  const name = file.name.replace(/\.png$/i, "").trim() || t("Picture");
  const upload = await act<Upload>(`${PICTURES}/actions/upload`, {
    storeId,
    name,
    bytes: file.size,
    drawn,
  });
  const { id } = upload;
  const tell = (share: number) =>
    progress?.(
      t("Uploading {name}… {percent}%", { name, percent: Math.round(share * 100).toString() }),
    );
  tell(0);
  const show = async () => {
    if (!started) return;
    const small = await smaller(file, size).catch(() => undefined);
    // The browser cannot read it. The server says why, or can.
    if (!small) return;
    const previewUrl = URL.createObjectURL(small);
    started({ id, name, status: "checking", problem: "", ...size, previewUrl, originalUrl: "" });
  };
  await Promise.all([show(), sendParts(upload, file, tell)]);
  progress?.(t("Checking the file…"));
  await act(`${PICTURES}/${id}/actions/uploaded`);

  const until = Date.now() + CHECKED_WITHIN_MS;
  while (Date.now() < until) {
    const [picture] = await picturesOf([id]);
    if (picture?.status === "ready") return picture;
    if (picture?.status === "rejected") {
      throw new Error(t("“{name}” cannot be used: {reason}", { name, reason: picture.problem }));
    }
    await wait(LOOK_AGAIN_MS);
  }
  throw new Error(t("Checking the file takes too long. Look for it in the pictures later."));
}

/** Deletes a picture that no design uses. */
export const deletePicture = (id: string) => act(`${PICTURES}/${id}/actions/remove`);

/** How much room the uploads of all stores of the workspace take. */
export const spaceOfPictures = () =>
  act<{ usedBytes: number; maxBytes: number }>(`${PICTURES}/actions/space`);

/** One page of the pictures that people uploaded, the newest first. */
export async function listPictures(storeId: string, search: string, page: number, size: number) {
  const { data, page: info } = await listRecords("pod.pictures", {
    filters: { storeId, status: "ready", drawn: "false" },
    search,
    sort: "-createdAt",
    limit: size,
    offset: (page - 1) * size,
    withTotal: true,
  });
  const pictures = await picturesOf(data.map((record) => record.id));
  return { pictures, pages: Math.ceil((info?.total ?? 0) / size) };
}
