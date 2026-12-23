import type { DesignDocument } from "../core/document";

const DATABASE = "podzone-trial";
const [WORK, PICTURES] = ["work", "pictures"];
const ONLY = "only";

/** The work of a guest stays a day after the session. */
export const KEEP_MS = 24 * 60 * 60 * 1000;

export type TrialWork = {
  endsAt: number;
  /** The blank product, empty until one is chosen. */
  templateId: string;
  productType: string;
  name: string;
  document: DesignDocument;
  /** What a store has already got of it, so that a second try goes on from there. */
  taken?: { storeId: string; productId: string; pictures: Record<string, string> };
};
export type TrialPicture = { id: string; name: string; width: number; height: number; file: Blob };

function done<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}

async function within<T>(
  name: string,
  mode: IDBTransactionMode,
  action: (store: IDBObjectStore) => IDBRequest,
): Promise<T> {
  const opening = indexedDB.open(DATABASE, 1);
  opening.onupgradeneeded = () => {
    opening.result.createObjectStore(WORK);
    opening.result.createObjectStore(PICTURES);
  };
  const database = await done(opening);
  try {
    return (await done(action(database.transaction(name, mode).objectStore(name)))) as T;
  } finally {
    database.close();
  }
}

/**
 * What somebody without an account made. It never leaves the browser until a store takes it. A browser
 * keeps it for one address, so the address of a workspace has another one than that of the trial.
 */
export const trialStorage = {
  /** Undefined when there is nothing, or it is too old. That is deleted. */
  async work(): Promise<TrialWork | undefined> {
    const work = await within<TrialWork | undefined>(WORK, "readonly", (all) => all.get(ONLY));
    if (!work || Date.now() < work.endsAt + KEEP_MS) return work;
    await trialStorage.clear();
    return undefined;
  },
  async saveWork(work: TrialWork) {
    await within(WORK, "readwrite", (all) => all.put(work, ONLY));
  },
  pictures: () => within<TrialPicture[]>(PICTURES, "readonly", (all) => all.getAll()),
  async addPicture(picture: TrialPicture) {
    await within(PICTURES, "readwrite", (all) => all.put(picture, picture.id));
  },
  async clear() {
    await within(WORK, "readwrite", (all) => all.clear());
    await within(PICTURES, "readwrite", (all) => all.clear());
  },
};

export type TrialStorage = typeof trialStorage;
