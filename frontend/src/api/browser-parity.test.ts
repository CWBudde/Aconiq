// Browser-CLI parity, layer 2: does browser mode build the same scene out of a
// model that the CLI builds?
//
// kernel-parity.test.ts already settles that the WASM build computes what the
// native build computes, over the whole CI-safe acceptance suite. So a failure
// here can only mean the model → scene translation drifted — which is where the
// defects have actually been. buildBuildings dropped every MultiPolygon
// building and PolygonCentroid ignored polygon holes; both survived a full
// name-level parity suite, and both are encoded in the fixtures below. So did a
// third: browser mode handed lon/lat straight to the kernel, which measures
// distance with math.Hypot, so every propagation distance in a geographic model
// fell under the minimum-distance clamp — tens of dB, with nothing to see. That
// one is `road_geographic`, and the x/y comparison below is what makes it
// visible.
//
// The scene is read by the kernel now (`rls19RoadScene`), through the function
// `aconiq run` calls, so what these can still catch is the browser handing it
// another model, or the compute another scene. Only `getKernel` is mocked, so
// startRun itself runs for real against the real kernel.
//
// The fixtures and goldens belong to the Go tree — see
// backend/internal/standards/modules/parity_golden_test.go, which writes them through the
// CLI's own extraction. `just update-golden` regenerates them.

import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getNodeKernel, kernelSkipReason } from "@/wasm/kernel-node";

// Hoisted: vi.mock is lifted above the imports, so the factory cannot close
// over anything declared with const/let at module scope.
vi.mock("@/wasm/kernel", async () => {
  const { getNodeKernel: load } = await import("@/wasm/kernel-node");
  return { getKernel: load };
});

import {
  browserBackend,
  overpassWayToFeature,
  resetBrowserBackendForTests,
  setReceiverTransportForTests,
} from "./browser-backend";
import { clearPersistedState } from "./browser-storage";
import type { RunSummary } from "./client";
import { resolveComputeModel } from "@/model/compute-crs";
import {
  gridShape,
  gridSizingFromParams,
  resolveGridExtent,
} from "@/model/grid-estimate";
import { useModelStore } from "@/model/model-store";
import { normalizeModelGeoJSON } from "@/model/normalize";
import type {
  GeoJSONFeatureCollection,
  ModelFeature,
  ModelReceiver,
  Position,
} from "@/model/types";

// Resolved through node:path rather than `new URL(rel, import.meta.url)`: Vite
// rewrites that idiom at transform time into a served `/@fs/...` URL, which
// fileURLToPath then refuses.
const PARITY_DIR = resolve(
  dirname(fileURLToPath(import.meta.url)),
  "../../../backend/internal/standards/modules/testdata/parity",
);

const skipReason = kernelSkipReason();

/**
 * parityRunParams in parity_golden_test.go. Every value is stated rather than
 * defaulted on both sides, because a default that differs between the targets is
 * exactly what this test exists to catch.
 */
const RUN_PARAMS: Record<string, string> = {
  surface_type: "SMA",
  speed_pkw_kph: "100",
  speed_lkw1_kph: "80",
  speed_lkw2_kph: "70",
  speed_krad_kph: "100",
  gradient_percent: "0",
  traffic_day_pkw: "900",
  traffic_day_lkw1: "40",
  traffic_day_lkw2: "60",
  traffic_day_krad: "10",
  traffic_night_pkw: "200",
  traffic_night_lkw1: "10",
  traffic_night_lkw2: "20",
  traffic_night_krad: "2",
  segment_length_m: "5",
  min_distance_m: "3",
  receiver_height_m: "4",
  grid_resolution_m: "10",
  grid_padding_m: "50",
};

/**
 * `parityFixtures` in parity_golden_test.go, project CRS and all.
 *
 * The CRS is not decoration. Some of these fixtures are authored in EPSG:25832
 * and some in EPSG:4326, and a browser that assumed 4326 for all would not
 * refuse the metric ones: `road_building_barrier` holds coordinates like
 * `[-60, 0]` and `[60, 12]`, which are perfectly good lon/lat, so it would
 * project them into UTM zone 31 and compute a scene 10,000 km wide.
 */
const FIXTURES = [
  { name: "road_building_barrier", crs: "EPSG:25832" },
  { name: "parking_building", crs: "EPSG:25832" },
  { name: "road_geographic", crs: "EPSG:4326" },
  { name: "road_elevated", crs: "EPSG:25832" },
  { name: "road_terrain", crs: "EPSG:4326", terrainCRS: "EPSG:31467" },
  { name: "road_directional", crs: "EPSG:4326" },
] as const satisfies { name: string; crs: string; terrainCRS?: string }[];

