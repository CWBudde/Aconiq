import { beforeEach, describe, expect, it, vi } from "vitest";
import { resetComputeModelCacheForTests } from "./compute-crs";
import type { ModelFeature } from "./types";
import type {
  SplitRoadRequest,
  SplitRoadResponse,
  TransformRequest,
  TransformResponse,
} from "@/wasm/types";
import {
  isTaggedOneway,
  splitLanePrefill,
  splitRoadFeature,
} from "./split-road";

function road(
  coordinates: [number, number][],
  properties: Record<string, unknown> = {},
): ModelFeature {
  return {
    id: "road-1",
    kind: "source",
    sourceType: "line",
    properties,
    geometry: { type: "LineString", coordinates },
  };
}

/**
 * A kernel that answers the split the way `roadsplit` shapes it, ±1.75 off a
 * line along x, and a projection that multiplies by 1000 going out of 4326
 * and divides coming back, so a move in either direction is seen on sight.
 */
function fakeBackend() {
  const split: SplitRoadRequest[] = [];
  const transforms: TransformRequest[] = [];
  return {
    split,
    transforms,
    backend: {
      splitRoad: vi.fn((req: SplitRoadRequest): Promise<SplitRoadResponse> => {
        split.push(req);
        const id = (req.feature as { id: string }).id;
        const half = (suffix: string, y: number, lanes: number) => ({
          type: "Feature" as const,
          id: `${id}-${suffix}`,
          properties: {
            id: `${id}-${suffix}`,
            kind: "source",
            source_type: "line",
            lane_count: lanes,
            split_from: id,
            review_status: "proposed",
          },
          geometry: {
            type: "LineString" as const,
            coordinates:
              suffix === "forward"
                ? [
                    [0, y],
                    [1000, y],
                  ]
                : [
                    [1000, y],
                    [0, y],
                  ],
          },
        });
        return Promise.resolve({
          features: [
            half("forward", -1750, req.forward_lanes),
            half("backward", 1750, req.backward_lanes),
          ],
        });
      }),
      transformCoordinates: vi.fn(
        (req: TransformRequest): Promise<TransformResponse> => {
          transforms.push(req);
          const geographic = req.source_crs === "EPSG:4326";
          return Promise.resolve({
            source_crs: req.source_crs,
            target_crs: geographic ? "EPSG:25832" : req.target_crs,
            applied: true,
            coordinates: req.coordinates.map((v) =>
              geographic ? v * 1000 : v / 1000,
            ),
          });
        },
      ),
    },
  };
}

beforeEach(() => {
  resetComputeModelCacheForTests();
});

describe("splitRoadFeature", () => {
  it("splits in the compute CRS and moves both roads back into the store's", async () => {
    const { split, transforms, backend } = fakeBackend();

    const features = await splitRoadFeature(
      backend,
      {
        features: [
          road(
            [
              [9.7, 52.3],
              [9.71, 52.3],
            ],
            { traffic_day_pkw: 900 },
          ),
        ],
        receivers: [],
        calcArea: null,
        crs: "EPSG:4326",
      },
      "road-1",
      { forwardLanes: 2, backwardLanes: 1, forwardShare: 0.6 },
    );

    expect(split).toHaveLength(1);
    expect(split[0]).toMatchObject({
      crs: "EPSG:25832",
      forward_lanes: 2,
      backward_lanes: 1,
      forward_share: 0.6,
    });
    // The road went out projected, with its properties.
    expect(split[0]?.feature).toMatchObject({
      id: "road-1",
      properties: { kind: "source", source_type: "line", traffic_day_pkw: 900 },
      geometry: {
        coordinates: [
          [9700, 52300],
          [9710, 52300],
        ],
      },
    });
    expect(transforms.at(-1)).toMatchObject({
      source_crs: "EPSG:25832",
      target_crs: "EPSG:4326",
    });

    expect(features.map((f) => f.id)).toEqual([
      "road-1-forward",
      "road-1-backward",
    ]);
    expect(features[0]).toMatchObject({
      kind: "source",
      sourceType: "line",
      properties: { lane_count: 2, split_from: "road-1" },
      geometry: {
        coordinates: [
          [0, -1.75],
          [1, -1.75],
        ],
      },
    });
    expect(features[0]?.properties).not.toHaveProperty("kind");
    expect(features[1]?.properties?.["lane_count"]).toBe(1);
  });

  it("leaves a metric workspace's answer where it is", async () => {
    const { backend } = fakeBackend();
    backend.transformCoordinates.mockImplementation((req) =>
      Promise.resolve({
        source_crs: req.source_crs,
        target_crs: req.source_crs,
        applied: false,
        coordinates: req.coordinates,
      }),
    );

    const features = await splitRoadFeature(
      backend,
      {
        features: [
          road([
            [0, 0],
            [1000, 0],
          ]),
        ],
        receivers: [],
        calcArea: null,
        crs: "EPSG:25832",
      },
      "road-1",
      { forwardLanes: 1, backwardLanes: 1, forwardShare: 0.5 },
    );

    expect(features[1]?.geometry.coordinates).toEqual([
      [1000, 1750],
      [0, 1750],
    ]);
  });

  it("refuses an answer naming an id the model already holds", async () => {
    const { backend } = fakeBackend();
    backend.transformCoordinates.mockImplementation((req) =>
      Promise.resolve({
        source_crs: req.source_crs,
        target_crs: req.source_crs,
        applied: false,
        coordinates: req.coordinates,
      }),
    );

    await expect(
      splitRoadFeature(
        backend,
        {
          features: [
            road([
              [0, 0],
              [1000, 0],
            ]),
            {
              ...road([
                [0, 5],
                [10, 5],
              ]),
              id: "road-1-backward",
            },
          ],
          receivers: [],
          calcArea: null,
          crs: "EPSG:25832",
        },
        "road-1",
        { forwardLanes: 1, backwardLanes: 1, forwardShare: 0.5 },
      ),
    ).rejects.toThrow('already holds a feature "road-1-backward"');
  });

  it("passes the kernel's refusal through", async () => {
    const { backend } = fakeBackend();
    backend.splitRoad.mockRejectedValueOnce(
      new Error("split road: roadsplit: forward_lanes must be >= 1"),
    );
    await expect(
      splitRoadFeature(
        backend,
        {
          features: [
            road([
              [0, 0],
              [1000, 0],
            ]),
          ],
          receivers: [],
          calcArea: null,
          crs: "EPSG:25832",
        },
        "road-1",
        { forwardLanes: 0, backwardLanes: 1, forwardShare: 0.5 },
      ),
    ).rejects.toThrow("roadsplit");
  });
});

describe("splitLanePrefill", () => {
  it.each([
    [{ osm_lanes_forward: 2, osm_lanes_backward: 1, osm_lanes: 4 }, 2, 1],
    [{ osm_lanes: 4 }, 2, 2],
    [{ osm_lanes: 3 }, 2, 2],
    [{ osm_lanes: 1 }, 1, 1],
    [{ osm_lanes: 1.5 }, 1, 1],
    [{}, 1, 1],
  ])("%o opens with %i forward and %i backward", (props, fwd, bwd) => {
    expect(splitLanePrefill(road([], props))).toEqual({
      forward: fwd,
      backward: bwd,
    });
  });
});

describe("isTaggedOneway", () => {
  it.each([
    ["yes", true],
    ["-1", true],
    ["no", false],
    [undefined, false],
  ])("osm_oneway %s → %s", (value, want) => {
    expect(
      isTaggedOneway(
        road([], value === undefined ? {} : { osm_oneway: value }),
      ),
    ).toBe(want);
  });
});
