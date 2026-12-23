// Unsigned token carrying only the claims the app reads client-side.
export function fakeJwt(claims: Record<string, unknown>): string {
  return `header.${btoa(JSON.stringify(claims))}.signature`;
}
