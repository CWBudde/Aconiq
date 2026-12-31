/**
 * What browser mode persists, kept in IndexedDB.
 *
 * Browser-mode runs used to live in localStorage. That store is synchronous
 * and capped at a few megabytes per origin, and a run carries its whole
 * receiver table, CSV and export bundle — a handful of runs filled it, and the
 * write threw with the run already computed. IndexedDB stores structured
 * values without a string round-trip, its quota is orders of magnitude larger
 * and, being asynchronous, it never blocks the UI thread on a write.
 *
 * ## Layout
 *
 * - `runs` holds one record per run, so storing one clones that run and no
 *   other. Each record carries a `revision` that changes with every write, and
 *   an index over it lets a reload find out what changed without reading a
 *   single run.
 * - `documents` holds one small document about the project, and the raster bytes
 *   of each run under a key per artifact. Bytes stay out of the run's record
 *   because every reload that finds a new run reads its record, and only the map
 *   and an export read its raster. The terrain is here too, its bytes under a
 *   key beside its description for the same reason.
 *
 * Database version 1 had only `documents`, with every run inside the document;
 * `migrateDocument` moves them. The database version is also what protects the
 * runs from a tab still running that build: it cannot open a newer database, so
 * it keeps its runs in memory instead of writing a document over this layout.
 *
 * This wrapper knows nothing about the shape of the document or of a run; it
 * moves values and classifies failures. Every function is safe to call where
 * IndexedDB is missing — it rejects with `unavailable` rather than throwing.
 */

const DB_NAME = "aconiq-browser";
const DB_VERSION = 2;
const DOCUMENTS = "documents";
const RUNS = "runs";
const REVISION_INDEX = "revision";
const STATE_KEY = "backend-state";
const TERRAIN_KEY = "terrain";
const TERRAIN_BYTES_KEY = "terrain-bytes";
/** How long an open may take, another tab getting out of its way included. */
export const OPEN_TIMEOUT_MS = 5000;

export type BrowserStorageReason = "quota" | "unavailable" | "corrupt";

export class BrowserStorageError extends Error {
  readonly reason: BrowserStorageReason;

  constructor(
    reason: BrowserStorageReason,
    message: string,
    options?: ErrorOptions,
  ) {
    super(message, options);
    this.name = "BrowserStorageError";
    this.reason = reason;
  }
}

/**
 * The database did not open at all, as where the browser blocks a site's
 * storage. Browser mode then keeps what it can in memory.
 */
export class DatabaseUnopenedError extends BrowserStorageError {
  constructor(message: string, options?: ErrorOptions) {
    super("unavailable", message, options);
  }
}

function unopened(error: unknown): BrowserStorageError {
  const { message, cause } = toStorageError(
    error,
    "unavailable",
    "IndexedDB cannot be opened",
  );
  return new DatabaseUnopenedError(message, { cause });
}

export function isBrowserStorageError(
  error: unknown,
  reason?: BrowserStorageReason,
): error is BrowserStorageError {
  return (
    error instanceof BrowserStorageError &&
    (reason === undefined || error.reason === reason)
  );
}

/**
 * Maps whatever IndexedDB reported to a `BrowserStorageError`. A quota
 * failure is the one case the caller can act on (evict, retry), so it is the
 * one that gets its own reason; everything else is `fallback`.
 */
function toStorageError(
  error: unknown,
  fallback: BrowserStorageReason,
  context: string,
): BrowserStorageError {
  if (error instanceof BrowserStorageError) return error;
  if (error instanceof DOMException && error.name === "QuotaExceededError") {
    return new BrowserStorageError(
      "quota",
      `${context}: the browser's storage quota is exhausted`,
      { cause: error },
    );
  }
  const detail = error instanceof Error ? error.message : String(error);
  return new BrowserStorageError(fallback, `${context}: ${detail}`, {
    cause: error,
  });
}

