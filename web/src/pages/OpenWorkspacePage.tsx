import { Alert, Button, Input } from "@metap/ui";
import { useState, type FormEvent } from "react";
import { useLocation } from "react-router-dom";
import { atHost, baseDomain, toAddress } from "../address";
import { useText } from "../useText";
import { PublicPage, TryEditorLink } from "./PublicPage";

/** Asks which workspace a person wants and opens the same page there. */
export function OpenWorkspacePage() {
  const text = useText();
  const { pathname, search } = useLocation();
  const [typed, setTyped] = useState("");
  const missing = window.location.hostname !== baseDomain;
  const address = toAddress(typed, baseDomain);

  function open(event: FormEvent) {
    event.preventDefault();
    if (address) window.location.assign(atHost(`${address}.${baseDomain}`, pathname + search));
  }

  return (
    <PublicPage title={text("openTitle")}>
      {missing ? <Alert variant="destructive">{text("notFoundTitle")}</Alert> : null}
      <p className="text-sm text-muted-foreground">{text("openHint")}</p>
      <form onSubmit={open} className="flex flex-col gap-4">
        <Input
          label={text("address")}
          autoCapitalize="none"
          value={typed}
          onChange={(event) => setTyped(event.currentTarget.value)}
          helperText={address ? `${address}.${baseDomain}` : undefined}
        />
        <Button type="submit" disabled={!address}>
          {text("open")}
        </Button>
      </form>
      <a
        href={atHost(baseDomain, "/signup")}
        className="text-center text-sm text-primary hover:underline"
      >
        {text("noWorkspace")}
      </a>
      <TryEditorLink />
    </PublicPage>
  );
}