interface ReceiverSnapshot {
  id: string;
  x: number;
  y: number;
  height_m: number;
  lr_day: number;
  lr_night: number;
}

interface ReceiverTable {
  records: {
    id: string;
    x: number;
    y: number;
    values: Record<string, number | undefined>;
  }[];
}

function parityFile(name: string): string {
  return readFileSync(resolve(PARITY_DIR, name), "utf8");
}

/**
 * The frontend normalizer accepts only source/building/barrier — receivers live
 * in their own store rather than in the feature list — so they are lifted out of
 * the same GeoJSON here, in file order. The ids come from the feature-level
 * `id`, which is what the CLI's normalizer also resolves them to, so the two
 * targets name the same points identically.
 */
function receiversFrom(collection: GeoJSONFeatureCollection): ModelReceiver[] {
  const receivers: ModelReceiver[] = [];

  for (const feature of collection.features) {
    if (feature.properties["kind"] !== "receiver") continue;
    if (feature.geometry.type !== "Point") continue;

    receivers.push({
      id: String(feature.id),
      heightM: Number(feature.properties["height_m"]),
      geometry: {
        type: "Point",
        coordinates: feature.geometry.coordinates as Position,
      },
    });
  }

  return receivers;
}

function round6(value: number): number {
  return Math.round(value * 1e6) / 1e6;
}

