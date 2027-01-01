import { readdirSync, readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { beforeEach, describe, expect, it } from "vitest";

import {
  PROPERTY_GEOMETRIES,
  projectGeometry,
  projectWorkspace,
  resetComputeModelCacheForTests,
  resolveComputeModel,
} from "./compute-crs";
import type { PropertyGeometry, Workspace } from "./compute-crs";
import type { Geometry, ModelFeature } from "./types";
import type { TransformRequest, TransformResponse } from "@/wasm/types";

/**
 * A kernel stand-in that records what it was asked and answers with whatever
 * the test wants back. The real projection is the parity suite's business
 * (`api/browser-parity.test.ts`, against the real WASM kernel); what this file
 * pins is the traversal — which coordinates are collected, in which order, and
 * where the answer is put back.
 */
function fakeKernel(respond: (req: TransformRequest) => TransformResponse): {
  transform: (req: TransformRequest) => Promise<TransformResponse>;
  requests: TransformRequest[];
} {
  const requests: TransformRequest[] = [];
  return {
    requests,
    transform: (req) => {
      requests.push(req);
      return Promise.resolve(respond(req));
    },
  };
}

/** Answers by adding a fixed offset, so a moved coordinate is recognisable. */
function shiftBy(dx: number, dy: number) {
  return (req: TransformRequest): TransformResponse => ({
    source_crs: req.source_crs,
    target_crs: "EPSG:25832",
    applied: true,
    coordinates: req.coordinates.map((value, index) =>
      index % 2 === 0 ? value + dx : value + dy,
    ),
  });
}

function unmoved(req: TransformRequest): TransformResponse {
  return {
    source_crs: req.source_crs,
    target_crs: req.source_crs,
    applied: false,
    coordinates: req.coordinates,
  };
}

const LINE: ModelFeature = {
  id: "road",
  kind: "source",
  sourceType: "line",
  geometry: {
    type: "LineString",
    coordinates: [
      [1, 2],
      [3, 4],
    ],
  },
};

const POLYGON: ModelFeature = {
  id: "block",
  kind: "building",
  heightM: 10,
  geometry: {
    type: "MultiPolygon",
    coordinates: [
      [
        [
          [10, 11],
          [12, 13],
          [14, 15],
          [10, 11],
        ],
      ],
    ],
  },
};

function workspace(overrides: Partial<Workspace> = {}): Workspace {
  return {
    features: [LINE, POLYGON],
    receivers: [
      {
        id: "R1",
        heightM: 4,
        geometry: { type: "Point", coordinates: [5, 6] },
      },
    ],
    calcArea: {
      geometry: {
        type: "Polygon",
        coordinates: [
          [
            [20, 21],
            [22, 23],
            [24, 25],
            [20, 21],
          ],
        ],
      },
    },
    crs: "EPSG:4326",
    ...overrides,
  };
}

describe("resolveComputeModel", () => {
  // The memoisation below is module state, so a test that left an entry
  // behind would decide whether the next one sees a round trip at all.
  beforeEach(() => {
    resetComputeModelCacheForTests();
  });

  it("sends every coordinate once, flat and interleaved, in model order", async () => {
    const kernel = fakeKernel(unmoved);

    await resolveComputeModel(kernel, workspace());

    // Features in array order, then receivers, then the calculation area's
    // rings — the same order `geo/modelgeojson/reproject.go` walks.
    expect(kernel.requests).toHaveLength(1);
    expect(kernel.requests[0]?.coordinates).toEqual([
      1, 2, 3, 4, 10, 11, 12, 13, 14, 15, 10, 11, 5, 6, 20, 21, 22, 23, 24, 25,
      20, 21,
    ]);
    expect(kernel.requests[0]?.source_crs).toBe("EPSG:4326");
    expect(kernel.requests[0]?.target_crs).toBe("auto");
  });

  it("puts the answer back where it came from", async () => {
    const kernel = fakeKernel(shiftBy(1000, 2000));

    const model = await resolveComputeModel(kernel, workspace());

    expect(model.features[0]?.geometry.coordinates).toEqual([
      [1001, 2002],
      [1003, 2004],
    ]);
    expect(model.features[1]?.geometry.coordinates).toEqual([
      [
        [
          [1010, 2011],
          [1012, 2013],
          [1014, 2015],
          [1010, 2011],
        ],
      ],
    ]);
    expect(model.receivers[0]?.geometry.coordinates).toEqual([1005, 2006]);
    expect(model.calcArea?.geometry.coordinates).toEqual([
      [
        [1020, 2021],
        [1022, 2023],
        [1024, 2025],
        [1020, 2021],
      ],
    ]);
    expect(model.projection).toEqual({
      projectCRS: "EPSG:4326",
      computeCRS: "EPSG:25832",
      applied: true,
    });
  });

  // A facade receiver carries the endpoints of its building edge in its
  // properties, in the project CRS. `modelgeojson.Reproject` moves them with
  // the point; left behind, the kernel's facade-link check would measure
  // degrees against metres and call every facade receiver moved.
  it("moves a receiver's facade endpoints with it", async () => {
    const kernel = fakeKernel(shiftBy(1000, 2000));
    const facade = {
      building_ref: "block",
      part: 0,
      ring: 0,
      edge: 1,
      from: [12, 13],
      to: [14, 15],
    };

    const model = await resolveComputeModel(
      kernel,
      workspace({
        receivers: [
          {
            id: "F1",
            heightM: 4,
            properties: { facade, review_status: "confirmed" },
            geometry: { type: "Point", coordinates: [5, 6] },
          },
        ],
      }),
    );

    expect(model.receivers[0]?.properties).toEqual({
      facade: { ...facade, from: [1012, 2013], to: [1014, 2015] },
      review_status: "confirmed",
    });
    // The store's own receiver is not written through.
    expect(facade.from).toEqual([12, 13]);
  });

  // A window carries its facade key the same way, and the kernel places its
  // point from that key, so the endpoints move with the window's point.
  it("moves a window's facade endpoints with it", async () => {
    const kernel = fakeKernel(shiftBy(1000, 2000));
    const facade = {
      building_ref: "block",
      part: 0,
      ring: 0,
      edge: 1,
      from: [12, 13],
      to: [14, 15],
    };

    const model = await resolveComputeModel(
      kernel,
      workspace({
        features: [
          POLYGON,
          {
            id: "W1",
            kind: "window",
            properties: { facade, sensitive: true },
            geometry: { type: "Point", coordinates: [13, 14] },
          },
        ],
      }),
    );

    const window = model.features.find((feature) => feature.id === "W1");
    expect(window?.geometry.coordinates).toEqual([1013, 2014]);
    expect(window?.properties).toEqual({
      facade: { ...facade, from: [1012, 2013], to: [1014, 2015] },
      sensitive: true,
    });
    expect(facade.from).toEqual([12, 13]);
  });

  it("carries a malformed facade through, as the Go side does", async () => {
    const kernel = fakeKernel(shiftBy(1000, 2000));
    const properties = { facade: { from: "nowhere" } };

    const model = await resolveComputeModel(
      kernel,
      workspace({
        receivers: [
          {
            id: "F1",
            heightM: 4,
            properties,
            geometry: { type: "Point", coordinates: [5, 6] },
          },
        ],
      }),
    );

    expect(model.receivers[0]?.properties).toEqual(properties);
    expect(model.receivers[0]?.geometry.coordinates).toEqual([1005, 2006]);
  });

  it("returns the workspace untouched when nothing moved", async () => {
    const kernel = fakeKernel(unmoved);
    const input = workspace({ crs: "EPSG:25832" });

    const model = await resolveComputeModel(kernel, input);

    // Identity, not a deep copy that happens to be equal: a model already in a
    // projected CRS runs through exactly the code it ran through before.
    expect(model.features).toBe(input.features);
    expect(model.receivers).toBe(input.receivers);
    expect(model.calcArea).toBe(input.calcArea);
    expect(model.projection.applied).toBe(false);
    expect(model.projection.computeCRS).toBe("EPSG:25832");
  });

  it("carries a third ordinate through untouched", async () => {
    const kernel = fakeKernel(shiftBy(100, 200));

    const model = await resolveComputeModel(
      kernel,
      workspace({
        features: [
          {
            ...LINE,
            geometry: {
              type: "LineString",
              // An elevation in metres, which no horizontal transform moves.
              coordinates: [[1, 2, 55] as unknown as [number, number]],
            },
          },
        ],
        receivers: [],
        calcArea: null,
      }),
    );

    expect(model.features[0]?.geometry.coordinates).toEqual([[101, 202, 55]]);
  });

  // `geo/modelgeojson/reproject.go` moves these alongside the geometry: left
  // in degrees inside a metric model, a directional source lies millions of
  // metres from its own receivers.
  it("moves the coordinates a source carries in its properties", async () => {
    const kernel = fakeKernel(shiftBy(1000, 2000));
    const properties = {
      rls19_directional_sources: [
        {
          id: "east",
          centerline: [
            [1, 2, 55],
            [3, 4, 56],
          ],
          centerline_elevations: [55, 56],
        },
        {
          id: "west",
          centerline: null,
          coordinates: [
            [5, 6],
            [7, 8],
          ],
        },
      ],
      schall03_track_features: [{ kind: "haltestelle", x: 9, y: 10 }],
      traffic_day_pkw: 900,
    };
    const before = structuredClone(properties);

    const model = await resolveComputeModel(
      kernel,
      workspace({ features: [{ ...LINE, properties }] }),
    );

    expect(model.features[0]?.properties).toEqual({
      rls19_directional_sources: [
        {
          id: "east",
          centerline: [
            [1001, 2002, 55],
            [1003, 2004, 56],
          ],
          centerline_elevations: [55, 56],
        },
        {
          id: "west",
          centerline: null,
          coordinates: [
            [1005, 2006],
            [1007, 2008],
          ],
        },
      ],
      schall03_track_features: [{ kind: "haltestelle", x: 1009, y: 2010 }],
      traffic_day_pkw: 900,
    });
    // The store's own feature is not written through.
    expect(properties).toEqual(before);
  });

  // The run reads a directional line's coordinate written as text too
  // (`parseCoordinateNumber`), so it has to move; a facade's is none.
  it("moves a directional line written as text, and no facade", async () => {
    const model = await resolveComputeModel(
      fakeKernel(shiftBy(1000, 2000)),
      workspace({
        features: [
          {
            ...LINE,
            properties: {
              rls19_directional_sources: [
                {
                  centerline: [
                    ["1", " 2.5 ", "55"],
                    [3, "4"],
                    ["x", "4"],
                  ],
                },
              ],
              facade: { from: ["1", "2"], to: [3, 4] },
            },
          },
        ],
      }),
    );

    expect(model.features[0]?.properties).toEqual({
      rls19_directional_sources: [
        {
          centerline: [
            [1001, 2002.5, "55"],
            [1003, 2004],
            ["x", "4"],
          ],
        },
      ],
      facade: { from: ["1", "2"], to: [1003, 2004] },
    });
  });

  // The CLI takes the zone from the centre of the features' geometry
  // (`Model.Bounds`), so a coordinate out of a property must not reach the
  // batch whose centre decides it.
  it("settles the zone over the geometries alone", async () => {
    const kernel = fakeKernel(shiftBy(1000, 2000));

    await resolveComputeModel(
      kernel,
      workspace({
        features: [
          {
            ...LINE,
            properties: {
              rls19_directional_sources: [{ centerline: [[90, 91]] }],
              schall03_track_features: [{ x: 92, y: 93 }],
            },
          },
        ],
        receivers: [
          {
            id: "F1",
            heightM: 4,
            properties: { facade: { from: [94, 95], to: [96, 97] } },
            geometry: { type: "Point", coordinates: [5, 6] },
          },
        ],
        calcArea: null,
      }),
    );

    expect(kernel.requests).toEqual([
      {
        source_crs: "EPSG:4326",
        target_crs: "auto",
        coordinates: [1, 2, 3, 4, 5, 6],
      },
      {
        source_crs: "EPSG:4326",
        target_crs: "EPSG:25832",
        coordinates: [90, 91, 92, 93, 94, 95, 96, 97],
      },
    ]);
  });

  it("asks for no second batch over an already metric workspace", async () => {
    const kernel = fakeKernel(unmoved);
    const input = workspace({
      crs: "EPSG:25832",
      features: [
        {
          ...LINE,
          properties: {
            rls19_directional_sources: [{ centerline: [[90, 91]] }],
          },
        },
      ],
    });

    const model = await resolveComputeModel(kernel, input);

    expect(model.features).toBe(input.features);
    expect(kernel.requests).toHaveLength(1);
  });

  // As in Go: the extraction or the validation refuses them in its own words.
  it.each([
    ["no array", { rls19_directional_sources: { centerline: [[1, 2]] } }],
    ["an empty array", { rls19_directional_sources: [] }],
    ["null", { rls19_directional_sources: null }],
    [
      "entries that are no objects",
      { schall03_track_features: [null, [1, 2], "x"] },
    ],
    ["an entry with no line", { rls19_directional_sources: [{ id: "a" }] }],
    [
      "a line that is none",
      { rls19_directional_sources: [{ centerline: "x" }] },
    ],
    ["half a point", { schall03_track_features: [{ x: 1 }, { x: "1", y: 2 }] }],
    ["an array of facades", { facade: [{ from: [1, 2] }] }],
  ])("carries %s through untouched", async (_what, properties) => {
    const kernel = fakeKernel(shiftBy(1000, 2000));

    const model = await resolveComputeModel(
      kernel,
      workspace({ features: [{ ...LINE, properties }] }),
    );

    expect(model.features[0]?.properties).toEqual(properties);
    expect(kernel.requests).toHaveLength(1);
  });

  it("refuses an answer that is not the batch it sent", async () => {
    // A short answer would otherwise scatter NaN into the model and compute a
    // level over it.
    const kernel = fakeKernel((req) => ({
      source_crs: req.source_crs,
      target_crs: "EPSG:25832",
      applied: true,
      coordinates: req.coordinates.slice(0, 2),
    }));

    await expect(resolveComputeModel(kernel, workspace())).rejects.toThrow(
      /was not projected/,
    );
  });

  it("projects an empty workspace without asking for trouble", async () => {
    const kernel = fakeKernel(unmoved);

    const model = await resolveComputeModel(
      kernel,
      workspace({ features: [], receivers: [], calcArea: null }),
    );

    expect(kernel.requests[0]?.coordinates).toEqual([]);
    expect(model.features).toEqual([]);
  });
});

describe("projectWorkspace", () => {
  it("asks for the target it was given, not for auto", async () => {
    // `wasmkernel.resolveTarget` transforms unconditionally on an explicit
    // target and only consults the coordinates for "auto" — which is what
    // makes the inverse direction, the one the map needs, free.
    const kernel = fakeKernel(unmoved);

    await projectWorkspace(
      kernel.transform,
      workspace({ crs: "EPSG:25832" }),
      "EPSG:4326",
    );

    expect(kernel.requests).toHaveLength(1);
    expect(kernel.requests[0]?.source_crs).toBe("EPSG:25832");
    expect(kernel.requests[0]?.target_crs).toBe("EPSG:4326");
  });

  it("leaves the workspace it was handed untouched", async () => {
    // The map projects the store's own arrays. Mutating them there would make
    // the map a source for the model instead of a projection of it.
    const kernel = fakeKernel(shiftBy(1000, 2000));
    const input = workspace();
    const before = structuredClone(input);

    await projectWorkspace(kernel.transform, input, "EPSG:4326");

    expect(input).toEqual(before);
    expect(input.features[0]).toBe(LINE);
  });

  it("moves the geometry carried in a property along", async () => {
    // A road split or a window placed in the compute CRS comes back through
    // here, and nothing of it may stay behind.
    const kernel = fakeKernel(shiftBy(1, 1));

    const model = await projectWorkspace(
      kernel.transform,
      workspace({
        features: [
          {
            ...LINE,
            properties: {
              rls19_directional_sources: [{ centerline: [[10, 20]] }],
            },
          },
        ],
      }),
      "EPSG:4326",
    );

    expect(model.features[0]?.geometry.coordinates).toEqual([
      [2, 3],
      [4, 5],
    ]);
    expect(model.features[0]?.properties).toEqual({
      rls19_directional_sources: [{ centerline: [[11, 21]] }],
    });
  });
});

// The Go list is read out of its source, so that a property added there, or a
// member of one, fails here until the browser moves it too.
describe("PROPERTY_GEOMETRIES", () => {
  const PACKAGE = resolve(
    dirname(fileURLToPath(import.meta.url)),
    "../../../backend/internal/geo/modelgeojson",
  );

  /** A Go string literal, or the package constant holding one. */
  function goString(token: string): string {
    const literal = /^"([^"]*)"$/.exec(token)?.[1];
    if (literal !== undefined) return literal;
    for (const file of readdirSync(PACKAGE).filter((f) => f.endsWith(".go"))) {
      const value = new RegExp(
        `^\\s*(?:const\\s+)?${token}\\s*=\\s*"([^"]*)"`,
        "m",
      ).exec(readFileSync(resolve(PACKAGE, file), "utf8"))?.[1];
      if (value !== undefined) return value;
    }
    throw new Error(`no string constant ${token} in ${PACKAGE}`);
  }

  function goList(): PropertyGeometry[] {
    const source = readFileSync(resolve(PACKAGE, "reproject.go"), "utf8");
    const body =
      /^var propertyGeometries = \[\]propertyGeometry\{\n([\s\S]*?)^\}/m.exec(
        source,
      )?.[1];
    if (body === undefined) throw new Error("no propertyGeometries list");

    return body
      .trim()
      .split("\n")
      .map((line) => {
        const strings = (list: string) =>
          list.split(",").map((token) => goString(token.trim()));
        const entry =
          /^\s*\{container: ([^,]+)(, singleton: true)?(?:, nested: \[\]string\{([^}]+)\})?(, text: true)?(?:, pointXY: \[2\]string\{([^}]+)\})?\},$/.exec(
            line,
          );
        if (entry === null) throw new Error(`cannot read ${line}`);
        const [, container = "", singleton, nested, text, pointXY] = entry;
        return {
          container: goString(container),
          ...(singleton === undefined ? {} : { singleton: true }),
          ...(nested === undefined ? {} : { nested: strings(nested) }),
          ...(text === undefined ? {} : { text: true }),
          ...(pointXY === undefined ? {} : { pointXY: strings(pointXY) }),
        } as unknown as PropertyGeometry;
      });
  }

  it("is the list modelgeojson.Reproject moves", () => {
    expect(PROPERTY_GEOMETRIES).toEqual(goList());
  });
});

