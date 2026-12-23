import { HttpBackend, HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom, type Observable } from 'rxjs';

import { environment } from '../../../../environments/environment';
import {
  toCollectionParams,
  type CollectionQuery,
} from '../../../shared/services/collection-types';
import type { StoreScope } from '../store-scope';
import { answerOf, scopeParams } from './answer';
import type { Design, DesignPage, Placement } from './mockup.types';

const BASE = `${environment.apiBaseUrl}/design/v1`;

const send = <T>(request: Observable<T>) => answerOf(request, 'The design service did not answer.');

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

  // Sends the file. The answer is still being checked.
  async upload(scope: StoreScope, file: File): Promise<Design> {
    const { design, uploadUrl } = await send(
      this.http.post<{ design: Design; uploadUrl: string }>(`${BASE}/designs`, {
        ...scope,
        name: file.name,
        sizeBytes: file.size,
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

  // Puts designs on a product. The answer is the id of a revision in the Mockup service.
  async createRevision(
    scope: StoreScope,
    revision: { productId: string; templateId: string; placements: Placement[] },
  ): Promise<string> {
    const { revisionId } = await send(
      this.http.post<{ revisionId: string }>(`${BASE}/revisions`, { ...scope, ...revision }),
    );
    return revisionId;
  }
}
