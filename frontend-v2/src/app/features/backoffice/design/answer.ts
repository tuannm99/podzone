import { HttpErrorResponse } from '@angular/common/http';
import { firstValueFrom, type Observable } from 'rxjs';

import { httpErrorMessage } from '../../../core/http/http-error';
import type { StoreScope } from '../store-scope';

// The gateway answers these with what went wrong between the servers.
const isAway = (error: unknown) =>
  error instanceof HttpErrorResponse && [0, 502, 503, 504].includes(error.status);

// The answer, or an Error with a message to show. `fallback` is for a service that did not answer.
export async function answerOf<T>(request: Observable<T>, fallback: string): Promise<T> {
  try {
    return await firstValueFrom(request);
  } catch (error) {
    throw new Error(isAway(error) ? fallback : httpErrorMessage(error, fallback), { cause: error });
  }
}

export function scopeParams({ tenantId, storeId }: StoreScope) {
  return { tenant_id: tenantId, store_id: storeId };
}