describe("projectGeometry", () => {
  const RING: Geometry = {
    type: "Polygon",
    coordinates: [
      [
        [1, 2],
        [3, 4],
        [5, 6],
        [1, 2],
      ],
    ],
  };

  it("walks one geometry's coordinate tree in the order a workspace walk does", async () => {
    // The same collect/scatter, so the map's inverse direction cannot come to
    // disagree with the forward one about where a coordinate belongs.
    const kernel = fakeKernel(shiftBy(100, 200));

    const projected = await projectGeometry(
      kernel.transform,
      RING,
      "EPSG:4326",
      "EPSG:25832",
    );

    expect(kernel.requests[0]?.coordinates).toEqual([1, 2, 3, 4, 5, 6, 1, 2]);
    expect(projected.geometry.coordinates).toEqual([
      [
        [101, 202],
        [103, 204],
        [105, 206],
        [101, 202],
      ],
    ]);
  });

  it("asks for the target it was given, in the direction it was given", async () => {
    const kernel = fakeKernel(shiftBy(0, 0));

    await projectGeometry(kernel.transform, RING, "EPSG:4326", "EPSG:25832");

    expect(kernel.requests).toHaveLength(1);
    expect(kernel.requests[0]?.source_crs).toBe("EPSG:4326");
    expect(kernel.requests[0]?.target_crs).toBe("EPSG:25832");
  });

  it("leaves the geometry it was handed untouched", async () => {
    const kernel = fakeKernel(shiftBy(7, 8));
    const before = structuredClone(RING);

    const projected = await projectGeometry(
      kernel.transform,
      RING,
      "EPSG:4326",
      "EPSG:25832",
    );

    expect(RING).toEqual(before);
    expect(projected.geometry).not.toBe(RING);
  });

  it("hands back the very same geometry when nothing moved", async () => {
    // `applied: false` means the coordinates came back verbatim, and rebuilding
    // the tree from them would allocate a copy that is equal but not identical.
    const kernel = fakeKernel(unmoved);

    const projected = await projectGeometry(
      kernel.transform,
      RING,
      "EPSG:4326",
      "EPSG:4326",
    );

    expect(projected.geometry).toBe(RING);
    expect(projected.projection.applied).toBe(false);
  });

  it("refuses an answer of the wrong length rather than scattering NaN", async () => {
    const kernel = fakeKernel((req) => ({
      source_crs: req.source_crs,
      target_crs: "EPSG:25832",
      applied: true,
      coordinates: req.coordinates.slice(0, 2),
    }));

    await expect(
      projectGeometry(kernel.transform, RING, "EPSG:4326", "EPSG:25832"),
    ).rejects.toThrow("was not projected");
  });

  it("carries a third ordinate through untouched", async () => {
    // An absolute elevation in metres, which no horizontal projection moves.
    const kernel = fakeKernel(shiftBy(10, 20));

    const projected = await projectGeometry(
      kernel.transform,
      { type: "Point", coordinates: [1, 2, 33] } as unknown as Geometry,
      "EPSG:4326",
      "EPSG:25832",
    );

    expect(projected.geometry.coordinates).toEqual([11, 22, 33]);
  });
});

