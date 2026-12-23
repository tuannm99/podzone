import { Alert, Button, Input } from "@metap/ui";
import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { messageOf } from "../state/signals";
import { t } from "../texts";
import { Note, TextButton } from "../ui/controls";
import { useDesk } from "../ui/context";
import { PictureGrid, UploadPicture } from "../ui/Pictures";
import { listPictures } from "./pictures";
import type { StoreHome } from "./StoreHome";

const PER_PAGE = 12;
// Shorter than the links to the pictures work.
const FRESH_MS = 30 * 60 * 1000;

/** The pictures of the store. A click puts one on the shown side. */
export function Library({ home }: { home: StoreHome }) {
  useDesk();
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
  const show = (by: number) => setShown((old) => ({ ...old, page: old.page + by }));
  return (
    <>
      <UploadPicture
        onUploaded={() => void queries.invalidateQueries({ queryKey: ["pictures", storeId] })}
      />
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
                "Upload a PNG of at most 50 MB, a photo (JPEG or WebP), or a Photoshop file (PSD) with its layers.",
              )}
        </Note>
      )}
      {data && <PictureGrid pictures={data.pictures} />}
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
    </>
  );
}
