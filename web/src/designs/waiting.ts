/** Which designs wait for somebody to approve them. */

export type Made = {
  id: string;
  createdAt: string;
  data: { title: string; productId: string };
};

/**
 * The last revision of each product, when no newer one is approved. An older one was given up when the design was
 * made again. The newest comes first.
 */
export function waitingRevisions<T extends Made>(made: T[], approved: Made[]): T[] {
  const latest = new Map<string, string>();
  for (const { createdAt, data } of approved) latest.set(data.productId, createdAt);
  const seen = new Set<string>();
  const newest = [...made].sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt));
  return newest.filter(({ createdAt, data }) => {
    if (seen.has(data.productId)) return false;
    seen.add(data.productId);
    const inUse = latest.get(data.productId);
    return inUse === undefined || Date.parse(inUse) < Date.parse(createdAt);
  });
}
