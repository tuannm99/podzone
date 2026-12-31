import { AuthPanel } from "@metap/platform-ui";
import { buttonVariants } from "@metap/ui";
import { atHost, baseDomain } from "../address";
import { useText } from "../useText";
import { PublicFrame } from "./PublicPage";

/** Nothing answers at this address. The list of workspaces is where to go on. */
export function NoWorkspacePage() {
  const text = useText();
  return (
    <PublicFrame>
      <AuthPanel title={text("notFoundTitle")} hint={window.location.hostname}>
        <a href={atHost(baseDomain, "/?choose=1")} className={buttonVariants()}>
          {text("myWorkspaces")}
        </a>
      </AuthPanel>
    </PublicFrame>
  );
}
