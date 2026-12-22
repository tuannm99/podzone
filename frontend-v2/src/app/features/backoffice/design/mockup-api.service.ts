import { HttpBackend, HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom, type Observable } from 'rxjs';

import { environment } from '../../../../environments/environment';
import { httpErrorMessage } from '../../../core/http/http-error';
import {
  toCollectionParams,
  type CollectionQuery,
} from '../../../shared/services/collection-types';
import type { StoreScope } from '../store-scope';
import type {
  Design,
  DesignPage,
  Placement,
  PrintFile,
  Revision,
  Template,
  TemplateCatalog,
} from './mockup.types';

const BASE = `${environment.apiBaseUrl}/mockup/v1`;

async function send<T>(request: Observable<T>): Promise<T> {
  try {
    return await firstValueFrom(request);
  } catch (error) {
    throw new Error(httpErrorMessage(error, 'The mockup service did not answer.'), {
      cause: error,
    });
  }
}

// The Mockup service (PZEP-0026). Every method throws an Error with a message to show.
@Injectable({ providedIn: 'root' })
export class MockupApiService {
  private readonly http = inject(HttpClient);
  // Without interceptors: the storage must not get the token of the session.
  private readonly storage = new HttpClient(inject(HttpBackend));

  listTemplates(): Promise<TemplateCatalog> {
    return send(this.http.get<TemplateCatalog>(`${BASE}/templates`));
  }

  getTemplate(id: string): Promise<Template> {
    return send(this.http.get<Template>(`${BASE}/templates/${encodeURIComponent(id)}`));
  }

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

  async latestRevision(scope: StoreScope, productId: string): Promise<Revision | undefined> {
    const params = {
      ...scopeParams(scope),
      product_id: productId,
      'collection.page': 1,
      'collection.pageSize': 1,
    };
    const { revisions } = await send(
      this.http.get<{ revisions?: Revision[] }>(`${BASE}/revisions`, { params }),
    );
    return revisions?.[0];
  }

  getRevision(scope: StoreScope, id: string): Promise<Revision> {
    const params = scopeParams(scope);
    return send(this.http.get<Revision>(`${BASE}/revisions/${encodeURIComponent(id)}`, { params }));
  }

  createRevision(
    scope: StoreScope,
    revision: { productId: string; templateId: string; placements: Placement[] },
  ): Promise<Revision> {
    return send(this.http.post<Revision>(`${BASE}/revisions`, { ...scope, ...revision }));
  }

  renderRevision(scope: StoreScope, id: string, colors: string[]): Promise<Revision> {
    return send(
      this.http.post<Revision>(`${BASE}/revisions/${encodeURIComponent(id)}:render`, {
        ...scope,
        colors,
      }),
    );
  }

  async printFiles(scope: StoreScope, revisionId: string): Promise<PrintFile[]> {
    const { files } = await send(
      this.http.get<{ files?: PrintFile[] }>(
        `${BASE}/revisions/${encodeURIComponent(revisionId)}/print-files`,
        { params: scopeParams(scope) },
      ),
    );
    return files ?? [];
  }

  // Asks for a new URL, because the page may be older than the one it has.
  async downloadPrintFile(scope: StoreScope, revisionId: string, side: string): Promise<void> {
    const file = (await this.printFiles(scope, revisionId)).find((item) => item.side === side);
    if (!file) throw new Error('This print file no longer exists.');
    const link = document.createElement('a');
    link.href = file.url;
    link.rel = 'noopener';
    link.click();
  }
}

function scopeParams({ tenantId, storeId }: StoreScope) {
  return { tenant_id: tenantId, store_id: storeId };
}
