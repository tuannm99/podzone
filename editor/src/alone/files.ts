/** Where the store of `pnpm dev:alone` keeps its records and files: in this browser. */
const DATABASE = "podzone-alone";
const ALL = "all";

export type Files = {
  get<T>(key: string): Promise<T | undefined>;
  put(key: string, value: unknown): Promise<void>;
  remove(key: string): Promise<void>;
};

const done = <T>(request: IDBRequest<T>): Promise<T> =>
  new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });

export async function openFiles(): Promise<Files> {
  const opening = indexedDB.open(DATABASE, 1);
  opening.onupgradeneeded = () => void opening.result.createObjectStore(ALL);
  const database = await done(opening);
  const all = (mode: IDBTransactionMode) => database.transaction(ALL, mode).objectStore(ALL);
  return {
    get: (key) => done(all("readonly").get(key)),
    put: async (key, value) => void (await done(all("readwrite").put(value, key))),
    remove: async (key) => void (await done(all("readwrite").delete(key))),
  };
}
