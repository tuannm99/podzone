import { AuthLayout, AuthPanel } from "@metap/platform-ui";
import type { ReactNode } from "react";
import { atHost, baseDomain } from "../address";
import { useText } from "../useText";
import { ShirtInWork } from "./ShirtInWork";

const link = "text-primary hover:underline";

/** The frame of the pages for people who are not signed in. */
export function PublicFrame({
  children,
  inWorkspace = false,
}: {
  children: ReactNode;
  /** The address is that of a workspace, which may be the wrong one. */
  inWorkspace?: boolean;
}) {
  const text = useText();
  return (
    <AuthLayout
      brand={<Brand />}
      aside={<AboutPodzone />}
      links={
        <>
          {inWorkspace ? (
            <a href={atHost(baseDomain, "/")} className={link}>
              {text("otherWorkspace")}
            </a>
          ) : null}
          {/* The trial is on the base domain, as nobody has a workspace yet. */}
          <a href={atHost(baseDomain, "/editor/try")} className={link}>
            {text("tryEditor")}
          </a>
        </>
      }
    >
      {children}
    </AuthLayout>
  );
}

type PublicPageProps = { title: string; hint?: ReactNode; children: ReactNode };

export function PublicPage({ children, ...panel }: PublicPageProps) {
  return (
    <PublicFrame>
      <AuthPanel {...panel}>{children}</AuthPanel>
    </PublicFrame>
  );
}

function Brand() {
  return (
    <span className="flex items-center gap-2.5 text-lg font-semibold tracking-tight">
      <svg aria-hidden viewBox="0 0 32 32" className="h-8 w-8">
        <rect width="32" height="32" rx="8" fill="hsl(var(--chart-2))" />
        <path
          d="M12 8 6.5 11l2 4.5L11 14.4V24h10v-9.6l2.5 1.1 2-4.5L20 8c-.8 1.5-2.3 2.4-4 2.4S12.8 9.5 12 8Z"
          fill="#fff"
        />
      </svg>
      Podzone
    </span>
  );
}

function AboutPodzone() {
  const text = useText();
  return (
    <div className="sticky top-0 flex h-dvh flex-col justify-between gap-8 bg-[#111a2e] p-10 text-white">
      <Brand />
      <ShirtInWork className="mx-auto min-h-0 w-full max-w-lg flex-1" />
      <div className="max-w-md">
        <p className="text-3xl font-semibold leading-tight tracking-tight whitespace-pre-line">
          {text("aboutTitle")}
        </p>
        <p className="mt-3 text-sm leading-relaxed text-white/70">{text("aboutText")}</p>
      </div>
    </div>
  );
}
