/**
 * What browser mode persists, kept in IndexedDB.
 *
 * Browser-mode runs used to live in localStorage. That store is synchronous
 * and capped at a few megabytes per origin, and a run carries its whole
 * receiver table, CSV and export bundle — a handful of runs filled it, and the
 * write threw with the run already computed. IndexedDB has a quota that is
 * orders of magnitude larger and, being asynchronous, does not block the UI
 * thread while it writes.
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
 * `migrateDocument` moves them. Version 2 had every run as it is; version 3
 * packs a large one, see `pack`, and reads both. The database version is also
 * what protects the runs from a tab still running an older build: it cannot open
 * a newer database, so it keeps its runs in memory instead of writing a document
 * over this layout, or showing a packed run as missing.
 *
 * This wrapper knows nothing about the shape of the document or of a run; it
 * moves values and classifies failures. Every function is safe to call where
 * IndexedDB is missing — it rejects with `unavailable` rather than throwing.
 */

const DB_NAME = "aconiq-browser";
const DB_VERSION = 3;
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
 * How long a write waits for the browser to measure what it stores. It answers
 * in milliseconds; one that does not must not hold up a finished run.
 */
export const MEASURE_TIMEOUT_MS = 1000;

/**
 * Makes the browser measure how much it stores, for the write that follows.
 *
 * Chromium keeps that figure until something commits. Without one it measures
 * when a write first asks, and where IndexedDB is in SQLite it then counts what
 * the still open transaction has written. If that write is refused, the figure
 * stays, too high by a whole run, and putting back the run that was evicted for
 * it is refused as well: a stored run is lost.
 *
 * Only a help. Whether something fits is the browser's to say, at the write, and
 * so the answer is not looked at, and none is no reason not to write.
 */
async function measureStorage(): Promise<void> {
  // lib.dom declares `storage` as always present; an insecure page has none.
  const storage = navigator.storage as StorageManager | undefined;
  if (typeof storage?.estimate !== "function") return;
  let timeout: ReturnType<typeof setTimeout> | undefined;
  const limit = new Promise<void>((resolve) => {
    timeout = setTimeout(resolve, MEASURE_TIMEOUT_MS);
  });
  try {
    await Promise.race([storage.estimate(), limit]);
  } catch {
    // The write goes ahead without.
  } finally {
    clearTimeout(timeout);
  }
}

