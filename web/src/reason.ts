import { ApiError } from "@metap/platform-ui";

/** Why the server refused something, with the fields that were wrong. */
export function reasonOf(failure: unknown): string | undefined {
  if (failure instanceof ApiError && failure.fieldErrors) {
    const reasons = Object.values(failure.fieldErrors).flat();
    if (reasons.length > 0) return reasons.join(", ");
  }
  return failure instanceof Error ? failure.message : undefined;
}
