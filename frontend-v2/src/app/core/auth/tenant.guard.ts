import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { ToasterService } from '../../shared/services/toaster.service';
import { TokenStorageService } from '../storage/token-storage.service';
import { AuthService } from './auth.service';

// Makes the session's active tenant match the `:tenantId` in the URL before
// any tenant-scoped page opens (PZEP-0021). Backoffice takes the tenant from
// the token, so without this a pasted link can act on the previous workspace.
// This is about correctness, not security: the backend enforces membership.
export const tenantGuard: CanActivateFn = async (route) => {
  const auth = inject(AuthService);
  const router = inject(Router);
  const toaster = inject(ToasterService);
  const tokenStorage = inject(TokenStorageService);

  // Angular starts every guard of a route at once, so authGuard may not have
  // stopped a signed-out visitor yet.
  if (!auth.isAuthenticated()) return router.parseUrl('/login');

  const result = await auth.ensureActiveTenant(route.paramMap.get('tenantId') ?? '');
  if (result.success) return true;

  // The interceptor clears the session when it can no longer be refreshed.
  if (!tokenStorage.getToken()) return router.parseUrl('/login');

  toaster.error(result.message);
  return router.parseUrl('/');
};
