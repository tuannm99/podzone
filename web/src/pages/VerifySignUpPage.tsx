import { ApiError, apiFetch } from "@metap/platform-ui";
import { Alert, buttonVariants } from "@metap/ui";
import { useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { Loading } from "../Loading";
import { atHost } from "../address";
import { useText } from "../useText";
import { PublicPage } from "./PublicPage";

/** The link of the sign-up mail: makes the workspace and opens its sign-in page. */
export function VerifySignUpPage() {
  const text = useText();
  const [params] = useSearchParams();
  const token = params.get("token");
  const [error, setError] = useState<string | null>(null);
  // The link works once, and React runs an effect twice in development.
  const asked = useRef(false);

  useEffect(() => {
    if (asked.current) return;
    asked.current = true;
    apiFetch<{ data: { hostname: string } }>("/signup/verify", {
      method: "POST",
      body: JSON.stringify({ token }),
    })
      .then(({ data }) => window.location.replace(atHost(data.hostname, "/login")))
      .catch((failure) =>
        setError(
          text(failure instanceof ApiError && failure.status === 400 ? "linkOld" : "failed"),
        ),
      );
    // The link is used once, whatever the language does.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token]);

  if (error !== null) {
    return (
      <PublicPage title={text("verifyFailed")}>
        <Alert variant="destructive">{error}</Alert>
        <Link to="/signup" className={buttonVariants()}>
          {text("noWorkspace")}
        </Link>
      </PublicPage>
    );
  }
  return (
    <PublicPage title={text("verifyingTitle")} hint={text("verifying")}>
      <Loading />
    </PublicPage>
  );
}
