import { listRecords } from "@metap/platform-ui";
import { act } from "../api";
import type { Picture } from "../state/home";
import { t } from "../texts";

const PICTURES = "/api/pod.pictures";
export const MAX_PICTURE_BYTES = 50 * 1024 * 1024;
const LOOK_AGAIN_MS = 700;
const CHECKED_WITHIN_MS = 3 * 60 * 1000;

/** The pictures with links that work for one hour. Those that do not exist are left out. */
export async function picturesOf(ids: string[]): Promise<Picture[]> {
  if (ids.length === 0) return [];
  const { pictures } = await act<{ pictures: Picture[] }>(`${PICTURES}/actions/links`, { ids });
  return pictures;
}

/** Uploads a PNG file and waits until the server has checked it. */
export async function uploadPicture(storeId: string, file: File, drawn = false): Promise<Picture> {
  if (file.size > MAX_PICTURE_BYTES) throw new Error(t("The file is larger than 50 MB."));
  const name = file.name.replace(/\.png$/i, "").trim() || t("Picture");
  const { id, url } = await act<{ id: string; url: string }>(`${PICTURES}/actions/upload`, {
    storeId,
    name,
    bytes: file.size,
    drawn,
  });
  // Straight to the storage, so without the session.
  const answer = await fetch(url, {
    method: "PUT",
    body: file,
    headers: { "Content-Type": "image/png" },
  }).catch(() => undefined);
  if (!answer?.ok) throw new Error(t("The file could not be uploaded. Try again."));
  await act(`${PICTURES}/${id}/actions/uploaded`);

  const until = Date.now() + CHECKED_WITHIN_MS;
  while (Date.now() < until) {
    const [picture] = await picturesOf([id]);
    if (picture?.status === "ready") return picture;
    if (picture?.status === "rejected") {
      throw new Error(t("“{name}” cannot be used: {reason}", { name, reason: picture.problem }));
    }
    await new Promise((resolve) => setTimeout(resolve, LOOK_AGAIN_MS));
  }
  throw new Error(t("Checking the file takes too long. Look for it in the pictures later."));
}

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