function openDatabase(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === "undefined") {
      reject(
        new DatabaseUnopenedError("IndexedDB is not available in this browser"),
      );
      return;
    }
    let request: IDBOpenDBRequest;
    try {
      request = indexedDB.open(DB_NAME, DB_VERSION);
    } catch (error) {
      reject(unopened(error));
      return;
    }
    let settled = false;
    // Another tab that holds the old version open delays an upgrade. Every
    // connection here lives for one transaction, so it lets go in a moment and
    // the open goes on by itself; giving up at once would show an empty run list
    // for the session. The limit is on every open and not on `blocked`, which
    // an open queued behind a blocked one never hears.
    const timeout = setTimeout(() => {
      settled = true;
      reject(
        new DatabaseUnopenedError(
          "IndexedDB does not open; another tab may be blocking it",
        ),
      );
    }, OPEN_TIMEOUT_MS);
    request.onupgradeneeded = ({ oldVersion }) => {
      const db = request.result;
      if (oldVersion < 1) db.createObjectStore(DOCUMENTS);
      if (oldVersion === 1) deleteUnnamableBytes(request.transaction);
      if (oldVersion < 2) {
        db.createObjectStore(RUNS, { keyPath: "id" }).createIndex(
          REVISION_INDEX,
          "revision",
        );
      }
    };
    request.onsuccess = () => {
      clearTimeout(timeout);
      // The wait above may already have given up; the open still completes once
      // the other tab closes. A connection nobody holds would sit open and
      // block every future upgrade itself.
      if (settled) {
        request.result.close();
        return;
      }
      settled = true;
      resolve(request.result);
    };
    request.onerror = () => {
      clearTimeout(timeout);
      settled = true;
      reject(unopened(request.error));
    };
  });
}

/**
 * Deletes every raster of a version 1 database that has no document. Its first
 * run was never finished, and `migrateDocument`, which clears up after the
 * others, has nothing to convert there.
 */
function deleteUnnamableBytes(upgrade: IDBTransaction | null): void {
  const documents = upgrade?.objectStore(DOCUMENTS);
  const document = documents?.getKey(STATE_KEY);
  document?.addEventListener("success", () => {
    if (document.result === undefined) documents?.delete(artifactBytesRange());
  });
}

/**
 * Runs `operations` in one transaction and resolves when it commits, so what it
 * writes is stored as a whole or not at all.
 *
 * Only the end of the transaction is listened to. A request that fails aborts
 * its transaction and becomes `tx.error`, and a quota failure can also surface
 * at commit, after every `put` has reported success. An exception out of
 * `operations`, or an aborted `signal`, aborts it here: the requests already
 * made would otherwise commit half a change.
 *
 * Within one transaction, deleting does not make room for a write: Chromium
 * charges the write against the space that was free before. Something deleted
 * *in order to* store something else has to commit on its own first.
 */
async function transact(
  mode: IDBTransactionMode,
  context: string,
  operations: (tx: IDBTransaction) => void,
  signal?: AbortSignal,
): Promise<void> {
  const db = await openDatabase();
  try {
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction([DOCUMENTS, RUNS], mode);
      let cause: unknown = null;
      const abort = (error: unknown) => {
        cause ??= error;
        try {
          tx.abort();
        } catch {
          // Already finished; its own event has settled the promise.
        }
      };
      const onSignal = () => {
        abort(new Error("the write was cancelled"));
      };
      tx.oncomplete = () => {
        signal?.removeEventListener("abort", onSignal);
        resolve();
      };
      tx.onabort = () => {
        signal?.removeEventListener("abort", onSignal);
        reject(toStorageError(cause ?? tx.error, "unavailable", context));
      };
      signal?.addEventListener("abort", onSignal);
      if (signal?.aborted) {
        onSignal();
        return;
      }
      try {
        operations(tx);
      } catch (error) {
        abort(error);
      }
    });
  } catch (error) {
    throw toStorageError(error, "unavailable", context);
  } finally {
    db.close();
  }
}

/** A run as stored. `value` is the caller's; this module never looks inside. */
export interface RunRecord {
  id: string;
  /** Changes with every write of this record. */
  revision: string;
  value: unknown;
}

export interface StoredContents {
  /** The project document, or `null` when none is stored. */
  document: unknown;
  /** Every stored run, in no particular order. */
  runs: RunRecord[];
}

