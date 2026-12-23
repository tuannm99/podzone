import { HttpBackend, HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom, type Observable } from 'rxjs';

import { environment } from '../../../../environments/environment';
import {
  toCollectionParams,
  type CollectionQuery,
} from '../../../shared/services/collection-types';
import type { StoreScope } from '../store-scope';
import { answerOf, scopeParams } from './answer';
import { DraftChangedError } from './editor/editor-home';
import type { Design, DesignPage, Draft } from './mockup.types';

const CHECK_MS = 700;

const BASE = `${environment.apiBaseUrl}/design/v1`;

const send = <T>(request: Observable<T>) =>
  answerOf(request, 'Designs cannot be reached right now. Try again in a moment.');

// The Design service (ADR-0010). Every method throws an Error with a message to show.
@Injectable({ providedIn: 'root' })
export class DesignApiService {
  private readonly http = inject(HttpClient);
  // Without interceptors: the storage must not get the token of the session.
  private readonly storage = new HttpClient(inject(HttpBackend));

  listDesigns(scope: StoreScope, query: CollectionQuery): Promise<DesignPage> {
    const params = { ...scopeParams(scope), ...toCollectionParams(query) };
    return send(this.http.get<DesignPage>(`${BASE}/designs`, { params }));
  }

  getDesign(scope: StoreScope, id: string): Promise<Design> {
    const params = scopeParams(scope);
    return send(this.http.get<Design>(`${BASE}/designs/${encodeURIComponent(id)}`, { params }));
  }

  // Sends the file and waits for its check. `drawn` files are only for publishing a draft.
  async upload(scope: StoreScope, file: File, drawn = false): Promise<Design> {
    let design = await this.send(scope, file, drawn);
    while (design.status === 'uploading' || design.status === 'checking') {
      await new Promise((resolve) => setTimeout(resolve, CHECK_MS));
      design = await this.getDesign(scope, design.id);
    }
    if (design.status === 'rejected') throw new Error(`${design.name}: ${design.error}`);
    return design;
  }

  private async send(scope: StoreScope, file: File, drawn: boolean): Promise<Design> {
    const { design, uploadUrl } = await send(
      this.http.post<{ design: Design; uploadUrl: string }>(`${BASE}/designs`, {
        ...scope,
        name: file.name,
        sizeBytes: file.size,
        drawn,
      }),
    );
    try {
      const headers = { 'Content-Type': 'image/png' };
      await firstValueFrom(
        this.storage.put(uploadUrl, file, { headers, responseType: 'text' as const }),
      );
    } catch (error) {
      throw new Error('The file could not be uploaded. Try again.', { cause: error });
    }
    return send(
      this.http.post<Design>(`${BASE}/designs/${encodeURIComponent(design.id)}:complete`, scope),
    );
  }

  getDraft(scope: StoreScope, productId: string): Promise<Draft> {
    const params = scopeParams(scope);
    return send(this.http.get<Draft>(draftUrl(productId), { params }));
  }

  // The answer is the new number. It throws a DraftChangedError when somebody else changed it.
  async saveDraft(
    scope: StoreScope,
    productId: string,
    draft: Pick<Draft, 'templateId' | 'document' | 'number'>,
  ): Promise<number> {
    const { number } = await sendDraft(
      this.http.put<{ number: string | number }>(draftUrl(productId), { ...scope, ...draft }),
    );
    return Number(number);
  }

  // The answer is the id of a revision in the Mockup service.
  async publishDraft(
    scope: StoreScope,
    productId: string,
    draft: { number: number; drawn: { side: string; designId: string }[] },
  ): Promise<string> {
    const { revisionId } = await sendDraft(
      this.http.post<{ revisionId: string }>(`${draftUrl(productId)}:publish`, {
        ...scope,
        ...draft,
      }),
    );
    return revisionId;
  }
}

const draftUrl = (productId: string) => `${BASE}/drafts/${encodeURIComponent(productId)}`;

async function sendDraft<T>(request: Observable<T>): Promise<T> {
  try {
    return await send(request);
  } catch (error) {
    const cause = error instanceof Error ? error.cause : undefined;
    if (cause instanceof HttpErrorResponse && cause.status === 409) {
      throw new DraftChangedError((error as Error).message, { cause });
    }
    throw error;
  }
}
