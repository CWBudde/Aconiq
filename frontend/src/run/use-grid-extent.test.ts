import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { getNodeKernel } from "@/wasm/kernel-node";
import type {
  SourceExtentRequest,
  SourceExtentResponse,
  TransformRequest,
  TransformResponse,
} from "@/wasm/types";
import {
  resetComputeModelCacheForTests,
  resolveComputeModel,
} from "@/model/compute-crs";
import { useModelStore } from "@/model/model-store";
import {
  getFeatureBBox,
  gridExtentFrom,
  type GridExtent,
} from "@/model/grid-estimate";
import { featuresToGeoJSON } from "@/model/to-geojson";
import type { CalcArea, ModelFeature, Position } from "@/model/types";
import { useGridExtent } from "./use-grid-extent";

/**
 * The run dialog's extent, which is the run's extent.
 *
 * The projection itself is `compute-crs.test.ts`'s business; the fake here
 * doubles every ordinate, which is enough to tell "the hook projected" from
 * "the hook counted degrees". What this file pins is which states the dialog
 * can be shown and that a geographic model never reaches the arithmetic
 * unprojected.
 */
const projection = vi.hoisted(() => {
  const doubled = (req: TransformRequest): Promise<TransformResponse> =>
    Promise.resolve({
      source_crs: req.source_crs,
      target_crs: "EPSG:25832",
      applied: true,
      coordinates: req.coordinates.map((value) => value * 2),
    });

  const value: {
    canReproject: boolean;
    requests: TransformRequest[];
    respond: (req: TransformRequest) => Promise<TransformResponse>;
    readonly doubled: (req: TransformRequest) => Promise<TransformResponse>;
  } = { canReproject: true, requests: [], respond: doubled, doubled };
  return value;
});

vi.mock("@/api/backend", () => ({
  backend: {
    get capabilities() {
      return {
        kind: "browser",
        canReprojectForDisplay: projection.canReproject,
      };
    },
    transformCoordinates: (req: TransformRequest) => {
      projection.requests.push(req);
      return projection.respond(req);
    },
  },
}));

/**
 * The validation Worker's kernel, which answers where an RLS-19 run's sources
 * lie. It is the real one from disk, with each question on record and a way to
 * hold an answer back.
 */
const extents = vi.hoisted(() => {
  type Ask = (req: SourceExtentRequest) => Promise<SourceExtentResponse>;
  const value: {
    requests: SourceExtentRequest[];
    respond: ((ask: Ask) => Ask) | null;
  } = { requests: [], respond: null };
  return value;
});

vi.mock("@/wasm/validation-kernel", async () => {
  const actual = await import("@/wasm/validation-kernel-node");
  return {
    ...actual,
    rls19SourceExtentWithKernel: (req: SourceExtentRequest) => {
      extents.requests.push(req);
      const ask = actual.rls19SourceExtentWithKernel;
      return (extents.respond?.(ask) ?? ask)(req);
    },
  };
});

const ROAD: ModelFeature = {
  id: "road",
  kind: "source",
  sourceType: "line",
  properties: {},
  geometry: {
    type: "LineString",
    coordinates: [
      [0, 0],
      [100, 50],
    ],
  },
};

const AREA: CalcArea = {
  id: "calc-area",
  geometry: {
    type: "Polygon",
    coordinates: [
      [
        [0, 0],
        [10, 0],
        [10, 10],
        [0, 10],
        [0, 0],
      ],
    ],
  },
};

function loadModel(patch: { features?: ModelFeature[]; calcArea?: CalcArea }) {
  act(() => {
    useModelStore.setState({
      features: patch.features ?? [],
      calcArea: patch.calcArea ?? null,
    });
  });
}

// Loaded ahead, so that no test waits for it inside a `waitFor`.
beforeAll(async () => {
  await getNodeKernel();
});

beforeEach(() => {
  useModelStore.getState().reset();
  resetComputeModelCacheForTests();
  projection.canReproject = true;
  projection.requests = [];
  projection.respond = projection.doubled;
  extents.requests = [];
  extents.respond = null;
});

