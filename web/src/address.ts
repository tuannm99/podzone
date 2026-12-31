/** A workspace answers at `<address>.<base domain>`. The base domain itself has the sign-in, and the workspaces of a person. */

export const baseDomain: string = import.meta.env.VITE_BASE_DOMAIN ?? "localhost";

/** The same page at another host, with the port and the protocol of this one. */
export function atHost(hostname: string, path: string, here: Location = window.location): string {
  return `${here.protocol}//${hostname}${here.port ? ":" + here.port : ""}${path}`;
}

/** Where to go once signed in. Only a page of this address: anybody can write a link with a `next`. */
export function pathAfterLogin(next: string | null, origin: string): string {
  if (!next?.startsWith("/") || !URL.canParse(next, origin)) return "/";
  const url = new URL(next, origin);
  if (url.origin !== origin || url.pathname === "/login") return "/";
  return url.pathname + url.search;
}

/** Whether the server has to answer this path, or the design editor, which is another app on this address. */
export function isAnotherApp(path: string): boolean {
  return path.startsWith("/editor/") || path.startsWith("/oauth/");
}
