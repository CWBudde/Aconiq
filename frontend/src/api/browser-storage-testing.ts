/**
 * The browser store as other code leaves it: an older build, or another tab.
 *
 * Test-only. Written against raw IndexedDB on purpose — a fixture that went
 * through `browser-storage` would follow that module wherever it goes, and the
 * stores real browsers hold do not.
 */

import { IDBFactory } from "fake-indexeddb";
import { commitChange, loadContents } from "./browser-storage";

const DB_NAME = "aconiq-browser";

function open(version?: number): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(DB_NAME, version);
    request.onupgradeneeded = () => {
      request.result.createObjectStore("documents");
    };
    request.onsuccess = () => {
      resolve(request.result);
    };
    request.onerror = () => {
      reject(new Error(String(request.error)));
    };
  });
}

/** Replaces the whole database by an empty one no build has opened yet. */
export function freshIndexedDB(): void {
  globalThis.indexedDB = new IDBFactory();
}

/**
 * Leaves the store as the build before the run records did: database version 1,
 * one document, and raster bytes beside it.
 */
export async function seedVersion1Store(
  document: unknown,
  bytes: Record<string, ArrayBuffer> = {},
): Promise<void> {
  freshIndexedDB();
  const db = await open(1);
  await new Promise<void>((resolve) => {
    const tx = db.transaction("documents", "readwrite");
    const store = tx.objectStore("documents");
    if (document !== null) store.put(document, "backend-state");
    for (const [id, value] of Object.entries(bytes)) {
      store.put(value, `artifact-bytes:${id}`);
    }
    tx.oncomplete = () => {
      resolve();
    };
  });
  db.close();
}

/** What a build that only knows database version 1 meets. */
export async function openAsVersion1(): Promise<void> {
  (await open(1)).close();
}

/** Stores a run the way another tab of this build does. */
export async function storeRunInOtherTab(run: {
  run: { id: string };
}): Promise<void> {
  await commitChange({
    put: [{ id: run.run.id, revision: crypto.randomUUID(), value: run }],
  });
}

/** Artifact ids that have bytes in the store, named by a run or not. */
export async function storedBytesIDs(): Promise<string[]> {
  // Makes sure the database exists at the version the app uses.
  await loadContents();
  const db = await open();
  const keys = await new Promise<IDBValidKey[]>((resolve) => {
    const request = db
      .transaction("documents")
      .objectStore("documents")
      .getAllKeys();
    request.onsuccess = () => {
      resolve(request.result);
    };
  });
  db.close();
  return (keys as string[])
    .filter((key) => key.startsWith("artifact-bytes:"))
    .map((key) => key.slice("artifact-bytes:".length));
}
