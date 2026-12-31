import { test, expect } from "@playwright/test";
import type { Page } from "@playwright/test";
import { appPath, message, navLink, useLocale, waitForPage } from "./app";

/**
 * Browser-mode runs in a real IndexedDB.
 *
 * The unit tests run against a fake one, which has no quota. Whether evicting a
 * run makes room for another is a fact about the browser: Chromium does not
 * give a transaction the space it frees itself, so code that evicts and stores
 * in one passes every unit test and fails on every full disk.
 *
 * Playwright's browser contexts are private windows, where Chromium keeps
 * IndexedDB in SQLite. An ordinary profile uses LevelDB, which these tests do
 * not see.
 */

/** A road in a calculation area `scale` times 0.006 by 0.003 degrees. */
function sceneOf(scale: number) {
  const [west, east] = [10.501 - 0.003 * scale, 10.501 + 0.003 * scale];
  const [south, north] = [51.5 - 0.0015 * scale, 51.5 + 0.0015 * scale];
  return {
    type: "FeatureCollection",
    features: [
      {
        type: "Feature",
        properties: { kind: "source", source_type: "line" },
        geometry: {
          type: "LineString",
          coordinates: [
            [10.5, 51.5],
            [10.502, 51.5],
          ],
        },
      },
      {
        type: "Feature",
        properties: { kind: "calc-area" },
        geometry: {
          type: "Polygon",
          coordinates: [
            [
              [west, south],
              [east, south],
              [east, north],
              [west, north],
              [west, south],
            ],
          ],
        },
      },
    ],
  };
}

/** What the origin uses beside the rasters, once both runs have moved. */
const OVERHEAD = 90_000;
/** What the run of the scene takes; Chromium's own figure, rounded. */
const RUN = 130_000;
/** Less than that. */
const TOO_LITTLE = 60_000;

/** Sets what the origin of `page` may store. */
async function limitStorage(page: Page, bytes: number): Promise<void> {
  const devtools = await page.context().newCDPSession(page);
  await devtools.send("Storage.overrideQuotaForOrigin", {
    origin: new URL(page.url()).origin,
    quotaSize: bytes,
  });
}

/**
 * Leaves two runs in this browser the way the build before the run records did:
 * database version 1, both in one document, their rasters beside it.
 *
 * Seeded from an empty page of the app's origin, because the app opens the
 * database as soon as it loads. Scripts are source strings: the e2e tsconfig
 * has no DOM lib.
 *
 * `oldest` and `newest` are the sizes of their rasters, `table` that of a table
 * in the document. With `room`, the origin may store that much more. The limit is
 * set before the first write: Chromium remembers for a while how much room it has
 * seen.
 */
