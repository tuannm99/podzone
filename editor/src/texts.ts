import { signal } from "@preact/signals-react";
import { vi } from "./vi";

/**
 * A text of the editor. English texts are their own keys, so `vi.ts` only has the Vietnamese ones, and
 * the compiler finds those that are missing.
 */
export type Text = keyof typeof vi;

/** What reads it is drawn again when it changes. So does everything that uses `t`. */
export const vietnamese = signal(false);

export function setLanguage(language: string) {
  vietnamese.value = language.startsWith("vi");
}

export function t(text: Text, values: Record<string, string | number> = {}): string {
  const found: string = vietnamese.value ? vi[text] : text;
  return found.replace(/\{(\w+)\}/g, (_, name: string) => String(values[name] ?? ""));
}