describe.skipIf(skipReason !== null)("browser run path vs. CLI goldens", () => {
  beforeEach(async () => {
    await clearPersistedState();
    resetBrowserBackendForTests();
    useModelStore.setState({
      features: [],
      receivers: [],
      calcArea: null,
      crs: "EPSG:4326",
    });
  });

  it("loads the kernel through the mocked production entry point", async () => {
    const { getKernel } = await import("@/wasm/kernel");
    await expect(getKernel()).resolves.toBe(await getNodeKernel());
  });

  it.each(FIXTURES)("$name", async (fixture) => {
    const { name, crs } = fixture;
    if ("terrainCRS" in fixture) {
      await browserBackend.importTerrain({
        fileName: `${name}.tif`,
        crs: fixture.terrainCRS,
        // The kernel takes this realm's Uint8Array, which a Buffer is not.
        data: new Uint8Array(readFileSync(resolve(PARITY_DIR, `${name}.tif`))),
      });
    }

    const collection = JSON.parse(
      parityFile(`${name}.geojson`),
    ) as GeoJSONFeatureCollection;
    const expected = JSON.parse(parityFile(`${name}.golden.json`)) as {
      receivers: ReceiverSnapshot[];
    };

    const { features, skipped } = normalizeModelGeoJSON(collection);

    // A silently skipped source or building would make the browser compute a
    // smaller scene and the comparison would then be measuring the wrong thing.
    // Receivers are read rather than skipped now, so nothing is exempt.
    expect(skipped).toEqual([]);

    useModelStore.setState({
      features,
      receivers: receiversFrom(collection),
      calcArea: null,
      crs,
    });

    const run = await browserBackend.startRun({
      standardId: "rls19-road",
      version: "2019",
      profile: "default",
      params: RUN_PARAMS,
      receiverMode: "custom",
    });

    expect(run.status).toBe("completed");

    const { lines } = await browserBackend.getRunLog(run.id);
    expect(
      lines.some((line) => line.includes("WARNING no terrain model")),
    ).toBe(name === "road_elevated");

    const tableArtifact = run.artifacts.find(
      (artifact) => artifact.kind === "run.result.receiver_table_json",
    );
    expect(tableArtifact).toBeDefined();

    const table = await browserBackend.getArtifactContent<ReceiverTable>(
      tableArtifact?.id ?? "",
    );

    expect(table.records).toHaveLength(expected.receivers.length);

    // Row for row, in order: both targets keep the receivers in model order —
    // see the ordering test below. Comparing in order is the stricter claim, and
    // it is free now that the orders agree.
    const byID = new Map(table.records.map((record) => [record.id, record]));
    expect(table.records.map((record) => record.id)).toEqual(
      expected.receivers.map((receiver) => receiver.id),
    );

    for (const want of expected.receivers) {
      const record = byID.get(want.id);
      expect(record, `no browser record for receiver ${want.id}`).toBeDefined();

      // The coordinates, not only the levels.
      //
      // They were not compared before, and that is the second reason a whole
      // class of defect was invisible here: a browser computing in degrees
      // wrote degrees into its receiver table, the CLI wrote metres into its
      // golden, and nothing looked. On a geographic fixture the difference is
      // six orders of magnitude.
      //
      // 1e-6 is the goldens' own rounding, not a tolerance: both targets run
      // the same transform over the same coordinates through the same kernel,
      // so an agreement looser than that would mean they had taken different
      // routes there.
      expect(
        Math.abs(round6(record?.x ?? NaN) - want.x),
        `receiver ${want.id} x`,
      ).toBeLessThanOrEqual(1e-6);
      expect(
        Math.abs(round6(record?.y ?? NaN) - want.y),
        `receiver ${want.id} y`,
      ).toBeLessThanOrEqual(1e-6);

      expect(
        Math.abs(round6(record?.values["LrDay"] ?? NaN) - want.lr_day),
      ).toBeLessThanOrEqual(1e-6);
      expect(
        Math.abs(round6(record?.values["LrNight"] ?? NaN) - want.lr_night),
      ).toBeLessThanOrEqual(1e-6);
    }
  });

  // The geographic fixture is the only one that can see a target computing in
  // degrees, so what it proves has to be stated rather than left implicit in a
  // level comparison: the run really was projected, and the run says so.
  it("projects a geographic model into the zone the CLI would pick", async () => {
    const collection = JSON.parse(
      parityFile("road_geographic.geojson"),
    ) as GeoJSONFeatureCollection;

    useModelStore.setState({
      features: normalizeModelGeoJSON(collection).features,
      receivers: receiversFrom(collection),
      calcArea: null,
      crs: "EPSG:4326",
    });

    const run = await browserBackend.startRun({
      standardId: "rls19-road",
      version: "2019",
      profile: "default",
      params: RUN_PARAMS,
      receiverMode: "custom",
    });

    const summaryRef = run.artifacts.find(
      (artifact) => artifact.kind === "run.result.summary",
    );
    await expect(
      browserBackend.getArtifactContent(summaryRef?.id ?? ""),
    ).resolves.toMatchObject({
      project_crs: "EPSG:4326",
      compute_crs: "EPSG:25832",
    });

    const tableRef = run.artifacts.find(
      (artifact) => artifact.kind === "run.result.receiver_table_json",
    );
    const table = await browserBackend.getArtifactContent<ReceiverTable>(
      tableRef?.id ?? "",
    );

    // Eastings and northings, not longitudes and latitudes — the same check
    // TestGeographicFixtureIsActuallyProjected makes on the Go side.
    for (const record of table.records) {
      expect(record.x).toBeGreaterThan(400_000);
      expect(record.x).toBeLessThan(700_000);
      expect(record.y).toBeGreaterThan(5_000_000);
      expect(record.y).toBeLessThan(6_500_000);
    }
  });

  // A model already in metres must run through exactly the code it ran through
  // before: projecting one would move every coordinate for nothing.
  it("leaves a model already in a metric CRS where it is", async () => {
    const collection = JSON.parse(
      parityFile("road_building_barrier.geojson"),
    ) as GeoJSONFeatureCollection;

    useModelStore.setState({
      features: normalizeModelGeoJSON(collection).features,
      receivers: receiversFrom(collection),
      calcArea: null,
      crs: "EPSG:25832",
    });

    const run = await browserBackend.startRun({
      standardId: "rls19-road",
      version: "2019",
      profile: "default",
      params: RUN_PARAMS,
      receiverMode: "custom",
    });

    const summaryRef = run.artifacts.find(
      (artifact) => artifact.kind === "run.result.summary",
    );
    await expect(
      browserBackend.getArtifactContent(summaryRef?.id ?? ""),
    ).resolves.toMatchObject({
      project_crs: "EPSG:25832",
      compute_crs: "EPSG:25832",
    });
  });

  // Browser mode refuses a site the CLI refuses, in the CLI's own words. The
  // refusal is `geo.ComputeCRSForGeographic`'s, carried across verbatim.
  it("refuses a geographic model outside the supported UTM zones", async () => {
    useModelStore.setState({
      features: [
        {
          id: "road",
          kind: "source",
          sourceType: "line",
          properties: {},
          geometry: {
            type: "LineString",
            // Manhattan: UTM zone 18, which the ETRS89 table does not carry.
            coordinates: [
              [-74.0, 40.7],
              [-73.99, 40.7],
            ],
          },
        },
      ],
      receivers: [
        {
          id: "R1",
          heightM: 4,
          geometry: { type: "Point", coordinates: [-73.995, 40.701] },
        },
      ],
      calcArea: null,
      crs: "EPSG:4326",
    });

    await expect(
      browserBackend.startRun({
        standardId: "rls19-road",
        version: "2019",
        profile: "default",
        params: RUN_PARAMS,
        receiverMode: "custom",
      }),
    ).rejects.toThrow(/zones 31-34/);
  });

  // Found by the comparison above: in `custom` receiver mode browser mode used
  // to sort the receivers by id while the CLI kept them in model order
  // (extractExplicitReceivers walks model.Features). The levels agreed receiver
  // for receiver, so it was never a computation defect — but the receiver
  // table's row order is what `output_hash` is computed over, so the same model
  // hashed differently in the two targets.
  //
  // Model order won, and the browser dropped its sort. The CLI is the primary
  // artifact and its archived runs are the ones a permit application may rest
  // on; moving its order would move its goldens and count as a breaking change
  // to a normative module's output under docs/policies/releases.md. The cost is
  // paid on the browser side: a run already in IndexedDB keeps its old rows and
  // its old hash, and re-running the same model now produces a different hash
  // than that stored run. `PERSISTED_STATE_VERSION` deliberately did not move —
  // the stored bytes still parse, and discarding a user's model over a row order
  // would be the larger harm.
  //
  // The fixture is the one whose two orders genuinely differed before: sorted by
  // id it reads rec-far, rec-near, and in model order rec-near, rec-far.
  it("orders the receiver table in model order, as the CLI does", async () => {
    const collection = JSON.parse(
      parityFile("road_building_barrier.geojson"),
    ) as GeoJSONFeatureCollection;
    const golden = JSON.parse(
      parityFile("road_building_barrier.golden.json"),
    ) as { receivers: ReceiverSnapshot[] };

    useModelStore.setState({
      features: normalizeModelGeoJSON(collection).features,
      receivers: receiversFrom(collection),
      calcArea: null,
      crs: "EPSG:25832",
    });

    const run = await browserBackend.startRun({
      standardId: "rls19-road",
      version: "2019",
      profile: "default",
      params: RUN_PARAMS,
      receiverMode: "custom",
    });

    const artifact = run.artifacts.find(
      (entry) => entry.kind === "run.result.receiver_table_json",
    );
    const table = await browserBackend.getArtifactContent<ReceiverTable>(
      artifact?.id ?? "",
    );

    const browserOrder = table.records.map((record) => record.id);
    const cliOrder = golden.receivers.map((receiver) => receiver.id);

    expect(browserOrder).toEqual(cliOrder);
    // Agreement by accident would prove nothing: assert the old behaviour really
    // is gone, rather than that this fixture happens to sort into model order.
    expect(browserOrder).not.toEqual(
      [...cliOrder].sort((a, b) => a.localeCompare(b)),
    );
  });

  // `lane_count` moves the source line, and the move is the kernel's
  // (`RoadSource.EffectiveCenterline`, Bild 6): two lanes put it 1.75 m to the
  // right of the line's direction, as `aconiq run` does. A road along +x with
  // `lane_count` 2 must therefore compute what the same road drawn 1.75 m
  // further south computes without one — at every receiver, on both sides.
  it("offsets a two-lane road by 1.75 m, as the CLI does", async () => {
    const levelsFor = async (
      y: number,
      laneCount: number | undefined,
    ): Promise<ReceiverTable["records"]> => {
      await clearPersistedState();
      resetBrowserBackendForTests();
      useModelStore.setState({
        features: [
          {
            id: "road",
            kind: "source",
            sourceType: "line",
            properties:
              laneCount === undefined ? {} : { lane_count: laneCount },
            geometry: {
              type: "LineString",
              coordinates: [
                [-200, y],
                [200, y],
              ],
            },
          },
        ],
        receivers: [
          {
            id: "north",
            heightM: 4,
            geometry: { type: "Point", coordinates: [10, 25] },
          },
          {
            id: "south",
            heightM: 4,
            geometry: { type: "Point", coordinates: [-10, -25] },
          },
        ],
        calcArea: null,
        crs: "EPSG:25832",
      });
      const run = await browserBackend.startRun({
        standardId: "rls19-road",
        version: "2019",
        profile: "default",
        params: RUN_PARAMS,
        receiverMode: "custom",
      });
      expect(run.status).toBe("completed");
      const artifact = run.artifacts.find(
        (entry) => entry.kind === "run.result.receiver_table_json",
      );
      const table = await browserBackend.getArtifactContent<ReceiverTable>(
        artifact?.id ?? "",
      );
      return table.records;
    };

    const laned = await levelsFor(0, 2);
    const shifted = await levelsFor(-1.75, undefined);
    const axis = await levelsFor(0, undefined);

    expect(laned).toHaveLength(2);
    for (const [index, record] of laned.entries()) {
      const want = shifted[index];
      for (const key of ["LrDay", "LrNight"]) {
        expect(
          Math.abs((record.values[key] ?? NaN) - (want?.values[key] ?? NaN)),
          `${record.id} ${key}`,
        ).toBeLessThanOrEqual(1e-9);
      }
    }
    // And the offset really moved something: the south receiver is nearer.
    expect(laned[1]?.values["LrDay"]).toBeGreaterThan(
      axis[1]?.values["LrDay"] ?? Infinity,
    );
    expect(laned[0]?.values["LrDay"]).toBeLessThan(
      axis[0]?.values["LrDay"] ?? -Infinity,
    );
  });

  // The CLI refuses a fractional lane count before it computes anything
  // (`resolveRLS19LaneCount`); so does the browser, in the same words.
  it("refuses a lane_count the CLI refuses", async () => {
    useModelStore.setState({
      features: [
        {
          id: "road",
          kind: "source",
          sourceType: "line",
          properties: { lane_count: 1.5 },
          geometry: {
            type: "LineString",
            coordinates: [
              [-200, 0],
              [200, 0],
            ],
          },
        },
      ],
      receivers: [
        {
          id: "R1",
          heightM: 4,
          geometry: { type: "Point", coordinates: [0, 25] },
        },
      ],
      calcArea: null,
      crs: "EPSG:25832",
    });

    await expect(
      browserBackend.startRun({
        standardId: "rls19-road",
        version: "2019",
        profile: "default",
        params: RUN_PARAMS,
        receiverMode: "custom",
      }),
    ).rejects.toThrow("lane_count must be an integer >= 1");
  });
});