async function seedOldRuns(
  page: Page,
  {
    oldest,
    newest,
    table = 0,
    room,
  }: { oldest: number; newest: number; table?: number; room?: number },
): Promise<void> {
  const blank = appPath("/seed");
  await page.route(`**${blank}`, (route) =>
    route.fulfill({ contentType: "text/html", body: "<p>seed</p>" }),
  );
  await page.goto(blank);
  if (room !== undefined) {
    await limitStorage(page, oldest + newest + table + OVERHEAD + room);
  }
  const seed = `new Promise((resolve, reject) => {
    const run = (n) => {
      const id = "run-000" + n;
      const at = "2026-01-0" + n + "T10:00:00.000Z";
      const raster = "artifact-" + id + "-raster-bin";
      return {
        run: {
          id, scenario_id: "default", standard_id: "rls19-road",
          version: "2019", status: "completed", started_at: at,
          finished_at: at, log_path: id + "/run.log",
          artifacts: [{ id: raster, kind: "run.result.raster_binary",
                        path: raster, created_at: at }],
        },
        log: { run_id: id, lines: [] },
        artifacts: { [raster]: { kind: "run.result.raster_binary",
          mimeType: "application/octet-stream", encoding: "binary",
          value: null } },
      };
    };
    // Random, because Chromium compresses what it stores.
    const noise = (size) => {
      const bytes = new Uint8Array(size);
      for (let i = 0; i < bytes.length; i += 65536) {
        crypto.getRandomValues(bytes.subarray(i, i + 65536));
      }
      return bytes.buffer;
    };
    const open = indexedDB.open("aconiq-browser", 1);
    open.onupgradeneeded = () => open.result.createObjectStore("documents");
    open.onerror = () => reject(open.error);
    const write = async () => {
      // Makes Chromium measure the database while it is empty; see below.
      await navigator.storage.estimate();
      const tx = open.result.transaction("documents", "readwrite");
      const store = tx.objectStore("documents");
      const second = run(2);
      second.artifacts["artifact-run-0002-receivers-csv"] = {
        kind: "run.result.receiver_table_csv", mimeType: "text/csv",
        encoding: "text",
        // ASCII only, which takes one byte per character.
        value: new TextDecoder().decode(
          new Uint8Array(noise(${String(table)})).map((b) => b & 127)),
      };
      store.put({ version: 1, state: { runs: [second, run(1)],
        runHighWaterMark: 2 } }, "backend-state");
      store.put(noise(${String(oldest)}), "artifact-bytes:artifact-run-0001-raster-bin");
      store.put(noise(${String(newest)}), "artifact-bytes:artifact-run-0002-raster-bin");
      tx.oncomplete = () => { open.result.close(); resolve(); };
      tx.onabort = () => reject(tx.error);
    };
    open.onsuccess = () => { write().catch(reject); };
  })`;
  // Chromium holds the size of a whole transaction against the quota less what
  // the origin uses. Unless it has a figure for that use, it measures it when the
  // first write asks, while the writes go on, and counts what the still open
  // transaction has written. Measured that late, `table` counted twice and a seed
  // that fits was refused. The estimate above gives it a figure, which it keeps
  // until something commits; that is also why repeating a refused seed is no help.
  await page.evaluate(seed);
}

/** What the database holds: its run ids, and the ids of runs with a raster. */
async function stored(
  page: Page,
): Promise<{ runs: string[]; bytes: string[] }> {
  return page.evaluate(`new Promise((resolve, reject) => {
    const open = indexedDB.open("aconiq-browser");
    open.onerror = () => reject(open.error);
    open.onsuccess = () => {
      const tx = open.result.transaction(["documents", "runs"]);
      const runs = tx.objectStore("runs").getAllKeys();
      const keys = tx.objectStore("documents").getAllKeys();
      tx.oncomplete = () => {
        open.result.close();
        resolve({
          runs: runs.result,
          bytes: keys.result.flatMap((k) => /run-\\d+/.exec(k) ?? []),
        });
      };
    };
  })`);
}

async function importScene(page: Page, scale = 1): Promise<void> {
  await page.goto(appPath("/import"));
  await waitForPage(page);
  await page.setInputFiles('input[type="file"]', {
    name: "scene.geojson",
    mimeType: "application/geo+json",
    buffer: Buffer.from(JSON.stringify(sceneOf(scale))),
  });
  await page.getByRole("button", { name: /^Import \d+ /i }).click();
}

async function startRun(page: Page): Promise<void> {
  await navLink(page, message("en", "nav_run")).click();
  await waitForPage(page);
  await page
    .getByRole("button", { name: message("en", "action_new_run") })
    .click();
  const start = page.getByRole("button", {
    name: message("en", "action_start_run"),
  });
  await expect(start).toBeEnabled({ timeout: 15_000 });
  await start.click();
}

