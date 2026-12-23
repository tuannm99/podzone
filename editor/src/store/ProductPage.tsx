import { useAuth } from "@metap/platform-ui";
import { Button, Spinner, buttonVariants } from "@metap/ui";
import { useSignals } from "@preact/signals-react/runtime";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import { useEffect, useState } from "react";
import { useParams } from "react-router-dom";
import { t } from "../texts";
import { makeDesk } from "../ui/context";
import { DesignEditor, Notice, leaveEditor, usePanel } from "../ui/DesignEditor";
import { Generator } from "./generate";
import { ImagesDrawer } from "./ImagesDrawer";
import { Library } from "./Library";
import { StoreHome } from "./StoreHome";

/** The app in `web/` signs people in, and comes back to this page. */
export const toLogin = () =>
  `/login?next=${encodeURIComponent(window.location.pathname + window.location.search)}`;

/** The editor for a product of a store. */
export function ProductPage() {
  const { id = "" } = useParams();
  const { status } = useAuth();
  // A session that ends later must not take the work away that is not saved yet.
  const [entered, setEntered] = useState(false);
  if (status === "authenticated" && !entered) setEntered(true);
  useEffect(() => {
    if (status === "anonymous" && !entered) window.location.replace(toLogin());
  }, [status, entered]);
  if (!entered) return <Spinner />;
  return <ProductEditor key={id} id={id} signedOut={status === "anonymous"} />;
}

function ProductEditor({ id, signedOut }: { id: string; signedOut: boolean }) {
  useSignals();
  const [{ home, desk, generator }] = useState(() => {
    const home = new StoreHome(id);
    const desk = makeDesk(home);
    return { home, desk, generator: new Generator(desk.editor, home) };
  });
  const [panel, setPanel] = usePanel();
  useEffect(() => home.images.watch(), [home]);

  const { editor } = desk;
  // Something was saved, or nothing has to be: look whether the session is back.
  const queryClient = useQueryClient();
  const saved = editor.saveState.value === "saved";
  useEffect(() => {
    if (signedOut && saved) void queryClient.refetchQueries({ queryKey: ["currentUser"] });
  }, [signedOut, saved, queryClient]);
  // A page of the app in `web/`.
  const product = `/records/pod.products/${encodeURIComponent(id)}?tab=design`;
  return (
    <DesignEditor
      desk={desk}
      makesPhotos
      notices={
        signedOut && (
          <Notice role="alert">
            {t("You are signed out. Sign in in a new window, then go on here.")}
            <a
              className={buttonVariants({ variant: "outline", size: "sm" })}
              href="/login"
              target="_blank"
              rel="noreferrer"
            >
              {t("Sign in")}
            </a>
          </Notice>
        )
      }
      panel={panel}
      onPanel={setPanel}
      back={
        <a
          className="grid h-9 w-9 flex-none place-items-center rounded-md hover:bg-accent focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
          href={product}
          aria-label={t("Back to the product")}
          title={t("Back to the product")}
          onClick={(event) => {
            event.preventDefault();
            void leaveEditor(editor).then((left) => {
              if (left) window.location.assign(product);
            });
          }}
        >
          <ArrowLeft className="h-5 w-5" aria-hidden />
        </a>
      }
      actions={
        editor.canEdit.value && (
          <Button
            size="sm"
            loading={editor.busy.value === "generate"}
            disabled={!!editor.busy.value || !!editor.cannotGenerate.value}
            onClick={async () => {
              if (await generator.generate()) setPanel("drawer");
            }}
          >
            {t("Generate")}
          </Button>
        )
      }
      pictures={<Library home={home} />}
      drawer={{ title: t("Images"), content: <ImagesDrawer images={home.images} /> }}
    />
  );
}
