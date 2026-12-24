import { Alert, Badge, Button, Spinner, buttonVariants } from "@metap/ui";
import { useState } from "react";
import { capital, nameOfColor, nameOfPlace, nameOfView } from "../names";
import { t } from "../texts";
import { useDesk } from "../ui/context";
import { Note } from "../ui/controls";
import type { MadeImage, RevisionImages } from "./RevisionImages";

const waiting = (image: MadeImage) => (image.status === "failed" ? t("Failed") : t("Waiting"));

type Need = RevisionImages["answer"]["value"]["needs"][number];

function nameOfNeed({ code, detail }: Need): string {
  switch (code) {
    case "colors":
      return t("The product template does not have the color {colors}.", { colors: detail });
    case "print":
      return t("The print file is missing: {side}.", { side: nameOfPlace(detail) });
    case "mockup":
      return t("Photos are missing in {colors}.", { colors: detail });
  }
}

/** The photos and print files of the last revision, and its approval. */
export function ImagesDrawer({ images: made }: { images: RevisionImages }) {
  const { editor } = useDesk();
  const [asking, setAsking] = useState(false);
  const { images, needs } = made.answer.value;
  // The same photo in every color, then the next one, in the order of the blank product.
  const views = editor.views.value.map(({ view }) => view.name);
  const mockups = images
    .filter((image) => image.kind === "mockup")
    .sort(
      (a, b) => views.indexOf(a.view) - views.indexOf(b.view) || a.color.localeCompare(b.color),
    );
  const prints = images.filter((image) => image.kind === "print");
  const queued = images.filter((image) => image.status === "queued").length;
  const approved = !!made.revisionId.value && made.revisionId.value === made.approvedId.value;
  const outdated = editor.outdated.value;
  const { missing } = editor.colors.value;

  if (images.length === 0) {
    return (
      <Note>
        {t(
          "Generate makes the chosen photos in every color of the product, and one print file for each side.",
        )}
      </Note>
    );
  }
  return (
    <div className="flex flex-col gap-4">
      {missing.length > 0 && (
        <Alert variant="destructive">
          {t(
            "{product} has no photo in {colors}. Change the color of these variants or archive them before you approve.",
            { product: editor.template.value?.name ?? "", colors: missing.join(", ") },
          )}
        </Alert>
      )}
      {outdated && <Note>{t("These images do not show your last changes. Generate again.")}</Note>}
      {queued > 0 && (
        <p className="flex items-center gap-2 text-sm" role="status">
          <Spinner size="sm" label="" />
          {t("Making images: {done} of {all} are ready…", {
            done: images.length - queued,
            all: images.length,
          })}
        </p>
      )}
      <Approval
        made={made}
        approved={approved}
        blocked={outdated || queued > 0 || needs.length > 0}
        asking={asking}
        onAsk={setAsking}
      />
      {queued === 0 &&
        !approved &&
        [...new Set(needs.map(nameOfNeed))].map((need) => <Note key={need}>{need}</Note>)}
      <ul className="grid grid-cols-2 gap-3">
        {mockups.map((image) => {
          const label = `${nameOfColor(image.color)}, ${nameOfView(image.view)}`;
          return (
            <li key={image.id} className="flex flex-col gap-1 text-xs">
              {image.status === "done" ? (
                <a href={image.downloadUrl} title={t("Download")}>
                  <img
                    className="aspect-square w-full rounded-lg bg-muted object-cover"
                    src={image.url}
                    alt={label}
                    loading="lazy"
                  />
                </a>
              ) : (
                <span className="flex aspect-square w-full flex-col items-center justify-center gap-2 rounded-lg bg-muted p-2 text-center text-muted-foreground">
                  {waiting(image)}
                  {image.problem && <span className="text-destructive">{image.problem}</span>}
                </span>
              )}
              {capital(label)}
            </li>
          );
        })}
      </ul>
      <div className="flex flex-wrap gap-2">
        {prints.map((image) => {
          const label = t("Print file: {side}", { side: nameOfPlace(image.side) });
          return image.status === "done" ? (
            <a
              key={image.id}
              className={buttonVariants({ variant: "outline", size: "sm" })}
              href={image.downloadUrl}
            >
              {label}
            </a>
          ) : (
            <Note key={image.id}>
              {label} – {waiting(image)} {image.problem}
            </Note>
          );
        })}
      </div>
    </div>
  );
}

function Approval({
  made,
  approved,
  blocked,
  asking,
  onAsk,
}: {
  made: RevisionImages;
  approved: boolean;
  blocked: boolean;
  asking: boolean;
  onAsk: (asking: boolean) => void;
}) {
  const { editor } = useDesk();
  if (approved) {
    return (
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant="success">{t("Approved")}</Badge>
        <Note>{t("New orders print this design.")}</Note>
      </div>
    );
  }
  return (
    <div className="flex flex-col items-start gap-2">
      <Note>
        {made.approvedId.value
          ? t("New orders still print the design that was approved before.")
          : t("No design is approved yet, so new orders of this product have no print file.")}
      </Note>
      {made.failure.value && <Alert variant="destructive">{made.failure.value}</Alert>}
      {editor.canEdit.value &&
        (asking ? (
          <div className="flex flex-wrap items-center gap-2 text-sm" role="alert">
            {t("New orders will print this design. Is everything right?")}
            <Button
              size="sm"
              loading={made.approving.value}
              onClick={async () => {
                if (await made.approve()) onAsk(false);
              }}
            >
              {t("Yes, approve")}
            </Button>
            <Button size="sm" variant="outline" onClick={() => onAsk(false)}>
              {t("Not yet")}
            </Button>
          </div>
        ) : (
          <Button size="sm" disabled={blocked} onClick={() => onAsk(true)}>
            {t("Approve")}
          </Button>
        ))}
    </div>
  );
}
