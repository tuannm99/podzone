import { ApiError, apiFetch } from "@metap/platform-ui";
import type { TemplateSummary } from "./core/template";
import type { Blank } from "./state/home";

/** What a call answers is always in `data`. */
export const get = async <T>(path: string) => (await apiFetch<{ data: T }>(path)).data;

export async function act<T>(path: string, input: object = {}): Promise<T> {
  const body = JSON.stringify({ input });
  return (await apiFetch<{ data: T }>(path, { method: "POST", body })).data;
}

export const isConflict = (error: unknown) =>
  error instanceof ApiError && error.code === "version_conflict";

/** The blank products. Everybody can see them. */
export const listBlanks = () => get<TemplateSummary[]>("/public/product-templates");
export const getBlank = (id: string) =>
  get<Blank>(`/public/product-templates/${encodeURIComponent(id)}`);
