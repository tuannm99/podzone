import { useAuth } from "@metap/platform-ui";
import { Button, Spinner } from "@metap/ui";
import { useSignals } from "@preact/signals-react/runtime";
import { ArrowLeft } from "lucide-react";
import { useEffect, useState } from "react";
import { useParams } from "react-router-dom";
import { t } from "../texts";
import { makeDesk } from "../ui/context";
import { DesignEditor, leaveEditor, usePanel } from "../ui/DesignEditor";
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
  useEffect(() => {
    if (status === "anonymous") window.location.replace(toLogin());
  }, [status]);
  if (status !== "authenticated") return <Spinner />;
  return <ProductEditor key={id} id={id} />;
}

function ProductEditor({ id }: { id: string }) {
  useSignals();
  const [{ home, desk, generator }] = useState(() => {
    const home = new StoreHome(id);
    const desk = makeDesk(home);
    return { home, desk, generator: new Generator(desk.editor, home) };
  });
  const [panel, setPanel] = usePanel();
  useEffect(() => home.images.watch(), [home]);

  const { editor } = desk;
  // A page of the app in `web/`.
  const product = `/records/pod.products/${encodeURIComponent(id)}`;
  return (
    <DesignEditor
      desk={desk}
      makesPhotos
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