/** What `transact` may be told beside its operations. */
interface TransactOptions {
  /** Aborted, it leaves the store as it was. */
  signal?: AbortSignal | undefined;
  /** For a write of whole runs or rasters; see `measureStorage`. */
  measure?: boolean;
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
  { signal, measure = false }: TransactOptions = {},
): Promise<void> {
  const db = await openDatabase();
  try {
    // Right before the transaction, which looks at `signal` again as it starts.
    if (measure) await measureStorage();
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

/**
 * One run. `value` is the caller's; this module never looks inside, but it has
 * to be one JSON can carry, because that is what a large one is stored as.
 */
export interface RunRecord {
  id: string;
  /** Changes with every write of this record. */
  revision: string;
  value: unknown;
}

/** A run as it lies in the store: as it is, or as `pack` made it smaller. */
type StoredRecord = RunRecord | (Omit<RunRecord, "value"> & Packed);

interface Packed {
  /** The value as JSON, gzipped. */
  packed: ArrayBuffer;
  /** What the JSON has `null` for, because it holds the same elsewhere. */
  repeats: Repeat[];
}

/** The object at the path `at` is the very one at the path `of`. */
interface Repeat {
  at: string[];
  of: string[];
}

/**
 * How deep `findRepeats` looks. An export's report holds the run's receiver
 * table this deep. What repeats deeper is written out each time, which costs
 * room and nothing else.
 */
const REPEAT_DEPTH = 4;

/**
 * What a packed value takes at least. Chromium's LevelDB keeps one from this size
 * on in a file of its own and gives back its space as soon as it is deleted; that
 * of a smaller one it keeps until it compacts, too late for the run it was
 * evicted for. Packing must not make a run that small which was not before.
 */
export const MIN_PACKED_BYTES = 64 * 1024;

/**
 * What `pack` made of each value that is not stored yet. After a run is evicted,
 * neither it nor the new one is on the disk until a write commits, and that must
 * not take the time to compress either; see `packAhead`.
 */
const packedValues = new WeakMap<object, Promise<Packed | null>>();

/**
 * Makes a run as small as it will be on the disk *before* the browser is asked
 * for room.
 *
 * Chromium compresses what it stores, but where it keeps IndexedDB in SQLite it
 * charges a write the size from before that. It does so in every private window;
 * an ordinary profile still uses LevelDB, which charges what it stores, unless a
 * field trial says otherwise. A run is mostly numbers in text and shrinks to
 * less than half, so one that fitted twice over was refused, and the oldest run
 * evicted for nothing. `e2e/stored-runs.spec.ts` holds that against a real quota.
 *
 * Answers `null` for a value to store as it is: one that would come out smaller
 * than `MIN_PACKED_BYTES`, or any where the browser cannot compress.
 */
async function pack(value: unknown): Promise<Packed | null> {
  if (typeof CompressionStream === "undefined") return null;
  try {
    const repeats = findRepeats(value);
    const once = repeats.reduce((all, { at }) => withAt(all, at, null), value);
    const text = JSON.stringify(once);
    if (text.length < MIN_PACKED_BYTES) return null;
    const packed = await through(text, new CompressionStream("gzip"));
    return packed.byteLength < MIN_PACKED_BYTES ? null : { packed, repeats };
  } catch {
    // Storing it as it is needs more room, and works as well.
    return null;
  }
}

/**
 * Finds the objects that `value` holds more than once. IndexedDB stores such a
 * one once, and JSON every time: each export of a run would add its whole
 * receiver table, which is too long for gzip to notice.
 */
function findRepeats(value: unknown): Repeat[] {
  const first = new Map<object, string[]>();
  const repeats: Repeat[] = [];
  const visit = (part: unknown, path: string[]) => {
    if (typeof part !== "object" || part === null) return;
    const of = first.get(part);
    if (of !== undefined) {
      repeats.push({ at: path, of });
      return;
    }
    first.set(part, path);
    if (path.length === REPEAT_DEPTH) return;
    for (const [key, child] of Object.entries(part)) {
      visit(child, [...path, key]);
    }
  };
  visit(value, []);
  return repeats;
}

/** A copy of `value` with `part` at `path`; what is not on the way is shared. */
function withAt(value: unknown, path: string[], part: unknown): unknown {
  const [key, ...rest] = path;
  if (key === undefined) return part;
  const copy = (
    Array.isArray(value) ? [...(value as unknown[])] : { ...(value as object) }
  ) as Record<string, unknown>;
  copy[key] = withAt(copy[key], rest, part);
  return copy;
}

function partAt(value: unknown, path: string[]): unknown {
  return path.reduce(
    (part, key) => (part as Record<string, unknown>)[key],
    value,
  );
}

function through(
  data: string | ArrayBuffer,
  transform: CompressionStream | DecompressionStream,
): Promise<ArrayBuffer> {
  const { body } = new Response(data);
  if (body === null) throw new Error("the browser has no readable streams");
  return new Response(body.pipeThrough(transform)).arrayBuffer();
}

/**
 * Packs the value of a run now, so that a write of it later has nothing left to
 * do. For a run about to be evicted, which may have to be put back.
 */
export async function packAhead(value: object): Promise<void> {
  await packOnce(value);
}

function packOnce(value: object): Promise<Packed | null> {
  const packing = packedValues.get(value) ?? pack(value);
  packedValues.set(value, packing);
  return packing;
}

async function toStored(record: RunRecord): Promise<StoredRecord> {
  const { id, revision, value } = record;
  if (typeof value !== "object" || value === null) return record;
  const packed = await packOnce(value);
  return packed === null ? record : { id, revision, ...packed };
}

/** Reads a record back. One that cannot be read has no value, and stays stored. */
async function fromStored(record: StoredRecord): Promise<RunRecord> {
  if (!("packed" in record)) return record;
  const { id, revision, packed, repeats } = record;
  let value: unknown;
  try {
    const bytes = await through(packed, new DecompressionStream("gzip"));
    value = repeats.reduce<unknown>(
      (all, { at, of }) => withAt(all, at, partAt(all, of)),
      JSON.parse(new TextDecoder().decode(bytes)),
    );
  } catch (error) {
    console.warn(`The stored run ${id} cannot be read`, error);
  }
  return { id, revision, value };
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
  let document: unknown = null;
  const records: StoredRecord[] = [];
  await transact(
    "readonly",
    "Stored browser-mode runs cannot be read",
    (tx) => {
      const stored = tx.objectStore(DOCUMENTS).get(STATE_KEY);
      stored.onsuccess = () => {
        document = stored.result ?? null;
      };
      const runs = tx.objectStore(RUNS);
      const cursors = runs.index(REVISION_INDEX).openKeyCursor();
      cursors.onsuccess = () => {
        const cursor = cursors.result;
        if (cursor === null) return;
        const unchanged = known.get(cursor.primaryKey as string);
        if (unchanged?.revision === cursor.key) {
          records.push(unchanged);
        } else {
          const record = runs.get(cursor.primaryKey);
          record.onsuccess = () => {
            records.push(record.result as StoredRecord);
          };
        }
        cursor.continue();
      };
    },
  );
  return { document, runs: await Promise.all(records.map(fromStored)) };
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
  const put = change.put ?? [];
  // Before the transaction, which would commit without waiting for it.
  const records = await Promise.all(put.map(toStored));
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
      for (const record of records) runs.put(record);
      if (change.document !== undefined) {
        documents.put(change.document, STATE_KEY);
      }
      if (change.named !== undefined) keepBytes(documents, change.named);
    },
    // Not for what only deletes, which is never refused: `persistRun` asks
    // whether the run was cancelled right before it evicts another.
    { signal, measure: put.length > 0 || (change.bytes?.size ?? 0) > 0 },
  );
  forgetPacked(put);
}

