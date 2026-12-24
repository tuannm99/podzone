import { computed, signal } from "@preact/signals-react";
import { getBlank, listBlanks } from "../api";
import { emptyDocument } from "../core/document";
import type { TemplateSummary } from "../core/template";
import type { Home, Opened, Picture, Work } from "../state/home";
import { t } from "../texts";
import { smaller } from "../state/importPicture";
import { readPicture } from "./pictureFile";
import { trialStorage, type TrialPicture, type TrialStorage, type TrialWork } from "./storage";

export const SESSION_MS = 30 * 60 * 1000;

/** The session of somebody without an account and what they design (PZEP-0028), all in this browser. */
export class GuestHome implements Home {
  private readonly storage: TrialStorage;
  private readonly trial = signal<TrialWork | undefined>(undefined);
  private readonly now = signal(Date.now());
  // Until the last changes are kept.
  private readonly closed = signal(false);

  constructor(storage: TrialStorage = trialStorage) {
    this.storage = storage;
  }

  /** Changes with every save. `chosen` does not. */
  readonly session = computed(() => this.trial.value);
  readonly chosen = computed(() => this.trial.value?.templateId ?? "");
  readonly endsAt = computed(() => this.trial.value?.endsAt ?? 0);
  readonly secondsLeft = computed(() =>
    Math.max(0, Math.ceil((this.endsAt.value - this.now.value) / 1000)),
  );
  /** The time was over when the page was opened. */
  readonly late = signal(false);
  readonly ended = computed(() => !!this.trial.value && this.secondsLeft.value === 0);

  get canEdit() {
    return !!this.trial.value && !this.closed.value;
  }

  // ---- The session.

  /** Goes on with the session that a reload interrupted. */
  async resume() {
    // Without anything when the browser keeps nothing.
    this.show(await this.storage.work().catch(() => undefined));
  }

  async start() {
    await this.storage.clear().catch(() => undefined);
    const work: TrialWork = {
      endsAt: Date.now() + SESSION_MS,
      templateId: "",
      productType: "",
      name: "",
      document: emptyDocument,
    };
    this.pictures.value = [];
    this.show(work);
    await this.storage.saveWork(work).catch(() => undefined);
  }

  private show(work: TrialWork | undefined) {
    this.now.value = Date.now();
    const late = !!work && work.endsAt <= Date.now();
    this.late.value = late;
    this.closed.value = late;
    this.trial.value = work;
  }

  /** The design can only be looked at from here on. */
  close() {
    this.closed.value = true;
  }

  /** Counts the time. Returns what stops it. */
  tick(): () => void {
    const timer = setInterval(() => (this.now.value = Date.now()), 1000);
    return () => clearInterval(timer);
  }

  choose({ id, productType, name }: TemplateSummary) {
    const work = this.trial.peek();
    if (work) this.trial.value = { ...work, templateId: id, productType, name };
  }

  // ---- The design.

  readonly pictures = signal<Picture[]>([]);
  readonly listBlanks = listBlanks;
  readonly getBlank = getBlank;

  async open(): Promise<Opened> {
    const { templateId, document, name } = this.trial.peek()!;
    const stored = await this.storage.pictures().catch((): TrialPicture[] => []);
    this.pictures.value = await Promise.all(stored.map(pictureOf));
    return {
      templateId,
      document,
      title: name,
      productColors: [],
      pictures: this.pictures.peek(),
      published: false,
    };
  }

  async save({ templateId, document }: Work) {
    const blank = (await listBlanks()).find((item) => item.id === templateId);
    const old = this.trial.peek()!;
    const { productType, name } = blank ?? old;
    const work = { ...old, templateId, document, productType, name };
    this.trial.value = work;
    try {
      await this.storage.saveWork(work);
    } catch (error) {
      throw new Error(t("This browser does not keep anything. Do not close the page."), {
        cause: error,
      });
    }
  }

  async ignoreOther() {
    // Nobody else changes it.
  }

  // It has to fit into the trial.
  readonly photo = { side: 4500, bytes: 19 * 1024 * 1024 };

  async upload(file: File): Promise<Picture> {
    const stored = await readPicture(file);
    const picture = await pictureOf(stored);
    this.pictures.value = [picture, ...this.pictures.peek()];
    // The design still works without, and saving it tells that nothing is kept.
    await this.storage.addPicture(stored).catch(() => undefined);
    return picture;
  }

  async getPicture(id: string): Promise<Picture> {
    const picture = this.pictures.peek().find((item) => item.id === id);
    if (!picture) throw new Error(t("This picture no longer exists."));
    return picture;
  }
}

// The links work until the page is closed.
async function pictureOf({ id, name, width, height, file }: TrialPicture): Promise<Picture> {
  return {
    id,
    name,
    width,
    height,
    status: "ready",
    problem: "",
    originalUrl: URL.createObjectURL(file),
    previewUrl: URL.createObjectURL(await smaller(file, { width, height })),
  };
}
