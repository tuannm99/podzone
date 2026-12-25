import { apiFetch } from "@metap/platform-ui";
import { useQuery } from "@tanstack/react-query";
import { PHOTO_SIZE, type Uploaded } from "./product";

/**
 * The middle of a picture as a square of the size that all photos have. The browser also turns a photo of
 * a phone upright. A mask of the same photo is cut in the same way, so both still fit.
 */
async function square(file: File, type: "image/jpeg" | "image/png"): Promise<Blob> {
  const picture = await createImageBitmap(file);
  const side = Math.min(picture.width, picture.height);
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = PHOTO_SIZE;
  const context = canvas.getContext("2d")!;
  context.imageSmoothingQuality = "high";
  if (type === "image/jpeg") {
    context.fillStyle = "white";
    context.fillRect(0, 0, PHOTO_SIZE, PHOTO_SIZE);
  }
  const left = (picture.width - side) / 2;
  const top = (picture.height - side) / 2;
  context.drawImage(picture, left, top, side, side, 0, 0, PHOTO_SIZE, PHOTO_SIZE);
  picture.close();
  return new Promise((resolve, reject) =>
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error())), type, 0.93),
  );
}

export async function upload(file: File, kind: "photo" | "mask"): Promise<Uploaded> {
  const body = await square(file, kind === "photo" ? "image/jpeg" : "image/png");
  const { data } = await apiFetch<{ data: Uploaded }>(`/blank-products/files?kind=${kind}`, {
    method: "POST",
    body,
    headers: { "Content-Type": body.type },
  });
  return data;
}

/** Links to files. They work for an hour. */
export function useLinks(files: string[]) {
  return useQuery({
    queryKey: ["blank-product-links", files],
    enabled: files.length > 0,
    staleTime: 30 * 60_000,
    refetchInterval: 45 * 60_000,
    placeholderData: (before) => before,
    queryFn: async () =>
      (
        await apiFetch<{ data: Record<string, string> }>("/blank-products/links", {
          method: "POST",
          body: JSON.stringify({ files }),
        })
      ).data,
  }).data;
}
