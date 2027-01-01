import { describe, expect, it } from "vitest";
import { drawnDirectionalLines } from "./directional-sources";
import type { ModelFeature } from "./types";

/**
 * What of a road's directional sources the map can draw. Which entries hold a
 * line is `directionalSources`'s answer, tested through the grid that covers
 * them (`grid-estimate.test.ts`).
 */
function road(value: unknown, own: Partial<ModelFeature> = {}): ModelFeature {
  return {
    id: "road",
    kind: "source",
    sourceType: "line",
    properties: { rls19_directional_sources: value },
    geometry: {
      type: "LineString",
      coordinates: [
        [10, 51],
        [10.1, 51],
      ],
    },
    ...own,
  };
}

const EAST = [
  [10, 50.9],
  [10.1, 50.9],
];

describe("drawnDirectionalLines", () => {
  it("reads numbers, text and a third ordinate", () => {
    expect(
      drawnDirectionalLines(
        road([
          { centerline: EAST },
          {
            coordinates: [
              ["10.1", " 51.1 ", "7"],
              [10, "51.1", 7],
            ],
          },
        ]),
      ),
    ).toEqual([
      EAST,
      [
        [10.1, 51.1],
        [10, 51.1],
      ],
    ]);
  });

  it.each([
    ["no entry", null],
    ["text for an entry", "east"],
    ["an entry without a line", { id: "east" }],
    ["text for a line", { centerline: "10,51" }],
    ["one position", { centerline: [[10, 51]] }],
    ["a point for a line", { centerline: [10, 51] }],
    ["a position that is none", { centerline: [[10, 51], [10.1], [10.2, 51]] }],
    [
      "a position in words",
      {
        centerline: [
          [10, 51],
          ["east", 51],
        ],
      },
    ],
    ["several lines", { centerline: [EAST, EAST] }],
    [
      "metres among degrees",
      {
        centerline: [
          [10, 51],
          [604000, 5706000],
        ],
      },
    ],
    [
      "no finite number",
      {
        centerline: [
          [10, 51],
          [Infinity, 51],
        ],
      },
    ],
  ])("skips %s and keeps the line beside it", (_, entry) => {
    expect(drawnDirectionalLines(road([entry, { centerline: EAST }]))).toEqual([
      EAST,
    ]);
  });

  it("has none for a road without the property, a Parkplatz or a barrier", () => {
    const list = [{ centerline: EAST }];
    expect(drawnDirectionalLines(road(null))).toEqual([]);
    expect(drawnDirectionalLines(road("east"))).toEqual([]);
    expect(drawnDirectionalLines(road(list, { sourceType: "area" }))).toEqual(
      [],
    );
    expect(drawnDirectionalLines(road(list, { kind: "barrier" }))).toEqual([]);
  });
});
