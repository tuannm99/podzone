import { baseDomain } from "../address";

/** What comes after the name of a workspace in its address, at the end of the field. */
export function AddressEnd() {
  return <span className="text-sm">.{baseDomain}</span>;
}

/** Keeps what is typed from running below it. */
export const addressStyle = { paddingRight: `calc(${baseDomain.length + 1}ch + 1rem)` };
