/**
 * A workspace answers at `<address>.<base domain>`. The base domain itself has the trial. The app in
 * `web/` has the same rules.
 */

export const baseDomain: string = import.meta.env.VITE_BASE_DOMAIN ?? "localhost";

/** The name of a workspace from what somebody typed: the name, or the whole address. */
export function toAddress(text: string, domain: string): string {
  const typed = text
    .trim()
    .toLowerCase()
    .replace(/^https?:\/\//, "")
    .replace(/[/:].*$/, "");
  const name = typed.endsWith("." + domain) ? typed.slice(0, -domain.length - 1) : typed;
  return /^[a-z0-9]+(-[a-z0-9]+)*$/.test(name) ? name : "";
}

/** The origin of another host, with the port and the protocol of this page. */
export function originOf(hostname: string, here: Location = window.location): string {
  return `${here.protocol}//${hostname}${here.port ? ":" + here.port : ""}`;
}