test.describe("Stored runs", () => {
  test("runs of the previous version move to their own records", async ({
    page,
  }) => {
    await useLocale(page, "en");
    await seedOldRuns(page, { oldest: 1000, newest: 1000 });

    await page.goto(appPath("/run"));
    await waitForPage(page);

    for (const id of ["run-0001", "run-0002"]) {
      await expect(page.getByText(id).first()).toBeVisible();
    }
    await expect
      .poll(() => stored(page))
      .toEqual({
        runs: ["run-0001", "run-0002"],
        bytes: ["run-0001", "run-0002"],
      });
  });

  test("a full disk costs the oldest run, not the new one", async ({
    page,
  }) => {
    await useLocale(page, "en");
    await seedOldRuns(page, { oldest: 3e6, newest: 1e6, room: TOO_LITTLE });
    await importScene(page);

    await startRun(page);

    await expect(page.getByRole("dialog")).toBeHidden({ timeout: 15_000 });
    expect(await stored(page)).toEqual({
      runs: ["run-0002", "run-0003"],
      bytes: ["run-0002", "run-0003"],
    });
  });

  test("old runs without room to move get it from the one evicted", async ({
    page,
  }) => {
    await useLocale(page, "en");
    // The table alone is more than the room left, so the runs cannot move until
    // the oldest one's raster is gone.
    await seedOldRuns(page, {
      oldest: 5e6,
      newest: 1000,
      table: 1e6,
      room: TOO_LITTLE,
    });
    await page.goto(appPath("/run"));
    await waitForPage(page);
    await expect(page.getByText("run-0001").first()).toBeVisible();
    expect((await stored(page)).runs).toEqual([]);

    await importScene(page);
    await startRun(page);

    await expect(page.getByRole("dialog")).toBeHidden({ timeout: 15_000 });
    expect(await stored(page)).toEqual({
      runs: ["run-0002", "run-0003"],
      bytes: ["run-0002", "run-0003"],
    });
  });

  test("a run that fits costs no stored run", async ({ page }) => {
    await useLocale(page, "en");
    // Room for one and a half. While the run was stored as it is, Chromium
    // charged nearly three times what it takes now.
    await seedOldRuns(page, { oldest: 3e6, newest: 1e6, room: 1.5 * RUN });
    await importScene(page);

    await startRun(page);

    await expect(page.getByRole("dialog")).toBeHidden({ timeout: 15_000 });
    expect(await stored(page)).toEqual({
      runs: ["run-0001", "run-0002", "run-0003"],
      bytes: ["run-0001", "run-0002", "run-0003"],
    });
  });

  test("a run evicted for one that still does not fit comes back", async ({
    page,
  }) => {
    await useLocale(page, "en");
    // Counts the runs evicted; one that comes back leaves no other trace.
    await page.addInitScript(`{
      globalThis.evicted = 0;
      const remove = IDBObjectStore.prototype.delete;
      IDBObjectStore.prototype.delete = function (key) {
        if (this.name === "runs") globalThis.evicted += 1;
        return remove.call(this, key);
      };
    }`);
    await page.goto(appPath("/import"));
    // The first run takes 2.5 MB and the second 3.6 MB, so evicting the first
    // does not make room for the second, but leaves just enough to put it back.
    await limitStorage(page, 3e6);
    await importScene(page, 5);
    await startRun(page);
    await expect(page.getByRole("dialog")).toBeHidden({ timeout: 15_000 });
    const before = await stored(page);
    expect(before.runs).toEqual(["run-0001"]);

    await importScene(page, 6);
    await startRun(page);

    await expect(
      page.getByText(/could not be stored: the browser's storage quota/),
    ).toBeVisible({ timeout: 15_000 });
    expect(await page.evaluate("globalThis.evicted")).toBe(1);
    expect(await stored(page)).toEqual(before);
  });

  test("a run too large for the disk costs no stored run", async ({ page }) => {
    await useLocale(page, "en");
    await seedOldRuns(page, { oldest: 70_000, newest: 3e6, room: TOO_LITTLE });
    await importScene(page);

    await startRun(page);

    await expect(
      page.getByText(/could not be stored: the browser's storage quota/),
    ).toBeVisible({ timeout: 15_000 });
    expect(await stored(page)).toEqual({
      runs: ["run-0001", "run-0002"],
      bytes: ["run-0001", "run-0002"],
    });
  });
});
