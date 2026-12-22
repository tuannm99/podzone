import { type Signal, computed, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';

/** Reads `#token=…` of a mailed link. Follows a second link opened in the same tab. */
export function injectLinkParams(): Signal<URLSearchParams> {
  const fragment = toSignal(inject(ActivatedRoute).fragment);
  return computed(() => new URLSearchParams(fragment() ?? ''));
}
