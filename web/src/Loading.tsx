import { Spinner } from "@metap/ui";
import { useText } from "./useText";

/** Says that something is loading, also to screen readers. */
export function Loading() {
  return <Spinner label={useText()("loading")} />;
}
