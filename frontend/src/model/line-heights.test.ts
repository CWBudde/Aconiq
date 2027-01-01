import { describe, expect, it } from "vitest";
import {
  reshapedFeature,
  sourcesCarryHeights,
  type Vertex,
} from "./line-heights";
import type { ModelFeature, Position } from "./types";

function road(
  coordinates: Vertex[],
  properties: Record<string, unknown> = {},
): ModelFeature {
  return {
    id: "road",
    kind: "source",
    sourceType: "line",
    properties,
    geometry: {
      type: "LineString",
      coordinates: coordinates as unknown as Position[],
    },
  };
}

function reshape(from: ModelFeature, coordinates: Vertex[]): ModelFeature {
  return reshapedFeature(from, {
    type: "LineString",
    coordinates: coordinates as unknown as Position[],
  });
}

const RAMP = road([
  [0, 0, 10],
  [100, 0, 20],
  [200, 0, 40],
]);

describe("reshapedFeature", () => {
  it("keeps the height of a dragged vertex", () => {
    const moved: Vertex[] = [
      [0, 0, 10],
      [100, 30],
      [200, 0, 40],
    ];
    expect(reshape(RAMP, moved).geometry.coordinates).toEqual([
      [0, 0, 10],
      [100, 30, 20],
      [200, 0, 40],
    ]);
  });

  it("gives an added vertex the height between its neighbours", () => {
    // The others are off by a rounding, as after a projection.
    const added: Vertex[] = [
      [0, 1e-7],
      [100, 1e-7],
      [125, 0],
      [200, 1e-7],
    ];
    const heights = (
      reshape(RAMP, added).geometry.coordinates as unknown as Vertex[]
    ).map((p) => p[2]);
    expect(heights).toEqual([10, 20, expect.closeTo(25, 5), 40]);
  });

  it("takes a removed vertex's height out, at either end and between", () => {
    const list = road(
      [
        [0, 0],
        [100, 0],
        [200, 0],
      ],
      { centerline_elevations: [1, 2, 3], name: "B1" },
    );
    const left = (coordinates: Vertex[]) =>
      reshape(list, coordinates).properties;

    expect(
      left([
        [100, 0],
        [200, 0],
      ]),
    ).toEqual({
      centerline_elevations: [2, 3],
      name: "B1",
    });
    expect(
      left([
        [0, 0],
        [200, 0],
      ])?.centerline_elevations,
    ).toEqual([1, 3]);
    expect(
      left([
        [0, 0],
        [100, 0],
      ])?.centerline_elevations,
    ).toEqual([1, 2]);
  });

  it("extends a line at the height of its end", () => {
    const longer: Vertex[] = [
      [0, 0],
      [100, 0],
      [200, 0],
      [300, 0],
    ];
    const heights = (
      reshape(RAMP, longer).geometry.coordinates as unknown as Vertex[]
    ).map((p) => p[2]);
    expect(heights).toEqual([10, 20, 40, 40]);
  });

  it("leaves a line without heights, and a list that never fitted, alone", () => {
    const flat = road(
      [
        [0, 0],
        [100, 0],
      ],
      { centerline_elevations: [1, 2, 3] },
    );
    const after: Vertex[] = [
      [0, 0],
      [50, 9],
      [100, 0],
    ];
    expect(reshape(flat, after)).toEqual(road(after, flat.properties));
  });
});

it("carries a list of heights written as text", () => {
  const from = road(
    [
      [0, 0],
      [100, 0],
    ],
    { centerline_elevations: ["1", " 3 "] },
  );
  const after = reshape(from, [
    [0, 0],
    [50, 0],
    [100, 0],
  ]);
  expect(after.properties?.["centerline_elevations"]).toEqual([1, 2, 3]);
});

describe("sourcesCarryHeights", () => {
  const line: Vertex[] = [
    [0, 0],
    [1, 1],
  ];

  it("finds a height wherever a source can state one", () => {
    expect(sourcesCarryHeights([RAMP])).toBe(true);
    expect(sourcesCarryHeights([road(line, { elevation_m: "55" })])).toBe(true);
    expect(
      sourcesCarryHeights([road(line, { centerline_elevations: [0, 3] })]),
    ).toBe(true);
  });

  // The run computes those lines instead of the road's own, and reads a height
  // off the entry only.
  it("looks at a road's directional sources and not at the road", () => {
    const over = (entry: Record<string, unknown>, own = road(line)) => ({
      ...own,
      properties: {
        ...own.properties,
        rls19_directional_sources: [{ centerline: line, ...entry }],
      },
    });
    expect(
      sourcesCarryHeights([over({ centerline: RAMP.geometry.coordinates })]),
    ).toBe(true);
    expect(
      sourcesCarryHeights([
        over({ centerline: null, coordinates: RAMP.geometry.coordinates }),
      ]),
    ).toBe(true);
    expect(sourcesCarryHeights([over({ elevation_m: 5 })])).toBe(true);
    expect(sourcesCarryHeights([over({ centerline_elevations: [0, 3] })])).toBe(
      true,
    );
    expect(sourcesCarryHeights([over({ centerline: [["0", "0", 55]] })])).toBe(
      true,
    );
    expect(sourcesCarryHeights([over({ centerline: [["0", "0"]] })])).toBe(
      false,
    );
    expect(sourcesCarryHeights([over({}, RAMP)])).toBe(false);
    expect(
      sourcesCarryHeights([over({}, road(line, { elevation_m: 5 }))]),
    ).toBe(false);
  });

  it("leaves out what the run does", () => {
    expect(sourcesCarryHeights([RAMP], new Set(["road"]))).toBe(false);
  });

  it("does not take a flat model or a barrier for one", () => {
    expect(
      sourcesCarryHeights([
        road(line, { elevation_m: 0 }),
        { ...RAMP, kind: "barrier" },
      ]),
    ).toBe(false);
  });
});
