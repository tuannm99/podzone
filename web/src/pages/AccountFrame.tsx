import { AuthLayout } from "@metap/platform-ui";
import { ToastProvider } from "@metap/ui";
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { useText } from "../useText";
import { Brand } from "./PublicPage";

/** The page about the own account belongs to no workspace, so it has no menu of one. */
export function AccountFrame({ children }: { children: ReactNode }) {
  const text = useText();
  return (
    <ToastProvider>
      <AuthLayout brand={<Brand />}>
        <div className="mx-auto flex w-full max-w-3xl flex-col gap-4 px-4 pb-12">
          <Link to="/?choose=1" className="self-start text-sm text-primary hover:underline">
            ← {text("myWorkspaces")}
          </Link>
          {children}
        </div>
      </AuthLayout>
    </ToastProvider>
  );
}