// The CLI's TestGridReceiversInsideABuildingAreNoDataInTheRaster, on the
// browser path: the same 11x11 grid over [0,100]², the same block [20,80]²
// around the same courtyard [40,60]², so both targets are held to the same
// sixteen cells. The facade and the courtyard edge carry receivers, and the
// rule for them — not masked — is the one only the shared Go function states.
describe.skipIf(skipReason !== null)(
  "browser grid run masks receivers inside a building",
  () => {
    beforeEach(async () => {
      await clearPersistedState();
      resetBrowserBackendForTests();
    });

    it("writes them as nodata in the raster and keeps them in the table", async () => {
      const collection: GeoJSONFeatureCollection = {
        type: "FeatureCollection",
        features: [
          {
            type: "Feature",
            id: "road",
            properties: { kind: "source", source_type: "line" },
            geometry: {
              type: "LineString",
              coordinates: [
                [-100, -40],
                [200, -40],
              ],
            },
          },
          {
            type: "Feature",
            id: "block",
            properties: { kind: "building", height_m: 12 },
            geometry: {
              type: "Polygon",
              coordinates: [
                [
                  [20, 20],
                  [80, 20],
                  [80, 80],
                  [20, 80],
                  [20, 20],
                ],
                [
                  [40, 40],
                  [60, 40],
                  [60, 60],
                  [40, 60],
                  [40, 40],
                ],
              ],
            },
          },
        ],
      };

      const { features, skipped } = normalizeModelGeoJSON(collection);
      expect(skipped).toEqual([]);

      useModelStore.setState({
        features,
        receivers: [],
        calcArea: {
          id: "area",
          geometry: {
            type: "Polygon",
            coordinates: [
              [
                [0, 0],
                [100, 0],
                [100, 100],
                [0, 100],
                [0, 0],
              ],
            ],
          },
        },
        crs: "EPSG:25832",
      });

      const run = await browserBackend.startRun({
        standardId: "rls19-road",
        version: "2019",
        profile: "default",
        params: { ...RUN_PARAMS, grid_padding_m: "0" },
        receiverMode: "auto-grid",
      });
      expect(run.status).toBe("completed");

      const artifactOf = (kind: string) =>
        run.artifacts.find((artifact) => artifact.kind === kind)?.id ?? "";

      const table = await browserBackend.getArtifactContent<ReceiverTable>(
        artifactOf("run.result.receiver_table_json"),
      );
      expect(table.records).toHaveLength(11 * 11);

      const values = new Float64Array(
        await browserBackend.getArtifactBytes(
          artifactOf("run.result.raster_binary"),
        ),
      );
      const cells = table.records.length;

      let masked = 0;
      table.records.forEach((record, i) => {
        const inBlock =
          record.x > 20 && record.x < 80 && record.y > 20 && record.y < 80;
        const inCourtyard =
          record.x >= 40 && record.x <= 60 && record.y >= 40 && record.y <= 60;
        const wantMasked = inBlock && !inCourtyard;
        if (wantMasked) masked++;

        const day = record.values["LrDay"];
        const night = record.values["LrNight"];
        // Computed either way: the mask is the raster's business only.
        expect(Number.isFinite(day), `receiver ${record.id} LrDay`).toBe(true);

        expect(values[i], `LrDay cell of ${record.id}`).toBe(
          wantMasked ? -9999 : day,
        );
        expect(values[cells + i], `LrNight cell of ${record.id}`).toBe(
          wantMasked ? -9999 : night,
        );
      });

      expect(masked).toBe(16);

      const summary = await browserBackend.getArtifactContent<
        Record<string, unknown>
      >(artifactOf("run.result.summary"));
      expect(summary).toMatchObject({
        grid_width: 11,
        grid_height: 11,
        receiver_count: 121,
        grid_masked_cells: 16,
      });

      // run.log says it too, in the words the CLI's run.log uses.
      const log = await browserBackend.getRunLog(run.id);
      expect(
        log.lines.some((line) => line.includes(" grid_masked_cells=16 (")),
      ).toBe(true);
    });
  },
);

