import { ApiError, ApiErrorMessage, apiFetch } from "@metap/platform-ui";
import { EmptyState } from "@metap/ui";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useEffect, type ReactNode } from "react";

/** What the pages for people without an account share. */

/** Links to photos end after an hour. */
const FRESH = 50 * 60_000;

export function usePublic<T>(path: string) {
  return useQuery({
    queryKey: ["public", path],
    queryFn: async () => (await apiFetch<{ data: T }>(`/public${path}`)).data,
    staleTime: FRESH,
    refetchInterval: FRESH,
    placeholderData: keepPreviousData,
  });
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
