import { Alert, Button, Input } from "@metap/ui";
import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { messageOf } from "../state/signals";
import { t } from "../texts";
import { Note, TextButton } from "../ui/controls";
import { useDesk } from "../ui/context";
import { PictureGrid, UploadPicture } from "../ui/Pictures";
import type { Picture } from "../state/home";
import { deletePicture, listPictures, spaceOfPictures } from "./pictures";
import type { StoreHome } from "./StoreHome";

const gigabytes = (bytes: number) => (Math.ceil((bytes / 2 ** 30) * 10) / 10).toString();
const PER_PAGE = 12;
// Shorter than the links to the pictures work.
const FRESH_MS = 30 * 60 * 1000;

/** The pictures of the store. A click puts one on the shown side. */
export function Library({ home }: { home: StoreHome }) {
  const { editor } = useDesk();
  const storeId = home.storeId.value;
  const [typed, setTyped] = useState("");
  const [shown, setShown] = useState({ search: "", page: 1 });
  useEffect(() => {
    const timer = setTimeout(
      () => setShown((old) => (old.search === typed ? old : { search: typed, page: 1 })),
      300,
    );
    return () => clearTimeout(timer);
  }, [typed]);
  const queries = useQueryClient();
  const { data, error, refetch } = useQuery({
    queryKey: ["pictures", storeId, shown],
    queryFn: () => listPictures(storeId, shown.search, shown.page, PER_PAGE),
    placeholderData: keepPreviousData,
    staleTime: FRESH_MS,
  });
  const space = useQuery({ queryKey: ["space"], queryFn: spaceOfPictures, staleTime: FRESH_MS });
  const changed = () => {
    void queries.invalidateQueries({ queryKey: ["pictures", storeId] });
    void queries.invalidateQueries({ queryKey: ["space"] });
  };
  const remove = async ({ id, name }: Picture) => {
    if (!window.confirm(t("Delete “{name}” and its file? This cannot be undone.", { name })))
      return;
    const done = await editor.run("upload", async () => {
      // The server only knows the saved design.
      if (!(await editor.save())) throw new Error(editor.saveError.peek());
      await deletePicture(id);
    });
    if (done) changed();
  };
  const show = (by: number) => setShown((old) => ({ ...old, page: old.page + by }));
  return (
    <>
      <UploadPicture onUploaded={changed} />
      <Input
        type="search"
        className="h-9"
        placeholder={t("Search pictures")}
        aria-label={t("Search pictures")}
        value={typed}
        onChange={(event) => setTyped(event.target.value)}
      />
      {error && (
        <>
          <Alert variant="destructive">{messageOf(error)}</Alert>
          <Button variant="outline" size="sm" onClick={() => void refetch()}>
            {t("Try again")}
          </Button>
        </>
      )}
      {!data && !error && <Note>{t("Loading…")}</Note>}
      {data?.pictures.length === 0 && (
        <Note>
          {shown.search
            ? t("No picture has this name.")
            : t(
                "Upload a PNG of at most 200 MB, a photo (JPEG or WebP), or a Photoshop file (PSD) with its layers.",
              )}
        </Note>
      )}
      {data && <PictureGrid pictures={data.pictures} onDelete={remove} />}
      {data && data.pages > 1 && (
        <nav className="flex items-center gap-2" aria-label={t("Pages of pictures")}>
          <TextButton disabled={shown.page <= 1} onClick={() => show(-1)}>
            {t("Previous")}
          </TextButton>
          <span className="text-xs text-muted-foreground">
            {shown.page} / {data.pages}
          </span>
          <TextButton disabled={shown.page >= data.pages} onClick={() => show(1)}>
            {t("Next")}
          </TextButton>
        </nav>
      )}
      {space.data && (
        <Note>
          {space.data.maxBytes > 0
            ? t("Your workspace uses {used} of {most} GB for pictures.", {
                used: gigabytes(space.data.usedBytes),
                most: gigabytes(space.data.maxBytes),
              })
            : t("Your workspace uses {used} GB for pictures.", {
                used: gigabytes(space.data.usedBytes),
              })}
        </Note>
      )}
    </>
  );
}
