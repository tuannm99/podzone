import { HttpErrorResponse } from '@angular/common/http';

// The gateway answers `{ message }`, onboarding answers `{ error }`.
type ServerErrorBody = { message?: string; error?: string };

export function httpErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof HttpErrorResponse) {
    const body = error.error as ServerErrorBody | null;
    return (
      (body && typeof body.message === 'string' ? body.message : undefined) ||
      (body && typeof body.error === 'string' ? body.error : undefined) ||
      error.message ||
      fallback
    );
  }
  if (error instanceof Error) {
    return error.message;
  }
  return fallback;
}
