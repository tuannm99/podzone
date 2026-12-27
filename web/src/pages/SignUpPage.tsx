import {
  ApiError,
  apiFetch,
  mayFocusFirst,
  PasswordInput,
  useFieldErrors,
} from "@metap/platform-ui";
import { Alert, Button, Input } from "@metap/ui";
import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { baseDomain, toAddress } from "../address";
import { useText } from "../useText";
import { AddressEnd, addressStyle } from "./AddressEnd";
import { PublicPage } from "./PublicPage";

export function SignUpPage() {
  const text = useText();
  const { errors, formProps } = useFieldErrors();
  const [tenantName, setTenantName] = useState("");
  // null until typed: then it follows the name.
  const [typedAddress, setTypedAddress] = useState<string | null>(null);
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const [taken, setTaken] = useState(false);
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
      if (failure instanceof ApiError && failure.status === 409) setTaken(true);
      else setError(failure instanceof ApiError ? failure.message : text("failed"));
    } finally {
      setBusy(false);
    }
  }

  if (sent) {
    return (
      <PublicPage title={text("signUpSentTitle")} hint={text("signUpSent", { email })}>
        <p className="text-sm text-muted-foreground">{text("signUpSentHelp")}</p>
        <Button variant="outline" onClick={() => setSent(false)}>
          {text("signUpAgain")}
        </Button>
      </PublicPage>
    );
  }
  return (
    <PublicPage title={text("signUpTitle")} hint={text("signUpHint")}>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <form {...formProps} onSubmit={(event) => void signUp(event)} className="flex flex-col gap-4">
        <Input
          label={text("workspaceName")}
          name="workspace"
          required
          autoFocus={mayFocusFirst()}
          error={errors.workspace}
          value={tenantName}
          onChange={(event) => {
            setTenantName(event.currentTarget.value);
            setTaken(false);
          }}
        />
        <Input
          label={text("address")}
          name="address"
          title={text("addressHint")}
          required
          autoCapitalize="none"
          pattern="[a-z0-9][a-z0-9\-]*[a-z0-9]"
          minLength={3}
          maxLength={40}
          helperText={text("addressHint")}
          error={taken ? text("addressTaken") : errors.address}
          endAdornment={<AddressEnd />}
          style={addressStyle}
          value={address}
          onChange={(event) => {
            setTypedAddress(event.currentTarget.value.toLowerCase());
            setTaken(false);
          }}
        />
        <Input
          label={text("yourName")}
          autoComplete="name"
          value={displayName}
          onChange={(event) => setDisplayName(event.currentTarget.value)}
        />
        <Input
          label={text("email")}
          name="email"
          error={errors.email}
          type="email"
          required
          autoComplete="email"
          value={email}
          onChange={(event) => setEmail(event.currentTarget.value)}
        />
        <PasswordInput
          label={text("password")}
          name="password"
          error={errors.password}
          required
          minLength={8}
          helperText={text("passwordHint")}
          autoComplete="new-password"
          value={password}
          onChange={(event) => setPassword(event.currentTarget.value)}
        />
        <Button type="submit" loading={busy}>
          {text("signUp")}
        </Button>
      </form>
      <p className="text-sm text-muted-foreground">
        {text("haveWorkspace")}{" "}
        <Link to="/login" className="text-primary hover:underline">
          {text("openIt")}
        </Link>
      </p>
    </PublicPage>
  );
}
