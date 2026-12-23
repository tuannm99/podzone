import { LocaleSwitcher } from "@metap/platform-ui";
import type { ReactNode } from "react";

/** The frame of the pages around the editor. */
export function Page({ title, children }: { title: string; children: ReactNode }) {
  return (
    <main className="mx-auto flex min-h-dvh max-w-4xl flex-col items-start gap-4 px-4 py-10">
      <div className="flex w-full items-center justify-between">
        <span className="text-lg font-semibold">Podzone</span>
        <LocaleSwitcher compact />
      </div>
      <h1 className="text-xl font-semibold">{title}</h1>
      {children}
    </main>
  );
}
