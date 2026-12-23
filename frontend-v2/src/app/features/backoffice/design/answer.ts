import { firstValueFrom, type Observable } from 'rxjs';

import { httpErrorMessage } from '../../../core/http/http-error';
import type { StoreScope } from '../store-scope';

// The answer, or an Error with a message to show.
export async function answerOf<T>(request: Observable<T>, fallback: string): Promise<T> {
  try {
    return await firstValueFrom(request);
  } catch (error) {
    throw new Error(httpErrorMessage(error, fallback), { cause: error });
  }
}

export function scopeParams({ tenantId, storeId }: StoreScope) {
  return { tenant_id: tenantId, store_id: storeId };
}
