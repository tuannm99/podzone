/** A workspace answers at `<address>.<base domain>`. The base domain itself has the sign-up. */

export const baseDomain: string = import.meta.env.VITE_BASE_DOMAIN ?? "localhost";

/** An address from what a person typed: a name, or the whole address of a workspace. */
export function toAddress(text: string, domain: string): string {
  const typed = text
    .trim()
    .toLowerCase()
    .replace(/^https?:\/\//, "")
    .replace(/[/:].*$/, "");
  const name = typed.endsWith("." + domain) ? typed.slice(0, -domain.length - 1) : typed;
  return name
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/đ/g, "d")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
}

/** The same page at another host, with the port and the protocol of this one. */
export function atHost(hostname: string, path: string, here: Location = window.location): string {
  return `${here.protocol}//${hostname}${here.port ? ":" + here.port : ""}${path}`;
}
