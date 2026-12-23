import { Injectable, inject } from '@angular/core';

import { DesignApiService } from '../design-api.service';
import { MockupApiService } from '../mockup-api.service';
import { MAX_DESIGN_BYTES, words } from '../mockup.types';
import { RevisionService } from '../revision.service';
import { isImage, placeOf, plainImage, visibleArt } from './core/document';
import { printFile } from './core/print';
import { RasterCache } from './core/raster';
import { EditorService, areaOf } from './editor.service';
import { loadImage } from './pictures';
import { StoreHome } from './store-home';

// The server deletes drawn files after a day.
const REUSE_DRAWN_MS = 60 * 60 * 1000;

// Makes a revision of the draft and its images (PZEP-0028).
@Injectable()
export class GenerateService {
  private readonly api = inject(DesignApiService);
  private readonly mockups = inject(MockupApiService);
  private readonly revisions = inject(RevisionService);
  private readonly home = inject(StoreHome);
  private readonly editor = inject(EditorService);

  private readonly drawnFiles = new Map<string, { layers: string; designId: string; at: number }>();

  // Makes a revision if something changed, and starts every image that is missing.
  generate(): Promise<boolean> {
    const { editor } = this;
    return editor.run('generate', async () => {
      const refusal = editor.cannotGenerate();
      if (refusal) throw new Error(refusal);
      const views = editor.views().filter((item) => item.chosen);
      let revision = this.revisions.revision();
      if (!revision || editor.outdated()) {
        const work = editor.committed();
        editor.progress.set('Saving…');
        if (!(await editor.save())) throw new Error(editor.saveError());
        const drawn = await this.drawSides();
        editor.progress.set('Starting the images…');
        revision = await this.home.publish(drawn);
        this.revisions.revision.set(revision);
        editor.markPublished(work);
      }
      const { matched } = editor.colors();
      const colors = matched.length > 0 ? matched : [editor.colorName()];
      const names = views.map((item) => item.view.name);
      this.revisions.revision.set(
        await this.mockups.renderRevision(this.home.scope(), revision.id, colors, names),
      );
    });
  }

  // Draws the sides that the server cannot make from one file, and returns the ids of the files.
  private async drawSides(): Promise<{ side: string; designId: string }[]> {
    const { editor } = this;
    const { document, templateId } = editor.committed();
    const drawn: { side: string; designId: string }[] = [];
    for (const side of editor.template()?.sides ?? []) {
      const place = placeOf(document, side.name);
      const art = visibleArt(place.layers);
      if (art.length === 0 || plainImage(place, editor.sizeOf)) continue;
      const layers = templateId + JSON.stringify(place.layers);
      const earlier = this.drawnFiles.get(side.name);
      if (earlier?.layers === layers && Date.now() - earlier.at < REUSE_DRAWN_MS) {
        drawn.push({ side: side.name, designId: earlier.designId });
        continue;
      }
      editor.progress.set(`Drawing the ${words(side.name)}…`);
      const originals = new Map<string, HTMLImageElement>();
      for (const id of new Set(art.filter(isImage).map((layer) => layer.designId))) {
        // A new address, because the one from before may have expired.
        const { imageUrl } = await this.home.getDesign(id);
        const image = await loadImage(imageUrl);
        await editor.pictures.ready(id);
        await image.decode();
        originals.set(id, image);
      }
      for (const layer of art) if (layer.type === 'text') await editor.fonts.load(layer.text);
      const blob = await printFile(place, areaOf(side), {
        image: (id) => originals.get(id),
        // The wand looks at the same small copy as in the editor.
        sample: editor.pictures.get,
        text: editor.fonts.get,
        cache: new RasterCache(150_000_000, true),
      });
      if (blob.size > MAX_DESIGN_BYTES) {
        throw new Error(`The drawing of the ${words(side.name)} is larger than 50 MB.`);
      }
      editor.progress.set(`Uploading the ${words(side.name)}…`);
      const file = new File([blob], `${side.name}.png`, { type: 'image/png' });
      const { id } = await this.api.upload(this.home.scope(), file, true);
      this.drawnFiles.set(side.name, { layers, designId: id, at: Date.now() });
      drawn.push({ side: side.name, designId: id });
    }
    return drawn;
  }
}
