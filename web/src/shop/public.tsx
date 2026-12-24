import { ApiError, ApiErrorMessage, apiFetch } from "@metap/platform-ui";
import { EmptyState } from "@metap/ui";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useEffect, type ReactNode } from "react";

/** What the pages for people without an account share. */

const FRESH = 60_000;

export function usePublic<T>(path: string) {
  return useQuery({
    queryKey: ["public", path],
    queryFn: async () => (await apiFetch<{ data: T }>(`/public${path}`)).data,
    staleTime: FRESH,
    placeholderData: keepPreviousData,
  });
}

/** Counts a look at a product, once for each visit. */
export function useView(path: string, seen: boolean) {
  useEffect(() => {
    if (!seen) return;
    try {
      if (sessionStorage.getItem(`viewed:${path}`)) return;
      sessionStorage.setItem(`viewed:${path}`, "1");
    } catch {
      // A browser without storage counts each look.
    }
    // A view that is lost is no problem of the buyer.
    fetch(`/public${path}/views`, { method: "POST", keepalive: true }).catch(() => undefined);
  }, [path, seen]);
}

export function useTitle(title: string | undefined) {
  useEffect(() => {
    if (title) document.title = title;
  }, [title]);
}

export function Frame({ children, narrow }: { children: ReactNode; narrow?: boolean }) {
  return (
    <main
      className={`mx-auto flex min-h-screen flex-col gap-8 px-4 py-10 ${narrow ? "max-w-2xl" : "max-w-6xl"}`}
    >
      {children}
    </main>
  );
}

export function Closed({ error, unknown }: { error: unknown; unknown: string }) {
  return (
    <Frame>
      {error instanceof ApiError && error.status === 404 ? (
        <EmptyState title={unknown} />
      ) : (
        <ApiErrorMessage error={error} />
      )}
    </Frame>
  );
}