/** A rail line far longer than the roads, which an RLS-19 run leaves out. */
const LONG_RAIL: ModelFeature = {
  id: "rail",
  kind: "source",
  sourceType: "line",
  properties: { railway: "rail" },
  geometry: {
    type: "LineString",
    coordinates: [
      [-500, 0],
      [1000, 400],
    ],
  },
};

const REJECTED_ROAD: ModelFeature = {
  id: "gone",
  kind: "source",
  sourceType: "line",
  properties: { review_status: "rejected" },
  geometry: {
    type: "LineString",
    coordinates: [
      [0, -300],
      [10, -300],
    ],
  },
};

describe("useGridExtent over the sources the run computes", () => {
  it("leaves out the sources the run leaves out, as the run's own extent does", async () => {
    loadModel({ features: [ROAD, LONG_RAIL, REJECTED_ROAD] });
    const leftOut = new Set(["rail", "gone"]);
    const { result } = renderHook(() => useGridExtent(true, leftOut));

    await waitFor(() => {
      expect(result.current.status).toBe("ready");
    });
    // The run's extent, derived as a browser run derives it
    // (`prepareRLS19Request`): the whole workspace projected, the sources
    // `reviewSources` named set aside, and the extent of the scene the kernel
    // reads out of the rest — the sources `aconiq run` builds its grid from,
    // too.
    const store = useModelStore.getState();
    const computeModel = await resolveComputeModel(
      { transform: projection.doubled },
      {
        features: store.features,
        receivers: store.receivers,
        calcArea: store.calcArea,
        crs: store.crs,
      },
    );
    const scene = await (
      await getNodeKernel()
    ).rls19RoadScene({
      crs: computeModel.projection.computeCRS,
      model: featuresToGeoJSON(
        computeModel.features.filter(
          (feature) => !(feature.kind === "source" && leftOut.has(feature.id)),
        ),
      ),
    });
    const runExtent = gridExtentFrom(scene.source_extent);
    expect(runExtent).toEqual({ minX: 0, minY: 0, maxX: 200, maxY: 100 });
    expect(result.current).toEqual({ status: "ready", extent: runExtent });
  });

  it("spans every source while the run's answer is not in", async () => {
    loadModel({ features: [ROAD, LONG_RAIL] });
    const { result } = renderHook(() => useGridExtent(true, null));

    await waitFor(() => {
      expect(result.current).toEqual({
        status: "ready",
        extent: { minX: -1000, minY: 0, maxX: 2000, maxY: 800 },
      });
    });
  });

  it("covers the directional lines for RLS-19 only, which alone computes them", async () => {
    loadModel({
      features: [
        {
          ...ROAD,
          properties: {
            rls19_directional_sources: [
              {
                centerline: [
                  [500, 10],
                  [600, 20],
                ],
              },
            ],
          },
        },
      ],
    });
    const { result, rerender } = renderHook(
      ({ standardId }) => useGridExtent(true, null, standardId),
      { initialProps: { standardId: "rls19-road" } },
    );
    await waitFor(() => {
      expect(result.current).toEqual({
        status: "ready",
        extent: { minX: 1000, minY: 20, maxX: 1200, maxY: 40 },
      });
    });

    rerender({ standardId: "cnossos-road" });
    await waitFor(() => {
      expect(result.current).toEqual({
        status: "ready",
        extent: { minX: 0, minY: 0, maxX: 200, maxY: 100 },
      });
    });
  });

  it("covers the directional lines of a road drawn without a coordinate", async () => {
    loadModel({
      features: [
        {
          ...ROAD,
          properties: {
            rls19_directional_sources: [
              {
                centerline: [
                  [500, 10],
                  [600, 20],
                ],
              },
            ],
          },
          geometry: { type: "LineString", coordinates: [] },
        },
      ],
    });
    const { result } = renderHook(() => useGridExtent(true));
    await waitFor(() => {
      expect(result.current).toEqual({
        status: "ready",
        extent: { minX: 1000, minY: 20, maxX: 1200, maxY: 40 },
      });
    });
  });

  it("has no extent when the run leaves out every source", async () => {
    loadModel({ features: [LONG_RAIL] });
    const { result } = renderHook(() => useGridExtent(true, new Set(["rail"])));

    await waitFor(() => {
      expect(result.current.status).toBe("no-extent");
    });
  });
});

