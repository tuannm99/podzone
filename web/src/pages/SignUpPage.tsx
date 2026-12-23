import { ApiError, apiFetch } from "@metap/platform-ui";
import { Alert, Button, Input } from "@metap/ui";
import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { baseDomain, toAddress } from "../address";
import { useText } from "../useText";
import { PublicPage, TryEditorLink } from "./PublicPage";

export function SignUpPage() {
  const text = useText();
  const [tenantName, setTenantName] = useState("");
  // null until typed: then it follows the name.
  const [typedAddress, setTypedAddress] = useState<string | null>(null);
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const address = typedAddress ?? toAddress(tenantName, baseDomain).slice(0, 40);

  async function signUp(event: FormEvent) {
    event.preventDefault();
    setError(null);
    setBusy(true);
    try {
      await apiFetch("/signup/request", {
        method: "POST",
        body: JSON.stringify({ tenantName, address, displayName, email, password }),
      });
      setSent(true);
    } catch (failure) {
      setError(failure instanceof ApiError ? failure.message : text("failed"));
    } finally {
      setBusy(false);
    }
  }

  if (sent) {
    return (
      <PublicPage title={text("signUpTitle")}>
        <Alert>{text("signUpSent", { email })}</Alert>
      </PublicPage>
    );
  }
  return (
    <PublicPage title={text("signUpTitle")}>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <form onSubmit={(event) => void signUp(event)} className="flex flex-col gap-4">
        <Input
          label={text("workspaceName")}
          required
          value={tenantName}
          onChange={(event) => setTenantName(event.currentTarget.value)}
        />
        <Input
          label={text("address")}
          required
          autoCapitalize="none"
          helperText={text("addressHint")}
          endAdornment={<span className="text-sm text-muted-foreground">.{baseDomain}</span>}
          value={address}
          onChange={(event) => setTypedAddress(event.currentTarget.value.toLowerCase())}
        />
        <Input
          label={text("yourName")}
          autoComplete="name"
          value={displayName}
          onChange={(event) => setDisplayName(event.currentTarget.value)}
        />
        <Input
          label={text("email")}
          type="email"
          required
          autoComplete="email"
          value={email}
          onChange={(event) => setEmail(event.currentTarget.value)}
        />
        <Input
          label={text("password")}
          type="password"
          required
          autoComplete="new-password"
          value={password}
          onChange={(event) => setPassword(event.currentTarget.value)}
        />
        <Button type="submit" loading={busy}>
          {text("signUp")}
        </Button>
      </form>
      <Link to="/login" className="text-center text-sm text-primary hover:underline">
        {text("haveWorkspace")}
      </Link>
      <TryEditorLink />
    </PublicPage>
  );
}
