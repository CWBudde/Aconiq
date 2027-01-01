import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  DEFAULT_GRID_PADDING_M,
  DEFAULT_GRID_RESOLUTION_M,
  getFeatureBBox,
  gridExtentFrom,
  gridShape,
  gridSizingFromParams,
  MAX_GRID_RECEIVERS,
  RECEIVER_WARNING_THRESHOLD,
  resolutionForReceiverBudget,
  resolveGridExtent,
} from "./grid-estimate";
import { terrainExtent } from "./terrain";
import type { CalcArea, ModelFeature } from "./types";

/**
 * The arithmetic the run dialog quotes and the browser backend builds from.
 * `api/browser-parity.test.ts` pins that the receivers this shape produces are
 * the CLI's; what is pinned here is the shape itself, because the preview
 * shows it to the reader before any of that runs.
 */

function source(
  coordinates: ModelFeature["geometry"]["coordinates"],
  type: ModelFeature["geometry"]["type"],
): ModelFeature {
  return {
    id: "src",
    kind: "source",
    sourceType: "line",
    properties: {},
    geometry: { type, coordinates },
  };
}

const ROAD = source(
  [
    [0, 0],
    [1000, 500],
  ],
  "LineString",
);

/** A 200 × 100 m lot, offset from the road so the two extents differ. */
const LOT = source(
  [
    [
      [0, 0],
      [200, 0],
      [200, 100],
      [0, 100],
      [0, 0],
    ],
  ],
  "Polygon",
);

function calcArea(rings: number[][][]): CalcArea {
  return {
    id: "calc-area",
    geometry: {
      type: "Polygon",
      coordinates: rings as CalcArea["geometry"]["coordinates"],
    },
  };
}

describe("gridSizingFromParams", () => {
  it("reads the two grid parameters", () => {
    expect(
      gridSizingFromParams({ grid_resolution_m: "25", grid_padding_m: "50" }),
    ).toEqual({ resolutionM: 25, paddingM: 50 });
  });

  it("falls back where a field is missing or not a number", () => {
    // The dialog's fields are free text, so this is the path a half-typed
    // value takes. It has to land on the value the run would use.
    expect(gridSizingFromParams({})).toEqual({
      resolutionM: DEFAULT_GRID_RESOLUTION_M,
      paddingM: DEFAULT_GRID_PADDING_M,
    });
    expect(
      gridSizingFromParams({ grid_resolution_m: "", grid_padding_m: "abc" }),
    ).toEqual({
      resolutionM: DEFAULT_GRID_RESOLUTION_M,
      paddingM: DEFAULT_GRID_PADDING_M,
    });
  });
});

describe("getFeatureBBox", () => {
  // The CLI had to be taught this explicitly: padding a grid around a lot's
  // centroid alone puts the whole grid inside the source.
  it("covers every vertex of an area source, not just its middle", () => {
    expect(getFeatureBBox([LOT])).toEqual({
      minX: 0,
      minY: 0,
      maxX: 200,
      maxY: 100,
    });
  });

  it("is null for features that hold no coordinate", () => {
    expect(getFeatureBBox([])).toBeNull();
    expect(getFeatureBBox([source([], "MultiPoint")])).toBeNull();
  });
});

describe("resolveGridExtent", () => {
  const SOURCES = { minX: 0, minY: 0, maxX: 1000, maxY: 500 };

  it("takes the calculation area when there is one", () => {
    const area = calcArea([
      [
        [-50, -50],
        [50, -50],
        [50, 50],
        [-50, 50],
        [-50, -50],
      ],
    ]);
    const extent = { minX: -50, minY: -50, maxX: 50, maxY: 50 };
    expect(resolveGridExtent(area, SOURCES)).toEqual(extent);
    expect(resolveGridExtent(area, null)).toEqual(extent);
  });

  it("takes the sources' extent when there is no calculation area", () => {
    expect(resolveGridExtent(null, SOURCES)).toEqual(SOURCES);
  });

  it("falls through to the sources for a degenerate calculation area", () => {
    // An area whose ring holds no usable coordinate is not an instruction to
    // produce no grid — which is what `computeRLS19Road` did before this
    // moved, and has to go on doing.
    expect(resolveGridExtent(calcArea([[]]), SOURCES)).toEqual(SOURCES);
  });

  it("is null with neither a calculation area nor a source", () => {
    expect(resolveGridExtent(null, null)).toBeNull();
  });
});

describe("gridExtentFrom", () => {
  it("is the kernel's box, and null where it has none", () => {
    expect(gridExtentFrom({ min_x: 1, min_y: 2, max_x: 3, max_y: 4 })).toEqual({
      minX: 1,
      minY: 2,
      maxX: 3,
      maxY: 4,
    });
    expect(gridExtentFrom(null)).toBeNull();
  });
});

