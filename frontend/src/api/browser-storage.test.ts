import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  BrowserStorageError,
  clearPersistedState,
  commitChange,
  isBrowserStorageError,
  loadArtifactBytes,
  loadContents,
  migrateDocument,
  OPEN_TIMEOUT_MS,
} from "./browser-storage";
import {
  freshIndexedDB,
  openAsVersion1,
  seedVersion1Store,
  storedBytesIDs,
} from "./browser-storage-testing";

const record = (id: string, revision = "1", value: unknown = { id }) => ({
  id,
  revision,
  value,
});
const bytes = (n: number) => new Uint8Array([n]).buffer;
const quota = () => new DOMException("quota", "QuotaExceededError");

async function runIDs(): Promise<string[]> {
  return (await loadContents()).runs.map((run) => run.id).sort();
}

describe("browser storage", () => {
  beforeEach(freshIndexedDB);

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it("holds nothing at first", async () => {
    await expect(loadContents()).resolves.toEqual({ document: null, runs: [] });
  });

  it("stores the document, runs and bytes of one change", async () => {
    await commitChange({
      document: { n: 1 },
      put: [record("a"), record("b")],
      bytes: new Map([["raster-a", bytes(7)]]),
    });

    const contents = await loadContents();
    expect(contents.document).toEqual({ n: 1 });
    expect(contents.runs).toHaveLength(2);
    expect(contents.runs).toContainEqual(record("a"));
    const read = await loadArtifactBytes("raster-a");
    expect(new Uint8Array(read as ArrayBuffer)).toEqual(new Uint8Array([7]));
    await expect(loadArtifactBytes("absent")).resolves.toBeNull();
  });

  it("writes the one run it is given and leaves the others alone", async () => {
    await commitChange({ document: { n: 1 }, put: [record("a"), record("b")] });
    const put = vi.spyOn(IDBObjectStore.prototype, "put");

    await commitChange({ put: [record("b", "2")] });

    expect(put.mock.calls).toEqual([[record("b", "2")]]);
    const contents = await loadContents();
    expect(contents.document).toEqual({ n: 1 });
    expect(contents.runs).toContainEqual(record("a"));
    expect(contents.runs).toContainEqual(record("b", "2"));
  });

  it("reads only the runs that changed since the records it is given", async () => {
    await commitChange({ put: [record("a"), record("b"), record("c")] });
    const known = new Map(
      (await loadContents()).runs.map((run) => [run.id, run]),
    );
    await commitChange({
      put: [record("b", "2"), record("d")],
      remove: ["c"],
    });
    const get = vi.spyOn(IDBObjectStore.prototype, "get");

    const { runs } = await loadContents(known);

    expect(runs.map((run) => run.id).sort()).toEqual(["a", "b", "d"]);
    expect(runs).toContainEqual(record("b", "2"));
    // The very object, not a copy read again.
    expect(runs).toContain(known.get("a"));
    expect(get.mock.calls.map(([key]) => key).sort()).toEqual([
      "b",
      "backend-state",
      "d",
    ]);
  });

  it("removes runs and the bytes given up with them", async () => {
    await commitChange({
      put: [record("a"), record("b")],
      bytes: new Map([
        ["raster-a", bytes(1)],
        ["raster-b", bytes(2)],
      ]),
    });

    await commitChange({ remove: ["a"], forget: ["raster-a", "never-stored"] });

    await expect(runIDs()).resolves.toEqual(["b"]);
    await expect(storedBytesIDs()).resolves.toEqual(["raster-b"]);
  });

  it("clears runs, document and bytes", async () => {
    await commitChange({
      document: {},
      put: [record("a")],
      bytes: new Map([["raster-a", bytes(1)]]),
    });
    await clearPersistedState();
    await expect(loadContents()).resolves.toEqual({ document: null, runs: [] });
    await expect(storedBytesIDs()).resolves.toEqual([]);
  });

  it("reads back a stored typed-array view as a buffer", async () => {
    const view = new Uint8Array([1, 2, 3, 4]);
    await commitChange({
      bytes: new Map([["view", view as unknown as ArrayBuffer]]),
    });
    const read = await loadArtifactBytes("view");
    expect(new Uint8Array(read as ArrayBuffer)).toEqual(view);
  });

  describe("a change that fails", () => {
    /** One stored run, and a change that would replace everything. */
    async function seedAndChange() {
      await commitChange({ document: { n: 1 }, put: [record("a")] });
      return {
        document: { n: 2 },
        put: [record("b")],
        bytes: new Map([["raster-b", bytes(1)]]),
        remove: ["a"],
      };
    }
    async function expectUntouched() {
      vi.restoreAllMocks();
      await expect(runIDs()).resolves.toEqual(["a"]);
      expect((await loadContents()).document).toEqual({ n: 1 });
      await expect(storedBytesIDs()).resolves.toEqual([]);
    }

    it("reports a quota failure as such and stores no part of it", async () => {
      const change = await seedAndChange();
      // eslint-disable-next-line @typescript-eslint/unbound-method -- only ever invoked through `.call(this, ...)` below
      const put = IDBObjectStore.prototype.put;
      vi.spyOn(IDBObjectStore.prototype, "put").mockImplementation(function (
        this: IDBObjectStore,
        ...args
      ) {
        // The bytes and the run go in; the document does not fit.
        if (args[1] === "backend-state") throw quota();
        return put.call(this, ...args);
      });

      const failure = await commitChange(change).catch((e: unknown) => e);

      expect(isBrowserStorageError(failure, "quota")).toBe(true);
      expect((failure as BrowserStorageError).message).toMatch(/quota/);
      await expectUntouched();
    });

    it("reports a quota failure raised at commit, after every put succeeded", async () => {
      const change = await seedAndChange();
      // eslint-disable-next-line @typescript-eslint/unbound-method -- only ever invoked through `.call(this, ...)` below
      const put = IDBObjectStore.prototype.put;
      vi.spyOn(IDBObjectStore.prototype, "put").mockImplementation(function (
        this: IDBObjectStore,
        ...args
      ) {
        const request = put.call(this, ...args);
        if (args[1] === "backend-state") {
          const tx = this.transaction;
          request.addEventListener("success", () => {
            Object.defineProperty(tx, "error", { get: quota });
            tx.abort();
          });
        }
        return request;
      });
      const failure = await commitChange(change).catch((e: unknown) => e);
      expect(isBrowserStorageError(failure, "quota")).toBe(true);
      await expectUntouched();
    });

    it("rolls back when the signal aborts, before or during the write", async () => {
      const change = await seedAndChange();
      await expect(
        commitChange(change, AbortSignal.abort()),
      ).rejects.toBeInstanceOf(BrowserStorageError);

      const controller = new AbortController();
      // eslint-disable-next-line @typescript-eslint/unbound-method -- only ever invoked through `.call(this, ...)` below
      const put = IDBObjectStore.prototype.put;
      vi.spyOn(IDBObjectStore.prototype, "put").mockImplementation(function (
        this: IDBObjectStore,
        ...args
      ) {
        const request = put.call(this, ...args);
        request.addEventListener("success", () => {
          controller.abort();
        });
        return request;
      });
      await expect(
        commitChange(change, controller.signal),
      ).rejects.toBeInstanceOf(BrowserStorageError);
      await expectUntouched();
    });
  });

  describe("a version 1 database", () => {
    const old = { version: 1 };
    const moved = {
      document: { version: 2 },
      runs: [record("a"), record("b")],
      named: ["raster-a"],
    };

    it("is upgraded without touching what it holds", async () => {
      await seedVersion1Store(old, { "raster-a": bytes(1) });
      await expect(loadContents()).resolves.toEqual({
        document: old,
        runs: [],
      });
      await expect(storedBytesIDs()).resolves.toEqual(["raster-a"]);
    });

    it("loses rasters on the upgrade when no document can name them", async () => {
      // A tab closed during the very first run: the raster was in, the
      // document was not, and so there is nothing to convert later.
      await seedVersion1Store(null, { "raster-orphan": bytes(2) });
      await expect(loadContents()).resolves.toEqual({
        document: null,
        runs: [],
      });
      await expect(storedBytesIDs()).resolves.toEqual([]);
    });

    it("has its document replaced by runs, and unnamed bytes deleted", async () => {
      await seedVersion1Store(old, {
        "raster-a": bytes(1),
        "raster-orphan": bytes(2),
      });
      const convert = vi.fn(() => moved);

      await migrateDocument(convert);

      expect(convert).toHaveBeenCalledExactlyOnceWith(old);
      expect((await loadContents()).document).toEqual(moved.document);
      await expect(runIDs()).resolves.toEqual(["a", "b"]);
      await expect(storedBytesIDs()).resolves.toEqual(["raster-a"]);
    });

    it("stays as it is when the conversion declines or fails", async () => {
      await seedVersion1Store(old, { "raster-orphan": bytes(2) });
      await migrateDocument(() => null);
      vi.spyOn(IDBObjectStore.prototype, "put").mockImplementation(() => {
        throw quota();
      });
      await expect(migrateDocument(() => moved)).rejects.toBeInstanceOf(
        BrowserStorageError,
      );
      vi.restoreAllMocks();

      await expect(loadContents()).resolves.toEqual({
        document: old,
        runs: [],
      });
      await expect(storedBytesIDs()).resolves.toEqual(["raster-orphan"]);
    });

    it("can no longer be opened by the build that wrote it", async () => {
      // What keeps a tab left open across the update from writing its document
      // over the records.
      await seedVersion1Store(old);
      await loadContents();
      await expect(openAsVersion1()).rejects.toThrow("VersionError");
    });
  });

  describe("while another tab holds the old version open", () => {
    async function holdOpen(): Promise<IDBDatabase> {
      await seedVersion1Store({ version: 1 });
      return new Promise((resolve) => {
        const request = indexedDB.open("aconiq-browser", 1);
        request.onsuccess = () => {
          resolve(request.result);
        };
      });
    }

    it("waits for it", async () => {
      const other = await holdOpen();
      setTimeout(() => {
        other.close();
      }, 30);
      await expect(loadContents()).resolves.toMatchObject({
        document: { version: 1 },
      });
    });

    it("gives up in the end", async () => {
      const other = await holdOpen();
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
      const failure = loadContents().catch((e: unknown) => e);
      await vi.waitFor(() => {
        expect(vi.getTimerCount()).toBeGreaterThan(0);
        vi.advanceTimersByTime(OPEN_TIMEOUT_MS);
      });
      vi.useRealTimers();
      expect(isBrowserStorageError(await failure, "unavailable")).toBe(true);

      // The next open queues behind the first and is told nothing at all.
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
      const next = loadContents().catch((e: unknown) => e);
      vi.advanceTimersByTime(OPEN_TIMEOUT_MS);
      vi.useRealTimers();
      expect(isBrowserStorageError(await next, "unavailable")).toBe(true);
      other.close();
    });
  });

  it("rejects every operation with `unavailable` where IndexedDB is missing", async () => {
    vi.stubGlobal("indexedDB", undefined);
    for (const operation of [
      () => loadContents(),
      () => commitChange({}),
      () => migrateDocument(() => null),
      () => loadArtifactBytes("a"),
      () => clearPersistedState(),
    ]) {
      // The call itself must not throw — only the promise may reject —
      // because callers `await` inside try/catch blocks written for that.
      const promise = operation();
      expect(promise).toBeInstanceOf(Promise);
      const failure = await promise.catch((error: unknown) => error);
      expect(isBrowserStorageError(failure, "unavailable")).toBe(true);
    }
  });

  it("classifies an open failure as `unavailable`", async () => {
    vi.stubGlobal("indexedDB", {
      open: () => {
        throw new Error("blocked by policy");
      },
    });
    const failure = await loadContents().catch((error: unknown) => error);
    expect(isBrowserStorageError(failure, "unavailable")).toBe(true);
    expect((failure as BrowserStorageError).message).toMatch(
      /blocked by policy/,
    );
  });

  it("isBrowserStorageError matches by reason when one is given", () => {
    const error = new BrowserStorageError("corrupt", "bad");
    expect(isBrowserStorageError(error)).toBe(true);
    expect(isBrowserStorageError(error, "corrupt")).toBe(true);
    expect(isBrowserStorageError(error, "quota")).toBe(false);
    expect(isBrowserStorageError(new Error("bad"))).toBe(false);
  });
});
