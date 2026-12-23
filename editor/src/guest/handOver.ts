import { baseDomain, originOf } from "../address";
import { emptyDocument, type DesignDocument } from "../core/document";
import { KEEP_MS, trialStorage, type TrialPicture, type TrialWork } from "./storage";

/**
 * Brings a trial to a workspace. Both have an address of their own, and a browser keeps what a page
 * stores for one address. So the trial opens the workspace in a new window and sends the work there.
 */

const [READY, WORK, KEPT] = ["podzone-trial-ready", "podzone-trial-work", "podzone-trial-kept"];
const GIVE_UP_MS = 60_000;

type Message = { type: string; work?: TrialWork; pictures?: TrialPicture[] };

/** Opens the page of the workspace and gives it the work. False when it did not take it. */
export async function giveTo(workspace: string): Promise<boolean> {
  // First, as a browser only opens a window right after a click.
  const other = window.open(`${workspace}/editor/take-over`, "_blank");
  if (!other) return false;
  const [work, pictures] = [await trialStorage.work(), await trialStorage.pictures()];
  return new Promise((resolve) => {
    const end = (given: boolean) => {
      clearTimeout(timer);
      window.removeEventListener("message", hear);
      resolve(given);
    };
    const hear = (event: MessageEvent<Message>) => {
      if (event.source !== other || event.origin !== workspace) return;
      if (event.data?.type === READY) other.postMessage({ type: WORK, work, pictures }, workspace);
      if (event.data?.type === KEPT) end(true);
    };
    const timer = setTimeout(() => end(false), GIVE_UP_MS);
    window.addEventListener("message", hear);
  });
}

/** In the window of the workspace: takes the work of the trial that opened it. Returns what stops it. */
export function takeFrom(opener: Window, onKept: () => void): () => void {
  const trial = originOf(baseDomain);
  const hear = async (event: MessageEvent<Message>) => {
    if (event.source !== opener || event.origin !== trial || event.data?.type !== WORK) return;
    const { work, pictures = [] } = event.data;
    if (!isTrial(work)) return;
    await trialStorage.clear();
    for (const picture of pictures) await trialStorage.addPicture(picture);
    await trialStorage.saveWork({ ...work, taken: undefined });
    opener.postMessage({ type: KEPT }, trial);
    onKept();
  };
  window.addEventListener("message", hear);
  opener.postMessage({ type: READY }, trial);
  return () => window.removeEventListener("message", hear);
}

const isTrial = (work: TrialWork | undefined): work is TrialWork =>
  !!work?.templateId && work.endsAt + KEEP_MS > Date.now();

/** Whether there is anything on the product. */
export const isUsed = (document: DesignDocument = emptyDocument) =>
  Object.values(document.places).some((place) => place.layers.length > 0);
