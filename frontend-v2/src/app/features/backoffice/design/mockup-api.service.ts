import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import type { Observable } from 'rxjs';

import { environment } from '../../../../environments/environment';
import type { StoreScope } from '../store-scope';
import { answerOf, scopeParams } from './answer';
import type { PrintFile, Revision, Template, TemplateCatalog } from './mockup.types';

const BASE = `${environment.apiBaseUrl}/mockup/v1`;

const send = <T>(request: Observable<T>) =>
  answerOf(request, 'Mockups cannot be reached right now. Try again in a moment.');

// The Mockup service (PZEP-0026): products, and the images of what was put on them.
// Every method throws an Error with a message to show.
@Injectable({ providedIn: 'root' })
export class MockupApiService {
  private readonly http = inject(HttpClient);

  listTemplates(): Promise<TemplateCatalog> {
    return send(this.http.get<TemplateCatalog>(`${BASE}/templates`));
  }

  getTemplate(id: string): Promise<Template> {
    return send(this.http.get<Template>(`${BASE}/templates/${encodeURIComponent(id)}`));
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

  renderRevision(
    scope: StoreScope,
    id: string,
    colors: string[],
    views: string[],
  ): Promise<Revision> {
    return send(
      this.http.post<Revision>(`${BASE}/revisions/${encodeURIComponent(id)}:render`, {
        ...scope,
        colors,
        views,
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
