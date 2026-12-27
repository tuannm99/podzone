import { mayFocusFirst, useFieldErrors } from "@metap/platform-ui";
import { Alert, Button, Input } from "@metap/ui";
import { useState, type FormEvent } from "react";
import { useLocation } from "react-router-dom";
import { atHost, baseDomain, toAddress } from "../address";
import { useText } from "../useText";
import { AddressEnd, addressStyle } from "./AddressEnd";
import { PublicPage } from "./PublicPage";

/** Asks which workspace a person wants and opens the same page there. */
export function OpenWorkspacePage() {
  const text = useText();
  const { errors, formProps } = useFieldErrors();
  const { pathname, search } = useLocation();
  const [typed, setTyped] = useState("");
  const missing = window.location.hostname !== baseDomain;
  const address = toAddress(typed, baseDomain);

  function open(event: FormEvent) {
    event.preventDefault();
    if (address) window.location.assign(atHost(`${address}.${baseDomain}`, pathname + search));
  }

  return (
    <PublicPage title={text("openTitle")} hint={text("openHint")}>
      {missing ? (
        <Alert variant="destructive">
          {text("notFoundTitle")}: {window.location.hostname}
        </Alert>
      ) : null}
      <form {...formProps} onSubmit={open} className="flex flex-col gap-4">
        <Input
          label={text("address")}
          name="address"
          autoFocus={mayFocusFirst()}
          error={errors.address}
          autoCapitalize="none"
          value={typed}
          onChange={(event) => setTyped(event.currentTarget.value)}
          onBlur={() => setTyped(address)}
          endAdornment={<AddressEnd />}
          style={addressStyle}
          required
        />
        <Button type="submit">{text("open")}</Button>
      </form>
      <p className="text-sm text-muted-foreground">
        {text("noneYet")}{" "}
        <a href={atHost(baseDomain, "/signup")} className="text-primary hover:underline">
          {text("noWorkspace")}
        </a>
      </p>
    </PublicPage>
  );
}