// A grid run sends the kernel six numbers instead of one object per receiver,
// and gets indicators back instead of an echo of every receiver. It must be
// the same run: the receiver-list path is the reference, and the run is sent
// down both. A resolution of 7.7 m makes every coordinate past cell (0,0) an
// inexact product, which is where the kernel's expansion and the browser's
// naming of the receivers could disagree by an ulp — and the hash, the table
// and the raster would all say so.
describe.skipIf(skipReason !== null)(
  "a grid run sent as a descriptor is the run sent as a receiver list",
  () => {
    async function runWith(transport: "grid" | "json") {
      await clearPersistedState();
      resetBrowserBackendForTests();
      setReceiverTransportForTests(transport);

      const collection: GeoJSONFeatureCollection = {
        type: "FeatureCollection",
        features: [
          {
            type: "Feature",
            id: "road",
            properties: { kind: "source", source_type: "line" },
            geometry: {
              type: "LineString",
              coordinates: [
                [412_300, 5_800_010],
                [412_460, 5_800_030],
              ],
            },
          },
          {
            type: "Feature",
            id: "block",
            properties: { kind: "building", height_m: 12 },
            geometry: {
              type: "Polygon",
              coordinates: [
                [
                  [412_360, 5_800_050],
                  [412_400, 5_800_050],
                  [412_400, 5_800_090],
                  [412_360, 5_800_090],
                  [412_360, 5_800_050],
                ],
              ],
            },
          },
        ],
      };
      const { features, skipped } = normalizeModelGeoJSON(collection);
      expect(skipped).toEqual([]);
      useModelStore.setState({
        features,
        receivers: [],
        calcArea: null,
        crs: "EPSG:25832",
      });

      const run = await browserBackend.startRun({
        standardId: "rls19-road",
        version: "2019",
        profile: "default",
        params: { ...RUN_PARAMS, grid_resolution_m: "7.7" },
        receiverMode: "auto-grid",
      });
      expect(run.status).toBe("completed");

      const artifactOf = (kind: string) =>
        run.artifacts.find((artifact) => artifact.kind === kind)?.id ?? "";

      return {
        summary: await browserBackend.getArtifactContent<
          Record<string, unknown>
        >(artifactOf("run.result.summary")),
        table: await browserBackend.getArtifactContent<unknown>(
          artifactOf("run.result.receiver_table_json"),
        ),
        csv: await browserBackend.getArtifactContent<unknown>(
          artifactOf("run.result.receiver_table_csv"),
        ),
        raster: new Uint8Array(
          await browserBackend.getArtifactBytes(
            artifactOf("run.result.raster_binary"),
          ),
        ),
        hashLine: (await browserBackend.getRunLog(run.id)).lines.find((line) =>
          line.includes(" output_hash="),
        ),
      };
    }

    it("answers with the same output_hash, table and raster", async () => {
      const listed = await runWith("json");
      const described = await runWith("grid");

      expect(described.summary["output_hash"]).toBe(
        listed.summary["output_hash"],
      );
      expect(described.hashLine?.split(" output_hash=")[1]).toBe(
        listed.hashLine?.split(" output_hash=")[1],
      );
      expect(described.table).toEqual(listed.table);
      expect(described.csv).toEqual(listed.csv);
      expect(described.raster).toEqual(listed.raster);
      expect(described.summary["grid_masked_cells"]).toBe(
        listed.summary["grid_masked_cells"],
      );
      // The comparison is worth nothing over an empty or unmasked run.
      expect(described.summary["receiver_count"]).toBeGreaterThan(100);
      expect(described.summary["grid_masked_cells"]).toBeGreaterThan(0);
    });
  },
);