/**
 * Reads the document and every run.
 *
 * `known` holds the records of an earlier read by id. One whose revision still
 * matches is handed back as it is instead of being read again, so a reload
 * costs what other tabs have written since, not what the store holds.
 */
export async function loadContents(
  known: ReadonlyMap<string, RunRecord> = new Map(),
): Promise<StoredContents> {
  const contents: StoredContents = { document: null, runs: [] };
  await transact(
    "readonly",
    "Stored browser-mode runs cannot be read",
    (tx) => {
      const document = tx.objectStore(DOCUMENTS).get(STATE_KEY);
      document.onsuccess = () => {
        contents.document = document.result ?? null;
      };
      const runs = tx.objectStore(RUNS);
      const cursors = runs.index(REVISION_INDEX).openKeyCursor();
      cursors.onsuccess = () => {
        const cursor = cursors.result;
        if (cursor === null) return;
        const unchanged = known.get(cursor.primaryKey as string);
        if (unchanged?.revision === cursor.key) {
          contents.runs.push(unchanged);
        } else {
          const record = runs.get(cursor.primaryKey);
          record.onsuccess = () => {
            contents.runs.push(record.result as RunRecord);
          };
        }
        cursor.continue();
      };
    },
  );
  return contents;
}

/** One change to the store. Everything in it commits together. */
export interface StoreChange {
  /** The new project document; left as it is when omitted. */
  document?: unknown;
  /** Runs to insert or replace. */
  put?: readonly RunRecord[];
  /** Raster bytes to store, by artifact id. */
  bytes?: ReadonlyMap<string, ArrayBuffer>;
  /** Ids of runs to remove. */
  remove?: readonly string[];
  /** Ids of artifacts whose bytes go with the removed runs. */
  forget?: readonly string[];
  /** When given, the bytes of every artifact not in it go too. */
  named?: readonly string[];
}

/** Commits `change`; an aborted `signal` leaves the store as it was. */
export async function commitChange(
  change: StoreChange,
  signal?: AbortSignal,
): Promise<void> {
  await transact(
    "readwrite",
    "Browser-mode runs cannot be stored",
    (tx) => {
      const documents = tx.objectStore(DOCUMENTS);
      const runs = tx.objectStore(RUNS);
      for (const id of change.remove ?? []) runs.delete(id);
      for (const id of change.forget ?? []) {
        documents.delete(artifactBytesKey(id));
      }
      for (const [id, bytes] of change.bytes ?? []) {
        documents.put(bytes, artifactBytesKey(id));
      }
      for (const record of change.put ?? []) runs.put(record);
      if (change.document !== undefined) {
        documents.put(change.document, STATE_KEY);
      }
      if (change.named !== undefined) keepBytes(documents, change.named);
    },
    signal,
  );
}

/** A version 1 document taken apart. */
export interface DocumentMigration {
  document: unknown;
  runs: readonly RunRecord[];
  /** Artifacts the runs name; bytes of any other are deleted. */
  named: readonly string[];
}

/**
 * Replaces the stored document by what `convert` makes of it, in the
 * transaction that reads it. `convert` answers `null` to leave it alone, which
 * is how a second tab finds that the first has already done the work.
 *
 * Bytes no run names are deleted on the way. Version 1 wrote a raster before the
 * document naming it, so a tab closed in between left bytes behind; now both
 * commit together and nothing can.
 */
export async function migrateDocument(
  convert: (document: unknown) => DocumentMigration | null,
): Promise<void> {
  await transact(
    "readwrite",
    "Stored browser-mode runs cannot be moved to their own records",
    (tx) => {
      const documents = tx.objectStore(DOCUMENTS);
      const stored = documents.get(STATE_KEY);
      stored.onsuccess = () => {
        const migration = convert(stored.result ?? null);
        if (migration === null) return;
        for (const record of migration.runs) tx.objectStore(RUNS).put(record);
        documents.put(migration.document, STATE_KEY);
        keepBytes(documents, migration.named);
      };
    },
  );
}

const ARTIFACT_BYTES_PREFIX = "artifact-bytes:";

