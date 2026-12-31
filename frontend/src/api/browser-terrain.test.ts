/**
 * The terrain in browser mode, from the import to the run, over the real kernel
 * and the parity fixture. That its levels are the CLI's is
 * `browser-parity.test.ts`'s claim; here it is which terrain a run computes over.
 */

import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { getNodeKernel, kernelSkipReason } from "@/wasm/kernel-node";

vi.mock("@/wasm/kernel", async () => {
  const { getNodeKernel: load } = await import("@/wasm/kernel-node");
  return { getKernel: load, cancelKernel: () => undefined };
});

import { browserBackend } from "./browser-backend";
import {
  clearPersistedState,
  loadTerrainBytes,
  storeTerrain,
} from "./browser-storage";
import * as storage from "./browser-storage";
import type { RunSummary } from "./client";
import { useModelStore } from "@/model/model-store";
import { normalizeModelGeoJSON } from "@/model/normalize";
import { MAX_TERRAIN_BYTES, TERRAIN_CRS } from "@/model/terrain";
import type { GeoJSONFeatureCollection } from "@/model/types";

const FIXTURE = resolve(
  dirname(fileURLToPath(import.meta.url)),
  "../../../backend/internal/standards/modules/testdata/parity/road_terrain",
);
const FILE = {
  fileName: "hill.tif",
  crs: "EPSG:31467",
  data: new Uint8Array(readFileSync(`${FIXTURE}.tif`)),
};
const SPEC = {
  standardId: "rls19-road",
  version: "2019",
  profile: "default",
  params: {},
  receiverMode: "custom",
} as const;

async function read<T>(run: RunSummary, kind: string): Promise<T> {
  const ref = run.artifacts.find((artifact) => artifact.kind === kind);
  return browserBackend.getArtifactContent<T>(ref?.id ?? "");
}

const summaryOf = (run: RunSummary) =>
  read<Record<string, unknown>>(run, "run.result.summary");

async function levels(run: RunSummary): Promise<(number | undefined)[]> {
  const table = await read<{ records: { values: Record<string, number> }[] }>(
    run,
    "run.result.receiver_table_json",
  );
  return table.records.map((record) => record.values["LrDay"]);
}

async function logOf(run: RunSummary): Promise<string> {
  return (await browserBackend.getRunLog(run.id)).lines.join("\n");
}