/** ROAD with lanes; the fake projection doubles its ordinates, not its lanes. */
function lanes(count: unknown, more: Record<string, unknown> = {}) {
  return { ...ROAD, properties: { lane_count: count, ...more } };
}

// Two lanes move the road 1.75 m to its right, along the normal (1, -2)/√5.
const TWO_LANES = {
  minX: 1.75 / Math.sqrt(5),
  minY: -3.5 / Math.sqrt(5),
  maxX: 200 + 1.75 / Math.sqrt(5),
  maxY: 100 - 3.5 / Math.sqrt(5),
};

describe("useGridExtent over roads with lanes", () => {
  async function extentOf(model: Parameters<typeof loadModel>[0]) {
    loadModel(model);
    const { result } = renderHook(() => useGridExtent(true));
    await waitFor(() => {
      expect(result.current.status).toBe("ready");
    });
    if (result.current.status !== "ready") throw new Error("not ready");
    return result.current.extent;
  }

  function expectTwoLanes(extent: GridExtent) {
    expect(extent.minX).toBeCloseTo(TWO_LANES.minX, 9);
    expect(extent.minY).toBeCloseTo(TWO_LANES.minY, 9);
    expect(extent.maxX).toBeCloseTo(TWO_LANES.maxX, 9);
    expect(extent.maxY).toBeCloseTo(TWO_LANES.maxY, 9);
  }

  it("lays the grid where the lanes put the road", async () => {
    expectTwoLanes(await extentOf({ features: [lanes(2)] }));
  });

  it("keeps the drawn line, to the bit, without a lane count and with one lane", async () => {
    const line: ModelFeature = {
      ...ROAD,
      geometry: {
        type: "LineString",
        coordinates: [
          [276148.24854123, 2900848.2474064],
          [276350.62584829, 2900999.8733734],
        ],
      },
    };
    const doubled = (x: number, y: number): Position => [x * 2, y * 2];
    const drawn = getFeatureBBox([
      {
        ...line,
        geometry: {
          type: "LineString",
          coordinates: [
            doubled(276148.24854123, 2900848.2474064),
            doubled(276350.62584829, 2900999.8733734),
          ],
        },
      },
    ]);
    for (const properties of [{}, { lane_count: 1 }, { lane_count: "1" }]) {
      expect(await extentOf({ features: [{ ...line, properties }] })).toEqual(
        drawn,
      );
    }
  });

  it("previews a road the run still refuses", async () => {
    const draft = lanes(2, { surface_type: "Kopfsteinpflaster" });
    await expect(
      (await getNodeKernel()).rls19RoadScene({
        crs: "EPSG:25832",
        model: featuresToGeoJSON([draft]),
      }),
    ).rejects.toThrow(/surface/);

    expectTwoLanes(await extentOf({ features: [draft] }));
  });

  it("takes a calculation area instead, and asks no kernel", async () => {
    expect(await extentOf({ features: [lanes(2)], calcArea: AREA })).toEqual({
      minX: 0,
      minY: 0,
      maxX: 20,
      maxY: 20,
    });
    expect(extents.requests).toEqual([]);
  });

  it("takes the lanes' extent for a calculation area without a coordinate", async () => {
    const empty: CalcArea = {
      id: "calc-area",
      geometry: { type: "Polygon", coordinates: [[]] },
    };
    expectTwoLanes(await extentOf({ features: [lanes(2)], calcArea: empty }));
  });

  it("asks no kernel for another standard, which computes the drawn line", async () => {
    loadModel({ features: [lanes(2)] });
    const { result } = renderHook(() =>
      useGridExtent(true, null, "cnossos-road"),
    );
    await waitFor(() => {
      expect(result.current).toEqual({
        status: "ready",
        extent: { minX: 0, minY: 0, maxX: 200, maxY: 100 },
      });
    });
    expect(extents.requests).toEqual([]);
  });

  it("fails without the kernel's answer, and quotes no drawn line", async () => {
    extents.respond = () => () => Promise.reject(new Error("no Worker"));
    loadModel({ features: [lanes(2)] });
    const { result } = renderHook(() => useGridExtent(true));
    await waitFor(() => {
      expect(result.current).toEqual({ status: "failed" });
    });
  });

  it("fails for a model no run could read", async () => {
    loadModel({ features: [lanes(2, { height_m: "tall" })] });
    const { result } = renderHook(() => useGridExtent(true));
    await waitFor(() => {
      expect(result.current).toEqual({ status: "failed" });
    });
  });

  it("drops an answer about a model that has moved on", async () => {
    const late: (() => void)[] = [];
    extents.respond = (ask) => async (req) => {
      const answer = await ask(req);
      await new Promise<void>((resolve) => late.push(resolve));
      return answer;
    };
    loadModel({ features: [lanes(8)] });
    const { result } = renderHook(() => useGridExtent(true));
    await waitFor(() => {
      expect(late).toHaveLength(1);
    });
    expect(result.current).toEqual({ status: "projecting" });

    extents.respond = null;
    loadModel({ features: [lanes(2)] });
    await waitFor(() => {
      expect(result.current.status).toBe("ready");
    });
    const settled = result.current;
    if (settled.status === "ready") expectTwoLanes(settled.extent);

    await act(async () => {
      late[0]?.();
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(result.current).toEqual(settled);
  });

  it("asks once for a model, however often the dialog renders", async () => {
    loadModel({ features: [lanes(2), LONG_RAIL] });
    const { result, rerender } = renderHook(() =>
      useGridExtent(true, new Set(["rail"])),
    );
    await waitFor(() => {
      expect(result.current.status).toBe("ready");
    });
    rerender();
    rerender();
    expect(extents.requests).toHaveLength(1);
  });
});

describe("useGridExtent", () => {
  it("answers with the extent in the CRS the run computes in", async () => {
    loadModel({ features: [ROAD] });
    const { result } = renderHook(() => useGridExtent(true));

    await waitFor(() => {
      expect(result.current.status).toBe("ready");
    });
    // Doubled, not the store's own numbers: a preview that counted 10 m cells
    // over degrees would report one receiver for a whole city.
    expect(result.current).toEqual({
      status: "ready",
      extent: { minX: 0, minY: 0, maxX: 200, maxY: 100 },
    });
  });

  it("prefers the calculation area over the sources", async () => {
    loadModel({ features: [ROAD], calcArea: AREA });
    const { result } = renderHook(() => useGridExtent(true));

    await waitFor(() => {
      expect(result.current).toEqual({
        status: "ready",
        extent: { minX: 0, minY: 0, maxX: 20, maxY: 20 },
      });
    });
  });

  it("says there is no extent, without asking the projection", async () => {
    // A real state, not an error: the run refuses in it too, and an empty
    // model has no coordinate to send.
    const { result } = renderHook(() => useGridExtent(true));

    await waitFor(() => {
      expect(result.current.status).toBe("no-extent");
    });
    expect(projection.requests).toEqual([]);
  });

  it("stays idle while nothing asks", async () => {
    loadModel({ features: [ROAD] });
    const { result } = renderHook(() => useGridExtent(false));

    await waitFor(() => {
      expect(result.current.status).toBe("idle");
    });
    expect(projection.requests).toEqual([]);
  });

  it("reports a backend that cannot project", async () => {
    projection.canReproject = false;
    loadModel({ features: [ROAD] });
    const { result } = renderHook(() => useGridExtent(true));

    await waitFor(() => {
      expect(result.current.status).toBe("unavailable");
    });
    expect(projection.requests).toEqual([]);
  });

  it("reports a failed projection rather than a number", async () => {
    projection.respond = () => Promise.reject(new Error("no zone here"));
    loadModel({ features: [ROAD] });
    const { result } = renderHook(() => useGridExtent(true));

    await waitFor(() => {
      expect(result.current.status).toBe("failed");
    });
  });

  it("re-projects when the model changes", async () => {
    loadModel({ features: [ROAD] });
    const { result } = renderHook(() => useGridExtent(true));
    await waitFor(() => {
      expect(result.current.status).toBe("ready");
    });

    loadModel({ features: [ROAD], calcArea: AREA });
    await waitFor(() => {
      expect(result.current).toEqual({
        status: "ready",
        extent: { minX: 0, minY: 0, maxX: 20, maxY: 20 },
      });
    });
    expect(projection.requests.length).toBe(2);
  });
});
