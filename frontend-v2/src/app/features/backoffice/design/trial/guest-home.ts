import { HttpBackend, HttpClient, HttpErrorResponse } from '@angular/common/http';
import { DestroyRef, Injectable, computed, inject, signal } from '@angular/core';

import { environment } from '../../../../../environments/environment';
import { answerOf } from '../answer';
import { emptyDocument } from '../editor/core/document';
import type { EditorHome, Opened, Work } from '../editor/editor-home';
import type { Design, Template, TemplateCatalog } from '../mockup.types';
import { readPicture, smaller } from './picture-file';
import { TrialStorage, type TrialPicture, type TrialWork } from './trial-storage';

const NO_ANSWER = 'The editor cannot be reached right now. Try again in a moment.';

// The session of a visitor without an account and the design that they work on (PZEP-0028). The
// token only opens the templates. Everything else is in this browser.
@Injectable()
export class GuestHome implements EditorHome {
  // Without interceptors: a signed-in user of this browser is not part of the trial.
  private readonly http = new HttpClient(inject(HttpBackend));
  private readonly storage = inject(TrialStorage);

  private readonly trial = signal<TrialWork | undefined>(undefined);
  readonly session = this.trial.asReadonly();
  private readonly now = signal(Date.now());
  // Until the last changes are kept.
  private readonly closed = signal(false);

  readonly secondsLeft = computed(() => {
    const trial = this.trial();
    return trial ? Math.max(0, Math.ceil((trial.endsAt - this.now()) / 1000)) : 0;
  });
  // The time was over when the page was opened. The templates are closed then, and with them the
  // editor.
  readonly late = signal(false);
  readonly ended = computed(() => !!this.trial() && this.secondsLeft() === 0);

  // ---- The session.

  // Goes on with the session that a reload interrupted.
  async resume() {
    let work: TrialWork | undefined;
    try {
      work = await this.storage.work();
    } catch {
      // The browser keeps nothing, so there is nothing to go on with.
    }
    this.show(work);
  }

  async start() {
    let answer: { token: string; lifetimeSeconds: number };
    try {
      answer = await answerOf(
        this.http.post<typeof answer>(`${environment.edgeApiUrl}/design/v1/guest-sessions`, {}),
        NO_ANSWER,
      );
    } catch (error) {
      const cause = error instanceof Error ? error.cause : undefined;
      if (cause instanceof HttpErrorResponse && cause.status === 429) {
        throw new Error('You started the trial several times already. Try again in an hour.', {
          cause: error,
        });
      }
      throw error;
    }
    await this.storage.clear().catch(() => undefined);
    const work: TrialWork = {
      token: answer.token,
      endsAt: Date.now() + answer.lifetimeSeconds * 1000,
      templateId: '',
      productType: '',
      name: '',
      document: emptyDocument,
    };
    this.show(work);
    await this.storage.saveWork(work).catch(() => undefined);
  }

  private show(work: TrialWork | undefined) {
    this.now.set(Date.now());
    const late = !!work && work.endsAt <= Date.now();
    this.late.set(late);
    this.closed.set(late);
    this.trial.set(work);
  }

  // The design can only be looked at from here on.
  close() {
    this.closed.set(true);
  }

  // ---- The product.

  private catalog: Promise<TemplateCatalog> | undefined;

  templates(): Promise<TemplateCatalog> {
    this.catalog ??= this.get<TemplateCatalog>('templates');
    return this.catalog.catch((error: Error) => {
      this.catalog = undefined;
      throw error;
    });
  }

  choose({ id, productType, name }: Template) {
    this.trial.update((work) => work && { ...work, templateId: id, productType, name });
  }

  private get<T>(path: string): Promise<T> {
    const headers = { Authorization: `Bearer ${this.trial()?.token}` };
    return answerOf(
      this.http.get<T>(`${environment.apiBaseUrl}/mockup/v1/${path}`, { headers }),
      NO_ANSWER,
    );
  }

  // ---- The design.

  // Not the work itself: saving must not open the design again.
  readonly request = computed(() =>
    this.late() ? undefined : this.trial()?.productType || undefined,
  );
  readonly title = computed(() => this.trial()?.name ?? '');
  readonly productType = computed(() => this.trial()?.productType ?? '');
  readonly productColors = signal<string[]>([]);
  readonly canEdit = computed(() => !!this.trial() && !this.closed());
  readonly made = signal(undefined);

  readonly pictures = signal<Design[]>([]);
  private readonly addresses: string[] = [];

  async open(): Promise<Opened> {
    const work = this.trial()!;
    const [catalog, stored] = await Promise.all([
      this.templates(),
      this.storage.pictures().catch((): TrialPicture[] => []),
    ]);
    this.pictures.set(await Promise.all(stored.map((picture) => this.designOf(picture))));
    const older = catalog.templates.some((item) => item.id === work.templateId)
      ? undefined
      : await this.getTemplate(work.templateId);
    return {
      catalog,
      older,
      templateId: work.templateId,
      document: work.document,
      designs: this.pictures(),
      published: false,
    };
  }

  reopen() {
    // Nobody else changes it.
  }

  getTemplate(id: string): Promise<Template> {
    return this.get(`templates/${encodeURIComponent(id)}`);
  }

  async save({ templateId, document }: Work) {
    const template = (await this.templates()).templates.find((item) => item.id === templateId);
    const { productType, name } = template ?? this.trial()!;
    const work = { ...this.trial()!, templateId, document, productType, name };
    try {
      await this.storage.saveWork(work);
    } catch (error) {
      throw new Error('This browser does not keep anything. Do not close the page.', {
        cause: error,
      });
    }
  }

  async ignoreOther() {
    // Nobody else changes it.
  }

  async upload(file: File): Promise<Design> {
    const picture = await readPicture(file);
    const design = await this.designOf(picture);
    this.pictures.update((all) => [design, ...all]);
    // The design still works without, and saving it tells that nothing is kept.
    await this.storage.addPicture(picture).catch(() => undefined);
    return design;
  }

  async getDesign(id: string): Promise<Design> {
    const design = this.pictures().find((item) => item.id === id);
    if (!design) throw new Error('This picture no longer exists.');
    return design;
  }

  private async designOf({ id, name, width, height, file }: TrialPicture): Promise<Design> {
    const address = (blob: Blob) => {
      const url = URL.createObjectURL(blob);
      this.addresses.push(url);
      return url;
    };
    return {
      ...{ id, name, width, height, status: 'ready', error: '' },
      imageUrl: address(file),
      previewUrl: address(await smaller(file, width, height)),
    };
  }

  constructor() {
    const timer = setInterval(() => this.now.set(Date.now()), 1000);
    inject(DestroyRef).onDestroy(() => {
      clearInterval(timer);
      this.addresses.forEach((url) => URL.revokeObjectURL(url));
    });
  }
}