describe.skipIf(kernelSkipReason() !== null)(
  "a terrain in browser mode",
  () => {
    beforeEach(async () => {
      vi.restoreAllMocks();
      await clearPersistedState();
      const model = normalizeModelGeoJSON(
        JSON.parse(
          readFileSync(`${FIXTURE}.geojson`, "utf8"),
        ) as GeoJSONFeatureCollection,
      );
      useModelStore.setState({
        features: model.features,
        receivers: model.receivers,
        calcArea: null,
        crs: "EPSG:4326",
      });
    });

    it("is what later runs compute over, until it is removed", async () => {
      const flat = await browserBackend.startRun(SPEC);
      expect(await logOf(flat)).toContain("WARNING no terrain model");
      expect(await summaryOf(flat)).not.toHaveProperty("terrain_sha256");

      const terrain = await browserBackend.importTerrain(FILE);
      expect(terrain.info.grid_size).toEqual([60, 60]);
      await expect(browserBackend.getTerrain()).resolves.toEqual(terrain);

      const hilly = await browserBackend.startRun(SPEC);
      expect(await logOf(hilly)).toContain(
        `terrain loaded from hill.tif (EPSG:31467, sha256=${terrain.sha256})`,
      );
      expect(await logOf(hilly)).not.toContain("WARNING");
      expect(await summaryOf(hilly)).toMatchObject({
        terrain_file: "hill.tif",
        terrain_crs: "EPSG:31467",
        terrain_sha256: terrain.sha256,
      });
      expect(await levels(hilly)).not.toEqual(await levels(flat));

      await browserBackend.removeTerrain();
      await expect(browserBackend.getTerrain()).resolves.toBeNull();
      await expect(loadTerrainBytes()).resolves.toBeNull();
      expect(await levels(await browserBackend.startRun(SPEC))).toEqual(
        await levels(flat),
      );
    });

    // Another tab writes the store this one reads and cannot reach its kernel.
    it("is loaded from the store when another tab imported it", async () => {
      const terrain = await browserBackend.importTerrain(FILE);
      const bytes = await loadTerrainBytes();
      const here = await levels(await browserBackend.startRun(SPEC));
      await browserBackend.removeTerrain();
      await browserBackend.startRun(SPEC);

      await storeTerrain({
        value: terrain,
        bytes: bytes ?? new ArrayBuffer(0),
      });

      expect(await levels(await browserBackend.startRun(SPEC))).toEqual(here);
    });

    it("is what an estimate loads too", async () => {
      const terrain = await browserBackend.importTerrain(FILE);
      const bytes = (await loadTerrainBytes()) ?? new ArrayBuffer(0);
      await browserBackend.removeTerrain();
      await browserBackend.startRun(SPEC);
      await storeTerrain({ value: terrain, bytes });
      const loading = vi.spyOn(await getNodeKernel(), "loadTerrain");

      await browserBackend.estimateRun(SPEC);

      expect(loading).toHaveBeenCalledOnce();
    });

    it("stays the one before when a file or its CRS is refused", async () => {
      const terrain = await browserBackend.importTerrain(FILE);

      await expect(
        browserBackend.importTerrain({ ...FILE, data: new Uint8Array(64) }),
      ).rejects.toThrow(/terrain/);
      await expect(
        browserBackend.importTerrain({ ...FILE, crs: "EPSG:3035" }),
      ).rejects.toThrow(/EPSG:3035/);
      await expect(
        browserBackend.importTerrain({
          ...FILE,
          data: new Uint8Array(MAX_TERRAIN_BYTES + 1),
        }),
      ).rejects.toThrow(/50 MB/);

      await expect(browserBackend.getTerrain()).resolves.toEqual(terrain);
      await browserBackend.startRun(SPEC);
    });

    it("stays the one before when the new one cannot be stored", async () => {
      await browserBackend.importTerrain(FILE);
      const before = await levels(await browserBackend.startRun(SPEC));
      vi.spyOn(storage, "storeTerrain").mockRejectedValueOnce(
        new Error("full"),
      );

      // The same file, said to be in the neighbouring zone.
      await expect(
        browserBackend.importTerrain({ ...FILE, crs: "EPSG:31468" }),
      ).rejects.toThrow("full");

      expect(await levels(await browserBackend.startRun(SPEC))).toEqual(before);
    });

    it("refuses a run whose receivers it does not reach, and stores none", async () => {
      await browserBackend.importTerrain({ ...FILE, crs: "EPSG:31468" });
      const before = (await browserBackend.getRuns()).length;

      await expect(browserBackend.startRun(SPEC)).rejects.toThrow(
        /covers none of the 3 receivers.*import it again/,
      );

      expect(await browserBackend.getRuns()).toHaveLength(before);
    });

    it("stops a run when it cannot be read, instead of computing without", async () => {
      await browserBackend.importTerrain(FILE);
      vi.spyOn(storage, "loadTerrain").mockRejectedValue(new Error("blocked"));

      await expect(browserBackend.startRun(SPEC)).rejects.toThrow("blocked");
    });

    it("stops a run it was replaced under while that was prepared", async () => {
      await browserBackend.importTerrain(FILE);
      const kernel = await getNodeKernel();
      const scene = kernel.rls19RoadScene.bind(kernel);
      vi.spyOn(kernel, "rls19RoadScene").mockImplementationOnce(async (req) => {
        const answer = await scene(req);
        await browserBackend.removeTerrain();
        return answer;
      });

      await expect(browserBackend.startRun(SPEC)).rejects.toThrow(
        /terrain was replaced/,
      );
    });

    it("changes only once a run that computes has finished", async () => {
      // jsdom has no Web Locks; this one grants them in turn, as a browser does.
      let queue: Promise<unknown> = Promise.resolve();
      Object.defineProperty(navigator, "locks", {
        value: {
          request: (_name: string, callback: () => Promise<unknown>) => {
            const granted = queue.then(callback);
            queue = granted.catch(() => undefined);
            return granted;
          },
        },
        configurable: true,
      });
      try {
        await browserBackend.importTerrain(FILE);
        const kernel = await getNodeKernel();
        const order: string[] = [];
        const compute = kernel.rls19Road.bind(kernel);
        let importing: Promise<unknown> = Promise.resolve();
        vi.spyOn(kernel, "rls19Road").mockImplementationOnce(async (req) => {
          importing = browserBackend.importTerrain({
            ...FILE,
            crs: "EPSG:31468",
          });
          // Long enough for an import that does not wait.
          await new Promise((done) => setTimeout(done, 50));
          const outputs = await compute(req);
          order.push("computed");
          return outputs;
        });
        const load = kernel.loadTerrain.bind(kernel);
        vi.spyOn(kernel, "loadTerrain").mockImplementation((data, crs) => {
          order.push(`loaded ${crs}`);
          return load(data, crs);
        });

        await browserBackend.startRun(SPEC);
        await importing;

        expect(order).toEqual(["computed", "loaded EPSG:31468"]);
      } finally {
        Reflect.deleteProperty(navigator, "locks");
      }
    });

    it("does not stop a run where the browser blocks storage, but says so", async () => {
      await browserBackend.removeTerrain();
      await browserBackend.startRun(SPEC);
      vi.spyOn(indexedDB, "open").mockImplementation(() => {
        throw new DOMException("blocked", "SecurityError");
      });

      await expect(browserBackend.estimateRun(SPEC)).resolves.toMatchObject({
        available: true,
      });
      // Computed and kept in memory, as before there was a terrain.
      await expect(browserBackend.startRun(SPEC)).rejects.toThrow(
        /could not be stored/,
      );
      const [run] = await browserBackend.getRuns();
      expect(run && (await logOf(run))).toContain(
        "WARNING the browser's storage does not open",
      );
    });

    it("says in the log when the ground is a mean over some receivers", async () => {
      await browserBackend.importTerrain(FILE);
      const { receivers } = useModelStore.getState();
      const [first] = receivers;
      if (first === undefined) throw new Error("the fixture has receivers");
      useModelStore.setState({
        receivers: [
          first,
          {
            ...first,
            id: "far",
            geometry: { type: "Point", coordinates: [9.75, 52.5] },
          },
        ],
      });

      const log = await logOf(await browserBackend.startRun(SPEC));

      expect(log).toContain("rls19_receiver_terrain_samples=1/2");
      expect(log).toContain("WARNING the terrain has no ground height");
    });

    it.each(TERRAIN_CRS)("can be in $id", async ({ id }) => {
      const kernel = await getNodeKernel();
      await expect(kernel.loadTerrain(FILE.data, id)).resolves.toBeDefined();
    });
  },
);
