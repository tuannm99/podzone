import { LocaleSwitcher } from "@metap/platform-ui";
import type { ReactNode } from "react";

/** The frame of a page for people who are not signed in. */
export function PublicPage({ title, children }: { title?: string; children: ReactNode }) {
  return (
    <main className="mx-auto flex min-h-screen max-w-sm flex-col gap-4 px-4 py-10">
      <div className="flex items-center justify-between">
        <span className="text-lg font-semibold text-foreground">Podzone</span>
        <LocaleSwitcher compact />
      </div>
      {title ? <h1 className="text-xl font-semibold text-foreground">{title}</h1> : null}
      {children}
    </main>
  );
}
