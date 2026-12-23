import { Injectable } from '@angular/core';

import type { DesignDocument } from '../editor/core/document';

const DATABASE = 'podzone-trial';
const [WORK, PICTURES] = ['work', 'pictures'];
const ONLY = 'only';

// The work of a visitor stays a day after the session.
export const KEEP_MS = 24 * 60 * 60 * 1000;

export type TrialWork = {
  token: string;
  endsAt: number;
  // The product, empty until one is chosen.
  templateId: string;
  productType: string;
  name: string;
  document: DesignDocument;
  // What a store has already got of it, so that a second try goes on from there.
  taken?: { storeId: string; productId: string; designs: Record<string, string> };
};
export type TrialPicture = { id: string; name: string; width: number; height: number; file: Blob };

function done<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error ?? new Error('The browser kept nothing.'));
  });
}

// What a visitor without an account made. It never leaves the browser until a store takes it.
@Injectable({ providedIn: 'root' })
export class TrialStorage {
  // Undefined when there is nothing, or it is too old. That is deleted.
  async work(): Promise<TrialWork | undefined> {
    const work = await this.with<TrialWork | undefined>(WORK, 'readonly', (all) => all.get(ONLY));
    if (!work || Date.now() < work.endsAt + KEEP_MS) return work;
    await this.clear();
    return undefined;
  }

  async saveWork(work: TrialWork) {
    await this.with(WORK, 'readwrite', (all) => all.put(work, ONLY));
  }

  pictures(): Promise<TrialPicture[]> {
    return this.with(PICTURES, 'readonly', (all) => all.getAll());
  }

  async addPicture(picture: TrialPicture) {
    await this.with(PICTURES, 'readwrite', (all) => all.put(picture, picture.id));
  }

  async clear() {
    await this.with(WORK, 'readwrite', (all) => all.clear());
    await this.with(PICTURES, 'readwrite', (all) => all.clear());
  }

  private async with<T>(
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
}