// What a terrain has to lie under. Where a road has directional sources,
// `aconiq run` computes those lines and the road's own geometry does not count.
// Which entries hold a line follows `parseRLS19DirectionalSourceSpec`. Where a
// grid is laid is the kernel's answer: `rls19_source_extent_test.go`, and
// `api/browser-parity.test.ts` for the run and its preview.
describe("terrainExtent", () => {
  const extentOf = (...features: ModelFeature[]) =>
    terrainExtent({ features, receivers: [], calcArea: null });

  function directional(value: unknown): ModelFeature {
    return { ...ROAD, properties: { rls19_directional_sources: value } };
  }
  const EAST = [
    [5000, 100],
    [5400, 110],
  ];
  const WEST = [
    [5400, 120],
    [5000, 130],
  ];
  const OWN = { minX: 0, minY: 0, maxX: 1000, maxY: 500 };

  it("covers the directional lines and not the road's own", () => {
    expect(
      extentOf(directional([{ centerline: EAST }, { coordinates: WEST }])),
    ).toEqual({ minX: 5000, minY: 100, maxX: 5400, maxY: 130 });
  });

  it("covers the sources and nothing else of the model", () => {
    const building: ModelFeature = {
      id: "b",
      kind: "building",
      heightM: 10,
      properties: {},
      geometry: {
        type: "Polygon",
        coordinates: [
          [
            [9000, 9000],
            [9100, 9000],
            [9100, 9100],
            [9000, 9000],
          ],
        ],
      },
    };
    expect(extentOf(ROAD, LOT)).toEqual(OWN);
    expect(extentOf(LOT, building)).toEqual({
      minX: 0,
      minY: 0,
      maxX: 200,
      maxY: 100,
    });
    expect(extentOf()).toBeNull();
  });

  it("covers the placed receivers too", () => {
    expect(
      terrainExtent({
        features: [directional([{ centerline: EAST }])],
        receivers: [
          {
            id: "R1",
            heightM: 4,
            geometry: { type: "Point", coordinates: [5500, 90] },
          },
        ],
        calcArea: null,
      }),
    ).toEqual({ minX: 5000, minY: 90, maxX: 5500, maxY: 110 });
  });

  it("covers the other sources beside them", () => {
    expect(extentOf(directional([{ centerline: EAST }]), LOT)).toEqual({
      minX: 0,
      minY: 0,
      maxX: 5400,
      maxY: 110,
    });
  });

  it("reads centerline before coordinates, and coordinates where it is null", () => {
    expect(
      extentOf(
        directional([
          { centerline: EAST, coordinates: [[-9000, -9000]] },
          { centerline: null, coordinates: WEST },
        ]),
      ),
    ).toEqual({ minX: 5000, minY: 100, maxX: 5400, maxY: 130 });
  });

  it("reads a coordinate written as text, as the run does", () => {
    expect(
      extentOf(
        directional([
          {
            centerline: [
              ["5000", " 100 "],
              [5400, "110"],
            ],
          },
        ]),
      ),
    ).toEqual({ minX: 5000, minY: 100, maxX: 5400, maxY: 110 });
  });

  it("keeps the road's own line where the property is null", () => {
    expect(extentOf(directional(null))).toEqual(OWN);
  });

  it("keeps a Parkplatz's own outline, which has no directional sources", () => {
    expect(
      extentOf({
        ...LOT,
        sourceType: "area",
        properties: { rls19_directional_sources: [{ centerline: EAST }] },
      }),
    ).toEqual({ minX: 0, minY: 0, maxX: 200, maxY: 100 });
  });

  it("knows a Parkplatz by its outline where a draft names no source type", () => {
    const lot = { ...LOT };
    delete lot.sourceType;
    expect(
      extentOf({
        ...lot,
        properties: { rls19_directional_sources: [{ centerline: EAST }] },
      }),
    ).toEqual({ minX: 0, minY: 0, maxX: 200, maxY: 100 });
  });
});

