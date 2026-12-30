/**
 * Whatever a file carries, the Go validator answers about each feature.
 *
 * Its parser refuses a whole document over one `height_m` it cannot read, so
 * one bad building would hide every other finding and name none.
 */

import { beforeAll, describe, expect, it } from "vitest";
import { getNodeKernel } from "@/wasm/kernel-node";
import { normalizeModelGeoJSON } from "./normalize";
import { modelToGeoJSON } from "./to-geojson";
import type { GeoJSONFeature } from "./types";

const ring = [
  [10, 51],
  [10.001, 51],
  [10.001, 51.001],
  [10, 51],
];
const geometries: Record<string, GeoJSONFeature["geometry"]> = {
  building: { type: "Polygon", coordinates: [ring] },
  "ground-zone": { type: "Polygon", coordinates: [ring] },
  "calc-area": { type: "Polygon", coordinates: [ring] },
  barrier: { type: "LineString", coordinates: ring.slice(0, 2) },
  source: { type: "LineString", coordinates: ring.slice(0, 2) },
  receiver: { type: "Point", coordinates: ring[0] },
  window: { type: "Point", coordinates: ring[0] },
};

function feature(
  kind: string,
  properties: Record<string, unknown>,
): GeoJSONFeature {
  return {
    type: "Feature",
    properties: { id: kind, kind, ...properties },
    geometry: geometries[kind] as GeoJSONFeature["geometry"],
  };
}

async function check(...features: GeoJSONFeature[]) {
  const model = normalizeModelGeoJSON({ type: "FeatureCollection", features });
  const answer = await (
    await getNodeKernel()
  ).validateModel(modelToGeoJSON(model), "EPSG:4326");
  expect(answer.unreadable).toBeUndefined();
  return {
    model,
    errors: (answer.report?.errors ?? []).map(
      (e) => `${e.feature_id ?? ""} ${e.code}`,
    ),
  };
}

beforeAll(async () => {
  await getNodeKernel();
});

describe("a file with a height that is no number", () => {
  it("reports that building beside the other findings", async () => {
    const { errors } = await check(
      feature("building", { height_m: "unknown" }),
      feature("source", { surface_type: "asphalt" }),
    );
    expect(errors).toEqual([
      "building building.height.required",
      "source source.rls19.surface_type.invalid",
    ]);
  });

  it.each(["12 m", "0x10", "1e999", "Infinity", true, [8], { value: 8 }])(
    "stays readable for every kind with height_m %j",
    async (height_m) => {
      await check(
        ...Object.keys(geometries).map((kind) =>
          feature(kind, {
            height_m,
            ...(kind === "ground-zone" ? { ground_factor: 0.5 } : {}),
          }),
        ),
      );
    },
  );

  it.each([
    [8, 8],
    ["8", 8],
    [" 8.5 ", 8.5],
    ["1e1", 10],
  ])("keeps the height %j, which the Go parser reads", async (raw, height) => {
    const { model, errors } = await check(
      feature("building", { height_m: raw }),
      // A kind without a height field carries it on as it came.
      feature("source", { height_m: raw }),
    );
    expect(errors).toEqual([]);
    expect(model.features[0]?.heightM).toBe(height);
    expect(model.features[1]?.properties?.["height_m"]).toBe(raw);
  });

  it("leaves a stated 0 for the validator to refuse as one", async () => {
    const { errors } = await check(feature("building", { height_m: 0 }));
    expect(errors).toEqual(["building building.height.invalid"]);
  });
});

describe("other values of the wrong type", () => {
  it.each([5, true, {}, ["line"]])(
    "reports the source_type %j on its source",
    async (source_type) => {
      const { errors } = await check(feature("source", { source_type }));
      expect(errors).toEqual(["source source.type.invalid"]);
    },
  );

  it("names a feature by the id the workspace gave it", async () => {
    // The Go code would spell `true` and `{}` as ids of their own, which no
    // link into the workspace finds.
    const { model, errors } = await check(
      feature("building", { id: true }),
      feature("building", { id: {} }),
    );
    expect(errors).toEqual(
      model.features.map((f) => `${f.id} building.height.required`),
    );
  });

  it("skips a feature whose kind is no string", async () => {
    const { model, errors } = await check(
      feature("building", { height_m: 8 }),
      { ...feature("building", {}), properties: { kind: 5 } },
    );
    expect(errors).toEqual([]);
    expect(model.skipped).toHaveLength(1);
  });
});
