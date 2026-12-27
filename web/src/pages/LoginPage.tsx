import {
  LoginForm,
  NavigationContext,
  useAuth,
  useNavigationAdapter,
  type AuthStatus,
} from "@metap/platform-ui";
import { useEffect, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { Loading } from "../Loading";
import { pathAfterLogin } from "../address";

/** The workspace is the one of the address, so the form shows it and does not ask for it. */
export function LoginPage() {
  const nav = useNavigationAdapter();
  const { status } = useAuth();
  const [params] = useSearchParams();
  const next = pathAfterLogin(params.get("next"), window.location.origin);

  function goOn() {
    // The design editor sends people here and gets them back. It is another app on this address.
    if (next.startsWith("/editor/")) window.location.replace(next);
    else nav.navigate(next, { replace: true });
  }

  // Only somebody who was signed in when the page opened goes on by themselves. During a sign-in the
  // form decides: it may still have recovery codes to show.
  const [atFirst, setAtFirst] = useState<AuthStatus>(status);
  if (atFirst === "unknown" && status !== "unknown") setAtFirst(status);
  useEffect(() => {
    if (atFirst === "authenticated") goOn();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [atFirst]);

  if (atFirst !== "anonymous") return <Loading />;
  return (
    <NavigationContext.Provider value={{ ...nav, navigate: goOn }}>
      <LoginForm hint={window.location.hostname} />
    </NavigationContext.Provider>
  );
}
