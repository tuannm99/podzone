import { LoginForm, NavigationContext, useNavigationAdapter } from "@metap/platform-ui";
import { useSearchParams } from "react-router-dom";

/** The workspace is the one of the address, so the form shows it and does not ask for it. */
export function LoginPage() {
  const nav = useNavigationAdapter();
  const [params] = useSearchParams();
  const next = params.get("next") ?? "";
  // The design editor sends people here and gets them back. It is another app on this address.
  const adapter = next.startsWith("/editor/")
    ? { ...nav, navigate: () => window.location.assign(next) }
    : nav;
  return (
    <NavigationContext.Provider value={adapter}>
      <LoginForm hint={window.location.hostname} />
    </NavigationContext.Provider>
  );
}
