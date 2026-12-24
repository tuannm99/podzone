import { ApiError, apiFetch } from "@metap/platform-ui";
import { Alert } from "@metap/ui";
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
      .catch((failure) => setError(failure instanceof ApiError ? failure.message : ""));
  }, [token]);

  if (error !== null) {
    return (
      <PublicPage title={text("verifyFailed")}>
        <Alert variant="destructive">{error || text("failed")}</Alert>
        <Link to="/signup" className="text-center text-sm text-primary hover:underline">
          {text("noWorkspace")}
        </Link>
      </PublicPage>
    );
  }
  return (
    <PublicPage title={text("signUpTitle")}>
      <p className="text-sm text-muted-foreground">{text("verifying")}</p>
      <Loading />
    </PublicPage>
  );
}