function artifactBytesKey(artifactId: string): string {
  return ARTIFACT_BYTES_PREFIX + artifactId;
}

/** Deletes the bytes of every artifact that is not `named`. */
function keepBytes(documents: IDBObjectStore, named: readonly string[]): void {
  const kept = new Set(named.map(artifactBytesKey));
  const keys = documents.getAllKeys(artifactBytesRange());
  keys.onsuccess = () => {
    for (const key of keys.result) {
      if (!kept.has(key as string)) documents.delete(key);
    }
  };
}

/** Every key of raster bytes, and not the document's. */
function artifactBytesRange(): IDBKeyRange {
  return IDBKeyRange.bound(
    ARTIFACT_BYTES_PREFIX,
    ARTIFACT_BYTES_PREFIX + "\uffff",
  );
}

/**
 * Whether a value read back from the store is an `ArrayBuffer`.
 *
 * **Not `instanceof`.** IndexedDB hands back a structured clone, and the clone
 * can be constructed in a different realm from the one this module runs in —
 * `fake-indexeddb` does exactly that under vitest. A cross-realm `ArrayBuffer`
 * has every internal slot and fails `instanceof` anyway, so the branded tag is
 * what actually answers the question.
 */
function isArrayBuffer(value: unknown): value is ArrayBuffer {
  return Object.prototype.toString.call(value) === "[object ArrayBuffer]";
}

/** Resolves with the stored bytes, or `null` when nothing is stored. */
export function loadArtifactBytes(
  artifactId: string,
): Promise<ArrayBuffer | null> {
  return loadBytes(
    artifactBytesKey(artifactId),
    "Browser-mode raster data cannot be read",
  );
}

async function loadBytes(
  key: string,
  context: string,
): Promise<ArrayBuffer | null> {
  let value: unknown = null;
  await transact("readonly", context, (tx) => {
    const request: IDBRequest<unknown> = tx.objectStore(DOCUMENTS).get(key);
    request.onsuccess = () => {
      value = request.result;
    };
  });
  if (isArrayBuffer(value)) return value;
  // A view is not what is stored here, but a store that normalises buffers to
  // typed arrays would otherwise silently read as "nothing stored".
  if (ArrayBuffer.isView(value)) {
    return value.buffer.slice(
      value.byteOffset,
      value.byteOffset + value.byteLength,
    ) as ArrayBuffer;
  }
  return null;
}

/**
 * Stores a terrain in place of the one before; `null` removes it. `value` is
 * the caller's, like a run's.
 */
export async function storeTerrain(
  terrain: { value: unknown; bytes: ArrayBuffer } | null,
): Promise<void> {
  await transact(
    "readwrite",
    terrain === null
      ? "The terrain cannot be removed"
      : "The terrain cannot be stored",
    (tx) => {
      const documents = tx.objectStore(DOCUMENTS);
      if (terrain === null) {
        documents.delete(TERRAIN_KEY);
        documents.delete(TERRAIN_BYTES_KEY);
        return;
      }
      documents.put(terrain.value, TERRAIN_KEY);
      documents.put(terrain.bytes, TERRAIN_BYTES_KEY);
    },
  );
}

/** The stored terrain's description, or `null`. Does not read its bytes. */
export async function loadTerrain(): Promise<unknown> {
  let value: unknown = null;
  await transact("readonly", "The stored terrain cannot be read", (tx) => {
    const request: IDBRequest<unknown> = tx
      .objectStore(DOCUMENTS)
      .get(TERRAIN_KEY);
    request.onsuccess = () => {
      value = request.result ?? null;
    };
  });
  return value;
}

/** The stored terrain's file, or `null` when nothing readable is stored. */
export function loadTerrainBytes(): Promise<ArrayBuffer | null> {
  return loadBytes(TERRAIN_BYTES_KEY, "The stored terrain cannot be read");
}

/** Removes everything browser mode has stored. */
export async function clearPersistedState(): Promise<void> {
  await transact(
    "readwrite",
    "Stored browser-mode runs cannot be removed",
    (tx) => {
      tx.objectStore(DOCUMENTS).clear();
      tx.objectStore(RUNS).clear();
    },
  );
}