// A model imported from OSM holds the railways beside the roads, and an RLS-19
// run must not compute a track as a road with the run's traffic defaults. The
// kernel's `reviewSources` names the rail sources (`roadrail.RLS19LeftOut`,
// which `aconiq run` asks too); the browser leaves them out, and its summary
// and log count them under the CLI's keys.
describe.skipIf(skipReason !== null)(
  "browser RLS-19 run over an OSM railway",
  () => {
    const highway = overpassWayToFeature({
      type: "way",
      id: 1,
      tags: { highway: "residential" },
      geometry: [
        { lon: 9.73, lat: 52.37 },
        { lon: 9.732, lat: 52.37 },
      ],
    });
    const railway = overpassWayToFeature({
      type: "way",
      id: 2,
      tags: { railway: "rail" },
      geometry: [
        { lon: 9.73, lat: 52.3705 },
        { lon: 9.732, lat: 52.3705 },
      ],
    });
    const receiver: ModelReceiver = {
      id: "R1",
      heightM: 4,
      geometry: { type: "Point", coordinates: [9.731, 52.3703] },
    };

    beforeEach(async () => {
      await clearPersistedState();
      resetBrowserBackendForTests();
    });

    async function runOver(
      ways: GeoJSONFeatureCollection["features"],
    ): Promise<{
      summary: Record<string, unknown>;
      table: ReceiverTable;
      log: string[];
    }> {
      useModelStore.setState({
        features: normalizeModelGeoJSON({
          type: "FeatureCollection",
          features: ways,
        }).features,
        receivers: [receiver],
        calcArea: null,
        crs: "EPSG:4326",
      });

      const run = await browserBackend.startRun({
        standardId: "rls19-road",
        version: "2019",
        profile: "default",
        params: RUN_PARAMS,
        receiverMode: "custom",
      });
      const artifactOf = (kind: string) =>
        run.artifacts.find((artifact) => artifact.kind === kind)?.id ?? "";

      return {
        summary: await browserBackend.getArtifactContent<
          Record<string, unknown>
        >(artifactOf("run.result.summary")),
        table: await browserBackend.getArtifactContent<ReceiverTable>(
          artifactOf("run.result.receiver_table_json"),
        ),
        log: (await browserBackend.getRunLog(run.id)).lines,
      };
    }

    it("leaves the railway out and computes the road alone", async () => {
      if (highway === null || railway === null) {
        throw new Error("the OSM ways did not map to features");
      }
      expect(railway.properties["railway"]).toBe("rail");

      const mixed = await runOver([highway, railway]);
      const road = await runOver([highway]);

      expect(mixed.table.records.map((record) => record.values)).toEqual(
        road.table.records.map((record) => record.values),
      );
      expect(mixed.summary).toMatchObject({
        source_count: 1,
        left_out_source_count: 1,
      });
      expect(road.summary).not.toHaveProperty("left_out_source_count");
      expect(
        mixed.log.some((line) =>
          line.endsWith(" rls19_left_out_sources=1 ids=osm-way-2"),
        ),
      ).toBe(true);
      expect(
        road.log.some((line) => line.includes("rls19_left_out_sources")),
      ).toBe(false);
    });

    it("refuses a way tagged as both road and rail, in the CLI's words", async () => {
      if (highway === null) {
        throw new Error("the OSM way did not map to a feature");
      }

      await expect(
        runOver([
          {
            ...highway,
            properties: { ...highway.properties, railway: "tram" },
          },
        ]),
      ).rejects.toThrow(
        /carries road data \("highway"\) and rail data \("railway"\)/,
      );
    });
  },
);

