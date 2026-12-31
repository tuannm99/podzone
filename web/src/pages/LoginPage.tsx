import {
  AuthPanel,
  describeSignInProblem,
  i18n,
  LoginForm,
  NavigationContext,
  useAuth,
  useNavigationAdapter,
  type AuthStatus,
} from "@metap/platform-ui";
import { Alert, Button } from "@metap/ui";
import { useEffect, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { Loading } from "../Loading";
import { isAnotherApp, pathAfterLogin } from "../address";
import { useText } from "../useText";

/**
 * Where people sign in: at the base address with their account. A workspace sends them there by itself, and the page for blank
 * products has accounts of its own.
 */
export function LoginPage({ hint, company = true }: { hint?: string; company?: boolean }) {
  const nav = useNavigationAdapter();
  const { status } = useAuth();
  const text = useText();
  const [params] = useSearchParams();
  const next = pathAfterLogin(params.get("next"), window.location.origin);
  // Tying Google to an account failed, or so. The person is signed in, and would never see why.
  const [problem] = useState(() => params.get("error"));
  // A workspace wants to know once more who it is, or Google said it and the second step is left.
  const [again] = useState(
    () => params.has("again") || /^#(mfa|setup)=/.test(window.location.hash),
  );

  function goOn() {
    if (isAnotherApp(next)) window.location.replace(next);
    else nav.navigate(next, { replace: true });
  }

  // Only somebody who was signed in when the page opened goes on by themselves. During a sign-in the
  // form decides: it may still have recovery codes to show.
  const [atFirst, setAtFirst] = useState<AuthStatus>(status);
  if (atFirst === "unknown" && status !== "unknown") setAtFirst(status);
  const signedIn = atFirst === "authenticated" && !again;
  useEffect(() => {
    if (signedIn && !problem) goOn();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [signedIn]);

  if (signedIn && problem) {
    return (
      <AuthPanel title={text("notDone")}>
        <Alert variant="destructive">{describeSignInProblem(problem, i18n.t)}</Alert>
        <Button onClick={goOn}>{i18n.t("login.continue")}</Button>
      </AuthPanel>
    );
  }
  if (atFirst === "unknown" || signedIn) return <Loading />;
  return (
    <NavigationContext.Provider value={{ ...nav, navigate: goOn }}>
      <LoginForm
        hint={params.has("again") ? text("signInAgain") : hint}
        next={next}
        companySignIn={company}
      />
    </NavigationContext.Provider>
  );
}
