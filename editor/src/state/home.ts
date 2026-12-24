import type { DesignDocument } from "../core/document";
import type { PhotoLimits } from "../worker/tasks";
import type { Template, TemplateSummary } from "../core/template";

/** A picture of a store or of a guest. Its links end after a while. */
export type Picture = {
  id: string;
  name: string;
  status: "uploading" | "checking" | "ready" | "rejected";
  problem: string;
  width: number;
  height: number;
  /** A small copy that is quick to draw. */
  previewUrl: string;
  originalUrl: string;
  /** Has fewer pixels than the original, but enough for a print. Empty when the original is not larger. */
  workUrl?: string;
};

/** What `upload` tells while it works. */
export type UploadHooks = {
  /** The picture can be shown. It is not in the store yet, so a design with it cannot be saved. */
  started?: (picture: Picture) => void;
  progress?: (text: string) => void;
};

export type Work = { templateId: string; document: DesignDocument };

/** A blank product with links that work until `expiresAt`. */
export type Blank = Template & { minDpi: number; warnDpi: number; expiresAt: string };

export type Opened = Work & {
  title: string;
  /** The colors that the product is sold in. */
  productColors: string[];
  pictures: Picture[];
  /** Whether the images of the last revision show exactly this. */
  published: boolean;
  /** The photos that were made of the last revision. */
  made?: { templateId: string; views: string[] };
};

/** Somebody else saved in between. */
export class ChangedElsewhereError extends Error {}

/**
 * Where the work of the editor comes from and goes to: a product of a store, or the browser of a guest.
 * Every method throws an Error with a message to show.
 */
export interface Home {
  /** Read as a signal. */
  readonly canEdit: boolean;
  open(): Promise<Opened>;
  listBlanks(): Promise<TemplateSummary[]>;
  getBlank(id: string): Promise<Blank>;
  /** Throws a ChangedElsewhereError when somebody else saved in between. */
  save(work: Work): Promise<void>;
  /** After a ChangedElsewhereError: the next save replaces what the other one saved. */
  ignoreOther(): Promise<void>;
  /** What a photo that becomes a PNG may have at most. */
  readonly photo: PhotoLimits;
  upload(file: File, hooks?: UploadHooks): Promise<Picture>;
  getPicture(id: string): Promise<Picture>;
}