/** Drops what `pack` made of runs that are stored now. */
function forgetPacked(records: readonly RunRecord[]): void {
  for (const { value } of records) packedValues.delete(value as object);
}

/** A version 1 document taken apart. */
export interface DocumentMigration {
  document: unknown;
  runs: readonly RunRecord[];
  /** Artifacts the runs name; bytes of any other are deleted. */
  named: readonly string[];
}

/**
 * Replaces the stored document by what `convert` makes of it. `convert` answers
 * `null` to leave it alone, which is how a second tab finds that the first has
 * already done the work.
 *
 * It is asked twice, because the runs have to be packed before the transaction
 * that writes them: once for what to write, and in that transaction whether the
 * document is still one to convert. No tab changes such a document in any other
 * way: the builds that did cannot open this database.
 *
 * Bytes no run names are deleted on the way. Version 1 wrote a raster before the
 * document naming it, so a tab closed in between left bytes behind; now both
 * commit together and nothing can.
 */
export async function migrateDocument(
  convert: (document: unknown) => DocumentMigration | null,
): Promise<void> {
  const context =
    "Stored browser-mode runs cannot be moved to their own records";
  let migration: DocumentMigration | null = null;
  const read = (tx: IDBTransaction, answer: (document: unknown) => void) => {
    const stored = tx.objectStore(DOCUMENTS).get(STATE_KEY);
    stored.onsuccess = () => {
      answer(stored.result ?? null);
    };
  };
  await transact("readonly", context, (tx) => {
    read(tx, (document) => {
      migration = convert(document);
    });
  });
  // Assigned in a callback, which the compiler does not follow.
  const next = migration as DocumentMigration | null;
  if (next === null) return;
  const records = await Promise.all(next.runs.map(toStored));
  await transact(
    "readwrite",
    context,
    (tx) => {
      read(tx, (document) => {
        if (convert(document) === null) return;
        const documents = tx.objectStore(DOCUMENTS);
        for (const record of records) tx.objectStore(RUNS).put(record);
        documents.put(next.document, STATE_KEY);
        keepBytes(documents, next.named);
      });
    },
    { measure: true },
  );
  forgetPacked(next.runs);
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
