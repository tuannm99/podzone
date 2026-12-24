import { isImage, placeOf, plainImage, visibleArt } from "../core/document";
import { nameOfPlace } from "../names";
import { areaOf, type Editor } from "../state/editor";
import { t } from "../texts";
import { help } from "../worker/client";
import { MAX_PICTURE_BYTES, uploadPicture } from "./pictures";
import type { StoreHome } from "./StoreHome";

// The server deletes drawn files after a day.
const REUSE_DRAWN_MS = 60 * 60 * 1000;

/** Makes a revision of the design and asks for its images (PZEP-0028). */
export class Generator {
  private readonly editor: Editor;
  private readonly home: StoreHome;
  private readonly drawnFiles = new Map<string, { layers: string; id: string; at: number }>();

  constructor(editor: Editor, home: StoreHome) {
    this.editor = editor;
    this.home = home;
  }

  /** Makes a revision if something changed, and every image that is missing. */
  generate(): Promise<boolean> {
    const { editor, home } = this;
    return editor.run("generate", async () => {
      const refusal = editor.cannotGenerate.peek();
      if (refusal) throw new Error(refusal);
      const views = editor.views.peek().flatMap((item) => (item.chosen ? [item.view.name] : []));
      if (!home.images.revisionId.peek() || editor.outdated.peek()) {
        const work = editor.committed.peek();
        editor.progress.value = t("Saving…");
        if (!(await editor.save())) throw new Error(editor.saveError.peek());
        const drawn = await this.drawSides();
        editor.progress.value = t("Starting the images…");
        await home.images.show(await home.publish(drawn));
        editor.markPublished(work);
      }
      const { matched } = editor.colors.peek();
      const colors = matched.length > 0 ? matched : [editor.colorName.value];
      await home.images.make(colors, views);
      editor.made.value = {
        templateId: editor.committed.peek().templateId,
        views: home.images.views(),
      };
    });
  }

  /** Draws the sides that the server cannot make from one file, and returns the pictures by side. */
  private async drawSides(): Promise<Record<string, string>> {
    const { editor } = this;
    const { document, templateId } = editor.committed.peek();
    const drawn: Record<string, string> = {};
    for (const side of editor.template.peek()?.sides ?? []) {
      const place = placeOf(document, side.name);
      const art = visibleArt(place.layers);
      if (art.length === 0 || plainImage(place, editor.sizeOf)) continue;
      const layers = templateId + JSON.stringify(place.layers);
      const earlier = this.drawnFiles.get(side.name);
      if (earlier?.layers === layers && Date.now() - earlier.at < REUSE_DRAWN_MS) {
        drawn[side.name] = earlier.id;
        continue;
      }
      const name = nameOfPlace(side.name);
      editor.progress.value = t("Drawing the {side}…", { side: name });
      const originals: Record<string, Blob> = {};
      const samples: Record<string, ImageBitmap> = {};
      for (const id of new Set(art.filter(isImage).map((layer) => layer.pictureId))) {
        // A new link, because the one from before may have ended.
        const { workUrl, originalUrl } = await this.home.getPicture(id);
        originals[id] = await download(workUrl || originalUrl);
        await editor.previews.ready(id);
        samples[id] = await createImageBitmap(editor.previews.get(id)!);
      }
      const job = { place, area: areaOf(side), originals, samples };
      const blob = await help("print", job, Object.values(samples));
      if (blob.size > MAX_PICTURE_BYTES) {
        throw new Error(t("The drawing of the {side} is larger than 200 MB.", { side: name }));
      }
      const file = new File([blob], `${name}.png`, { type: "image/png" });
      const { id } = await uploadPicture(this.home.storeId.peek(), file, {
        drawn: true,
        progress: (text) => (editor.progress.value = text),
      });
      this.drawnFiles.set(side.name, { layers, id, at: Date.now() });
      drawn[side.name] = id;
    }
    return drawn;
  }
}

async function download(url: string): Promise<Blob> {
  const answer = await fetch(url).catch(() => undefined);
  if (!answer?.ok) throw new Error(t("A picture could not be loaded. Reload the page."));
  return answer.blob();
}
