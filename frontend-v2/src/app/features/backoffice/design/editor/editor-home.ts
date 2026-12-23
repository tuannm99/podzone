import type { Signal } from '@angular/core';

import type { Design, Template, TemplateCatalog } from '../mockup.types';
import type { DesignDocument } from './core/document';

export type Work = { templateId: string; document: DesignDocument };

// What the editor begins with. Without a template it chooses the one of the product type.
export type Opened = {
  catalog: TemplateCatalog;
  // The template of the work when it is not in the catalog, usually an older version.
  older?: Template;
  templateId?: string;
  document: DesignDocument;
  designs: Design[];
  // Whether the images of the last revision show exactly this.
  published: boolean;
};

export class DraftChangedError extends Error {}

// Where the work of the editor comes from and goes to: a product of a store, or the browser of a
// visitor. Every method throws an Error with a message to show.
export abstract class EditorHome {
  // Changes when other work is opened. Undefined while it is not known yet.
  abstract readonly request: Signal<unknown>;
  abstract open(): Promise<Opened>;
  // Opens again what somebody else saved.
  abstract reopen(): void;

  abstract readonly title: Signal<string>;
  abstract readonly productType: Signal<string>;
  // The colors that the product is sold in.
  abstract readonly productColors: Signal<string[]>;
  abstract readonly canEdit: Signal<boolean>;
  // The photos that were made of the last revision.
  abstract readonly made: Signal<{ templateId: string; views: string[] } | undefined>;

  // Photos have addresses that stop to work, so they are asked for again.
  abstract getTemplate(id: string): Promise<Template>;
  // Throws a DraftChangedError when somebody else saved in between.
  abstract save(work: Work): Promise<void>;
  // After a DraftChangedError: the next save replaces what the other one saved.
  abstract ignoreOther(): Promise<void>;
  abstract upload(file: File): Promise<Design>;
  abstract getDesign(id: string): Promise<Design>;
}
