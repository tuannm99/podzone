// Same rule as the auth service: at least 8 characters, at most 72 bytes.
export function passwordProblem(password: string): string {
  if ([...password].length < 8) return 'Use at least 8 characters';
  if (new TextEncoder().encode(password).length > 72) return 'This password is too long';
  return '';
}