// `rls19_directional_sources` holds a road's lines, which `aconiq run` computes
// instead of its geometry. `road_directional` above compares the levels; here
// is the grid over those lines, the metric workspace, and the railway beside.
describe.skipIf(skipReason !== null)(
  "browser RLS-19 run over directional sources",
  () => {
    beforeEach(async () => {
      await clearPersistedState();
      resetBrowserBackendForTests();
    });

    function fixture(): GeoJSONFeatureCollection {
      return JSON.parse(
        parityFile("road_directional.geojson"),
      ) as GeoJSONFeatureCollection;
    }

    async function artifactsOf(run: RunSummary) {
      const contentOf = (kind: string) =>
        browserBackend.getArtifactContent<unknown>(
          run.artifacts.find((artifact) => artifact.kind === kind)?.id ?? "",
        );
      return {
        summary: (await contentOf("run.result.summary")) as Record<
          string,
          unknown
        >,
        table: (await contentOf(
          "run.result.receiver_table_json",
        )) as ReceiverTable,
        log: (await browserBackend.getRunLog(run.id)).lines,
      };
    }

    async function runOver(
      features: ModelFeature[],
      receivers: ModelReceiver[],
      crs: string,
    ) {
      useModelStore.setState({ features, receivers, calcArea: null, crs });
      return artifactsOf(
        await browserBackend.startRun({
          standardId: "rls19-road",
          version: "2019",
          profile: "default",
          params: RUN_PARAMS,
          receiverMode: receivers.length === 0 ? "auto-grid" : "custom",
        }),
      );
    }

    it("lays the automatic grid the CLI lays, and previews it", async () => {
      const want = JSON.parse(
        parityFile("road_directional.grid.golden.json"),
      ) as {
        compute_crs: string;
        origin_x: number;
        origin_y: number;
        resolution_m: number;
        width: number;
        height: number;
      };
      const { features, receivers } = normalizeModelGeoJSON(fixture());
      // The receivers stay in the model: they count towards its centre, and so
      // towards the zone, whichever points the run computes.
      useModelStore.setState({
        features,
        receivers,
        calcArea: null,
        crs: "EPSG:4326",
      });
      const run = await artifactsOf(
        await browserBackend.startRun({
          standardId: "rls19-road",
          version: "2019",
          profile: "default",
          params: RUN_PARAMS,
          receiverMode: "auto-grid",
        }),
      );

      expect(run.summary).toMatchObject({
        compute_crs: want.compute_crs,
        grid_width: want.width,
        grid_height: want.height,
      });
      const first = run.table.records[0];
      const last = run.table.records.at(-1);
      expect(Math.abs((first?.x ?? NaN) - want.origin_x)).toBeLessThan(2e-6);
      expect(Math.abs((first?.y ?? NaN) - want.origin_y)).toBeLessThan(2e-6);
      expect((last?.x ?? NaN) - (first?.x ?? NaN)).toBeCloseTo(
        (want.width - 1) * want.resolution_m,
        6,
      );

      // The dialog's preview, over the projection the run reuses.
      const projected = await resolveComputeModel(await getNodeKernel(), {
        features,
        receivers,
        calcArea: null,
        crs: "EPSG:4326",
      });
      const extent = resolveGridExtent(projected);
      if (extent === null) throw new Error("the preview has no extent");
      const shape = gridShape(extent, gridSizingFromParams(RUN_PARAMS));
      expect(shape).toMatchObject({ width: want.width, height: want.height });
      expect(shape?.originX).toBe(first?.x);
      expect(shape?.originY).toBe(first?.y);
    });

    it("computes a metric workspace and moves no coordinate", async () => {
      const { features, receivers } = normalizeModelGeoJSON(fixture());
      const workspace = { features, receivers, calcArea: null };
      const kernel = await getNodeKernel();
      const metric = await resolveComputeModel(kernel, {
        ...workspace,
        crs: "EPSG:4326",
      });
      const geographic = await runOver(features, receivers, "EPSG:4326");

      const again = await resolveComputeModel(kernel, {
        features: metric.features,
        receivers: metric.receivers,
        calcArea: null,
        crs: "EPSG:25832",
      });
      expect(again.features).toBe(metric.features);
      expect(again.receivers).toBe(metric.receivers);

      const run = await runOver(
        metric.features,
        metric.receivers,
        "EPSG:25832",
      );
      expect(run.summary).toMatchObject({
        project_crs: "EPSG:25832",
        compute_crs: "EPSG:25832",
        source_count: 3,
      });
      expect(run.table.records).toEqual(geographic.table.records);
    });

    it("refuses a list that is none, in the run's words", async () => {
      const { features, receivers } = normalizeModelGeoJSON(fixture());

      await expect(
        runOver(
          features.map((feature) => ({
            ...feature,
            properties: { rls19_directional_sources: [] },
          })),
          receivers,
          "EPSG:4326",
        ),
      ).rejects.toThrow(
        /"rls19_directional_sources" must be a non-empty array/,
      );
    });

    it("leaves out a railway that carries track features", async () => {
      const { features, receivers } = normalizeModelGeoJSON(fixture());
      const railway: ModelFeature = {
        id: "tram",
        kind: "source",
        sourceType: "line",
        properties: {
          schall03_track_features: [
            { kind: "haltestelle", x: 11.999, y: 52.3525 },
          ],
        },
        geometry: {
          type: "LineString",
          coordinates: [
            [11.9985, 52.3525],
            [12.0005, 52.3525],
          ],
        },
      };

      const mixed = await runOver(
        [...features, railway],
        receivers,
        "EPSG:4326",
      );
      const roads = await runOver(features, receivers, "EPSG:4326");

      expect(mixed.table.records).toEqual(roads.table.records);
      expect(mixed.summary).toMatchObject({
        source_count: 3,
        left_out_source_count: 1,
      });
      expect(
        mixed.log.some((line) =>
          line.endsWith(" rls19_left_out_sources=1 ids=tram"),
        ),
      ).toBe(true);

      // Nor does the automatic grid reach out to it.
      const gridOver = async (sources: ModelFeature[]) => {
        const { summary } = await runOver(sources, [], "EPSG:4326");
        return [summary["grid_width"], summary["grid_height"]];
      };
      expect(await gridOver([...features, railway])).toEqual(
        await gridOver(features),
      );
    });
  },
);

if (skipReason !== null) {
  describe("browser run path vs. CLI goldens", () => {
    it.skip(`skipped: ${skipReason}`, () => {
      // Recorded so the skip carries its reason into the runner output.
    });
  });
}
