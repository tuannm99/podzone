import { LoginForm } from "@metap/platform-ui";
import { PublicPage } from "./PublicPage";

/** The workspace is the one of the address, so the form does not ask for it. */
export function LoginPage() {
  return (
    <PublicPage>
      <LoginForm />
    </PublicPage>
  );
}