describe("gridShape", () => {
  const extent = { minX: 0, minY: 0, maxX: 200, maxY: 100 };

  it("pads all four sides and counts the cells", () => {
    // 200 + 2 × 20 = 240 m wide, 100 + 2 × 20 = 140 m tall, at 10 m.
    expect(gridShape(extent, { resolutionM: 10, paddingM: 20 })).toEqual({
      width: 25,
      height: 15,
      count: 375,
      originX: -20,
      originY: -20,
    });
  });

  it("puts the origin on the padded south-west corner", () => {
    const shape = gridShape(extent, { resolutionM: 10, paddingM: 50 });
    expect(shape?.originX).toBe(-50);
    expect(shape?.originY).toBe(-50);
  });

  it("keeps at least one receiver for an extent smaller than a cell", () => {
    const shape = gridShape(
      { minX: 0, minY: 0, maxX: 1, maxY: 1 },
      { resolutionM: 100, paddingM: 0 },
    );
    expect(shape).toEqual({
      width: 1,
      height: 1,
      count: 1,
      originX: 0,
      originY: 0,
    });
  });

  it("reproduces the 2 km site the default resolution walks into", () => {
    // The case this preview exists for: a plausible site, an untouched 10 m,
    // and a count nothing in the dialog used to mention.
    const shape = gridShape(
      { minX: 0, minY: 0, maxX: 2000, maxY: 2000 },
      { resolutionM: 10, paddingM: 20 },
    );
    expect(shape?.count).toBe(205 * 205);
    expect(shape?.count).toBeGreaterThan(RECEIVER_WARNING_THRESHOLD);
  });

  it("refuses a resolution that cannot describe a grid", () => {
    // Zero used to make the cell count infinite and freeze the tab in
    // `buildReceiverGrid`'s loop.
    expect(gridShape(extent, { resolutionM: 0, paddingM: 20 })).toBeNull();
    expect(gridShape(extent, { resolutionM: -5, paddingM: 20 })).toBeNull();
    expect(
      gridShape(extent, { resolutionM: Number.NaN, paddingM: 20 }),
    ).toBeNull();
    expect(
      gridShape(extent, { resolutionM: 10, paddingM: Number.NaN }),
    ).toBeNull();
  });
});

/**
 * What `aconiq run` lays over each extent, written by
 * `grid_cells_golden_test.go` out of the loop that builds its grid.
 */
const GRID_CELLS = JSON.parse(
  readFileSync(
    resolve(
      dirname(fileURLToPath(import.meta.url)),
      "../../../backend/internal/standards/modules/testdata/parity/grid_cells.golden.json",
    ),
    "utf8",
  ),
) as {
  max_receivers: number;
  cases: {
    name: string;
    min_x: number;
    min_y: number;
    max_x: number;
    max_y: number;
    resolution_m: number;
    padding_m: number;
    width: number;
    height: number;
  }[];
};

describe("gridShape against aconiq run", () => {
  it.each(GRID_CELLS.cases)("counts the cells of $name", (c) => {
    expect(
      gridShape(
        { minX: c.min_x, minY: c.min_y, maxX: c.max_x, maxY: c.max_y },
        { resolutionM: c.resolution_m, paddingM: c.padding_m },
      ),
    ).toEqual({
      width: c.width,
      height: c.height,
      count: c.width * c.height,
      originX: c.min_x - c.padding_m,
      originY: c.min_y - c.padding_m,
    });
  });

  it("counts cell by cell up to the CLI's cap", () => {
    expect(MAX_GRID_RECEIVERS).toBe(GRID_CELLS.max_receivers);
  });
});

// The run dialog counts on every keystroke. A count that walked these extents
// would run for hours, or for ever, so the test would time out rather than fail.
describe("gridShape of a grid no run computes", () => {
  const site = {
    minX: 550000,
    minY: 5800000,
    maxX: 560000,
    maxY: 5810000,
  };

  it("counts a tiny spacing over a large extent by division", () => {
    const shape = gridShape(site, { resolutionM: 1e-5, paddingM: 0 });
    expect(shape?.width).toBe(1_000_000_001);
    expect(shape?.height).toBe(1_000_000_001);
  });

  it("ends where adding the spacing changes nothing", () => {
    // 1e-11 is less than half the distance between doubles at 550 000, and the
    // division still counts so few cells that they would be added up.
    const point = { ...site, maxX: site.minX, maxY: site.minY };
    const shape = gridShape(point, { resolutionM: 1e-11, paddingM: 0 });
    expect(shape?.width).toBe(101);
    expect(shape?.height).toBe(101);
  });

  it("ends for the smallest spacing and the largest padding there are", () => {
    const counts = [
      gridShape(site, { resolutionM: Number.MIN_VALUE, paddingM: 20 }),
      gridShape(site, { resolutionM: 10, paddingM: Number.MAX_VALUE }),
    ].map((shape) => shape?.count);
    expect(counts).toEqual([Infinity, Infinity]);
  });
});

describe("resolutionForReceiverBudget", () => {
  const site = { minX: 0, minY: 0, maxX: 2000, maxY: 2000 };

  it("offers the finest ladder step that stays within the budget", () => {
    const suggested = resolutionForReceiverBudget(
      site,
      20,
      RECEIVER_WARNING_THRESHOLD,
    );
    expect(suggested).not.toBeNull();

    const shape = gridShape(site, {
      resolutionM: suggested as number,
      paddingM: 20,
    });
    expect(shape?.count).toBeLessThanOrEqual(RECEIVER_WARNING_THRESHOLD);

    // And it really is the finest: one step down is over.
    const finer = gridShape(site, { resolutionM: 10, paddingM: 20 });
    expect(finer?.count).toBeGreaterThan(RECEIVER_WARNING_THRESHOLD);
  });

  it("is null where even the coarsest step would not fit", () => {
    expect(resolutionForReceiverBudget(site, 20, 0)).toBeNull();
  });
});