describe("resolveComputeModel memoisation", () => {
  beforeEach(() => {
    resetComputeModelCacheForTests();
  });

  it("projects an unchanged workspace once, however often a run asks", async () => {
    const kernel = fakeKernel(shiftBy(1000, 2000));
    const input = workspace();

    const first = await resolveComputeModel(kernel, input);
    const second = await resolveComputeModel(kernel, input);

    expect(kernel.requests).toHaveLength(1);
    expect(second).toEqual(first);
  });

  it("shares one round trip between two runs started back to back", async () => {
    const kernel = fakeKernel(unmoved);
    const input = workspace();

    // Both started before either settles: caching the promise rather than the
    // resolved model is what makes this one transform instead of a race
    // between two.
    const [a, b] = await Promise.all([
      resolveComputeModel(kernel, input),
      resolveComputeModel(kernel, input),
    ]);

    expect(kernel.requests).toHaveLength(1);
    expect(a).toEqual(b);
  });

  it.each([
    ["a feature", { features: [LINE] }],
    ["a receiver", { receivers: [] }],
    ["the calculation area", { calcArea: null }],
    ["the CRS", { crs: "EPSG:25832" }],
  ])("projects again when %s changed", async (_what, change) => {
    const kernel = fakeKernel(unmoved);

    await resolveComputeModel(kernel, workspace());
    await resolveComputeModel(kernel, workspace(change as never));

    expect(kernel.requests).toHaveLength(2);
  });

  it("does not answer a later run from a transform that failed", async () => {
    const failing = {
      transform: () => Promise.reject(new Error("worker died")),
    };
    const input = workspace();

    await expect(resolveComputeModel(failing, input)).rejects.toThrow(
      "worker died",
    );

    // A rejection must not be the answer for the rest of the session: the
    // next run gets a real attempt, not the cached failure.
    const kernel = fakeKernel(unmoved);
    await expect(resolveComputeModel(kernel, input)).resolves.toBeDefined();
    expect(kernel.requests).toHaveLength(1);
  });
});
