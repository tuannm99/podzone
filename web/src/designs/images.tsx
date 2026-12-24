import { ApiErrorMessage, invokeAction } from "@metap/platform-ui";
import { buttonVariants } from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { Loading } from "../Loading";
import type { Text } from "../texts";
import { useText } from "../useText";

type Image = {
  id: string;
  kind: "mockup" | "print";
  side: string;
  color: string;
  status: "queued" | "done" | "failed";
  url: string;
  downloadUrl: string;
};

const MINUTE = 60 * 1000;

const SIDES: Record<string, Text> = {
  front: "sideFront",
  back: "sideBack",
  left: "sideLeft",
  right: "sideRight",
  around: "sideAround",
  hood: "sideHood",
  "inside-neck": "sideInsideNeck",
  "left-sleeve": "sideLeftSleeve",
  "right-sleeve": "sideRightSleeve",
};

/** The photos and print files of a revision of a design. With a color, the photos of that color. */
export function DesignImages({ revision, color }: { revision: string; color?: string | null }) {
  const text = useText();
  const { data, error } = useQuery({
    queryKey: ["design-images", revision],
    // The links work for an hour.
    staleTime: 30 * MINUTE,
    refetchInterval: ({ state }) =>
      state.data?.images.some((image) => image.status === "queued") ? 3000 : 30 * MINUTE,
    queryFn: () =>
      invokeAction<{ images: Image[] }>("pod.revisions", "images", { id: revision, input: {} }),
  });
  if (error) return <ApiErrorMessage error={error} />;
  if (!data) return <Loading />;

  const same = (image: Image) => !color || image.color.toLowerCase() === color.toLowerCase();
  const photos = data.images.filter((image) => image.kind === "mockup" && same(image));
  const files = data.images.filter((image) => image.kind === "print");
  const waiting = [...photos, ...files].filter((image) => image.status === "queued").length;
  const failed = [...photos, ...files].filter((image) => image.status === "failed").length;
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap gap-2">
        {files
          .filter((file) => file.status === "done")
          .map((file) => {
            const side = SIDES[file.side];
            return (
              <a
                key={file.id}
                href={file.downloadUrl}
                className={buttonVariants({ variant: "outline", size: "sm" })}
              >
                {text("printFile")}: {side ? text(side) : file.side}
              </a>
            );
          })}
      </div>
      {waiting > 0 ? (
        <p role="status" className="text-sm text-muted-foreground">
          {text("imagesWaiting", { number: String(waiting) })}
        </p>
      ) : null}
      {failed > 0 ? (
        <p className="text-sm text-destructive">
          {text("imagesFailed", { number: String(failed) })}
        </p>
      ) : null}
      <ul className="grid grid-cols-2 gap-4 md:grid-cols-3 lg:grid-cols-4">
        {photos
          .filter((photo) => photo.status === "done")
          .map((photo) => (
            <li key={photo.id} className="flex flex-col gap-1 text-xs text-muted-foreground">
              <a href={photo.downloadUrl}>
                <img
                  src={photo.url}
                  alt={photo.color}
                  loading="lazy"
                  className="aspect-square w-full rounded-lg bg-muted object-cover"
                />
              </a>
              {photo.color}
            </li>
          ))}
      </ul>
    </div>
  );
}
