import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  BrowserStorageError,
  clearPersistedState,
  commitChange,
  isBrowserStorageError,
  loadArtifactBytes,
  loadContents,
  loadTerrain,
  MEASURE_TIMEOUT_MS,
  migrateDocument,
  MIN_PACKED_BYTES,
  packAhead,
  OPEN_TIMEOUT_MS,
  storeTerrain,
} from "./browser-storage";
import {
  freshIndexedDB,
  openAsVersion,
  seedVersion1Store,
  seedVersion2Store,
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

  describe("a large run", () => {
    /** Digits, which shrink to less than half, as a run does. */
    const large = (id: string) =>
      record(id, "1", {
        id,
        table: Array.from({ length: 20_000 }, (_, i) => Math.sin(i)),
      });
    /** The records as they lie in the store. */
    async function rawRuns(): Promise<Record<string, unknown>[]> {
      const get = vi.spyOn(IDBObjectStore.prototype, "get");
      await loadContents();
      const requests = get.mock.results.map(
        (result) => (result.value as IDBRequest).result as unknown,
      );
      get.mockRestore();
      return requests.filter(
        (value): value is Record<string, unknown> =>
          typeof value === "object" && value !== null && "revision" in value,
      );
    }

    it("is stored packed, and read back as it was", async () => {
      await commitChange({ put: [large("a"), record("b")] });

      const [a, b] = await rawRuns();
      expect(Object.keys(a ?? {}).sort()).toEqual([
        "id",
        "packed",
        "repeats",
        "revision",
      ]);
      const size = (a?.["packed"] as ArrayBuffer).byteLength;
      expect(size).toBeGreaterThanOrEqual(MIN_PACKED_BYTES);
      expect(size).toBeLessThan(JSON.stringify(large("a").value).length / 2);
      expect(b).toEqual(record("b"));
      expect((await loadContents()).runs).toEqual([large("a"), record("b")]);
    });

    it("holds what repeats in it once, and still does when read back", async () => {
      // As an exported run does, whose report holds its receiver table.
      const table = large("a").value;
      const exported = (id: string, reports: number) => {
        const report = { value: { receiver_table: table } };
        const reported = Array.from({ length: reports }, (_, i) => [
          `report-${String(i)}`,
          { ...report, value: { ...report.value } },
        ]);
        return record(id, "1", {
          artifacts: {
            table: { value: table },
            ...(Object.fromEntries(reported) as object),
          },
        });
      };
      await commitChange({ put: [exported("a", 0), exported("b", 3)] });

      const sizes = (await rawRuns()).map(
        (run) => (run["packed"] as ArrayBuffer).byteLength,
      );
      expect((sizes[1] ?? 0) - (sizes[0] ?? 0)).toBeLessThan(500);
      const [, b] = (await loadContents()).runs;
      expect(b).toEqual(exported("b", 3));
      const { artifacts } = b?.value as {
        artifacts: Record<string, { value: Record<string, unknown> }>;
      };
      expect(artifacts["report-2"]?.value["receiver_table"]).toBe(
        artifacts["table"]?.value,
      );
    });

    it("stays as it is when packing would make it a small one", async () => {
      // Chromium does not give back the space of a small record in time.
      const run = record("a", "1", { text: "0".repeat(10 * MIN_PACKED_BYTES) });
      await commitChange({ put: [run] });
      await expect(rawRuns()).resolves.toEqual([run]);
    });

    it("stays as it is where the browser cannot compress", async () => {
      vi.stubGlobal("CompressionStream", undefined);
      await commitChange({ put: [large("a")] });
      await expect(rawRuns()).resolves.toEqual([large("a")]);
    });

    it("is packed once, ahead of the first write if asked", async () => {
      const run = large("a");
      const compress = vi.fn();
      vi.stubGlobal(
        "CompressionStream",
        class extends CompressionStream {
          constructor(format: CompressionFormat) {
            super(format);
            compress();
          }
        },
      );
      const put = vi
        .spyOn(IDBObjectStore.prototype, "put")
        .mockImplementation(() => {
          throw quota();
        });
      await packAhead(run.value as object);
      expect(compress).toHaveBeenCalledOnce();
      await expect(commitChange({ put: [run] })).rejects.toThrow(/quota/);
      put.mockRestore();
      await commitChange({ put: [{ ...run, revision: "2" }] });
      expect(compress).toHaveBeenCalledOnce();
      await expect(runIDs()).resolves.toEqual(["a"]);
    });

    it("has no value when it is damaged, and hides no other", async () => {
      vi.spyOn(console, "warn").mockImplementation(() => undefined);
      const damaged = { id: "a", revision: "1", packed: bytes(1), repeats: [] };
      await commitChange({ put: [damaged as never, record("b")] });
      expect((await loadContents()).runs).toEqual([
        { id: "a", revision: "1", value: undefined },
        record("b"),
      ]);
    });

    it("of an older build is read as it is, and locks that build out", async () => {
      await seedVersion2Store([large("a")]);
      expect((await loadContents()).runs).toEqual([large("a")]);
      await expect(openAsVersion(2)).rejects.toThrow("VersionError");
    });

    it("is packed when it moves out of a version 1 document", async () => {
      await seedVersion1Store({ version: 1 });
      await migrateDocument((document) =>
        (document as { version: number }).version === 1
          ? { document: { version: 2 }, runs: [large("a")], named: [] }
          : null,
      );
      expect(Object.keys((await rawRuns())[0] ?? {})).toContain("packed");
      expect((await loadContents()).runs).toEqual([large("a")]);
    });
  });

  describe("before it stores a run", () => {
    /** Replaces the browser's answer to how much is stored. */
    function stubEstimate(estimate: () => Promise<unknown>) {
      const spy = vi.fn(estimate);
      vi.stubGlobal(
        "navigator",
        Object.create(navigator, { storage: { value: { estimate: spy } } }),
      );
      return spy;
    }
    const change = {
      put: [record("a")],
      bytes: new Map([["raster-a", bytes(1)]]),
    };

    it("has the browser measure, and only then opens the transaction", async () => {
      const steps: string[] = [];
      stubEstimate(() => {
        steps.push("measure");
        return Promise.resolve({});
      });
      // eslint-disable-next-line @typescript-eslint/unbound-method -- only ever invoked through `.call(this, ...)` below
      const transaction = IDBDatabase.prototype.transaction;
      vi.spyOn(IDBDatabase.prototype, "transaction").mockImplementation(
        function (this: IDBDatabase, ...args) {
          if (args[1] === "readwrite") steps.push("write");
          return transaction.call(this, ...args);
        },
      );

      await commitChange({ put: [record("a")] });
      expect(steps).toEqual(["measure", "write"]);
      await commitChange({ bytes: change.bytes });
      expect(steps.splice(0)).toEqual(["measure", "write", "measure", "write"]);

      await seedVersion1Store({ version: 1 });
      steps.length = 0;
      await migrateDocument(() => ({ document: {}, runs: [], named: [] }));
      expect(steps).toEqual(["measure", "write"]);
    });

    it("does not wait for that to delete, or to store anything else", async () => {
      const estimate = stubEstimate(() => Promise.resolve({}));
      await commitChange({ document: {}, remove: ["a"], forget: ["raster-a"] });
      await storeTerrain({ value: "terrain", bytes: bytes(1) });
      await expect(loadTerrain()).resolves.toBe("terrain");
      await loadContents();
      expect(estimate).not.toHaveBeenCalled();
    });

    it.each([
      ["has no storage manager", undefined],
      ["has one that cannot measure", {}],
      [
        "fails to measure",
        { estimate: () => Promise.reject(new Error("no estimate")) },
      ],
      [
        "throws",
        {
          estimate: () => {
            throw new Error("no estimate");
          },
        },
      ],
    ])("stores all the same where the browser %s", async (_, value) => {
      vi.stubGlobal(
        "navigator",
        Object.create(navigator, { storage: { value } }),
      );
      await commitChange(change);
      await expect(runIDs()).resolves.toEqual(["a"]);
      await expect(storedBytesIDs()).resolves.toEqual(["raster-a"]);
    });

    it("waits only so long for an answer", async () => {
      const estimate = stubEstimate(() => new Promise(() => undefined));
      // The store itself goes on by `setImmediate`, which stays real.
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
      const goOn = async () => {
        for (let i = 0; i < 50; i++) await new Promise(setImmediate);
      };
      const written = vi.fn();
      const write = commitChange(change).then(written);
      await goOn();
      expect(estimate).toHaveBeenCalledOnce();
      vi.advanceTimersByTime(MEASURE_TIMEOUT_MS - 1);
      await goOn();
      expect(written).not.toHaveBeenCalled();
      vi.advanceTimersByTime(1);
      await write;
      vi.useRealTimers();
      await expect(runIDs()).resolves.toEqual(["a"]);
    });

    it("stores nothing when it is cancelled while the browser measures", async () => {
      const controller = new AbortController();
      stubEstimate(() => {
        controller.abort();
        return Promise.resolve({});
      });
      const put = vi.spyOn(IDBObjectStore.prototype, "put");
      await expect(
        commitChange(change, controller.signal),
      ).rejects.toBeInstanceOf(BrowserStorageError);
      expect(put).not.toHaveBeenCalled();
      await expect(runIDs()).resolves.toEqual([]);
      await expect(storedBytesIDs()).resolves.toEqual([]);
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

      // For what to write, and in the write whether it is still to be done.
      expect(convert.mock.calls).toEqual([[old], [old]]);
      expect((await loadContents()).document).toEqual(moved.document);
      await expect(runIDs()).resolves.toEqual(["a", "b"]);
      await expect(storedBytesIDs()).resolves.toEqual(["raster-a"]);
    });

    it("is left to the tab that converts it between the two questions", async () => {
      await seedVersion1Store(old);
      const convert = vi
        .fn<() => typeof moved | null>()
        .mockReturnValueOnce(moved)
        .mockReturnValueOnce(null);
      await migrateDocument(convert);
      await expect(loadContents()).resolves.toEqual({
        document: old,
        runs: [],
      });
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
      await expect(openAsVersion(1)).rejects.toThrow("VersionError");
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
