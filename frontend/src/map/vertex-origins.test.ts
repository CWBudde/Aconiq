import { describe, expect, it } from "vitest";
import type { Geometry, Position } from "@/model/types";
import {
  originsFollowing,
  originsOf,
  withUntouchedVertices,
} from "./vertex-origins";
import type { VertexOrigins } from "./vertex-origins";

/** A vertex of the model and, at the tenth of its place, the map's copy. */
const A: Position = [10.01, 10.02];
const B: Position = [20.01, 10.02];
const C: Position = [20.01, 20.02];
const D: Position = [10.01, 20.02];
const onMap = ([x, y]: Position): Position => [
  Math.round(x) / 10,
  Math.round(y) / 10,
];
const [a, b, c, d] = [onMap(A), onMap(B), onMap(C), onMap(D)];

/** What the user put somewhere, on the map, and where that is in the model. */
const put: Position = [1.5, 1.7];
const PUT: Position = [15, 17];

const line = (...coordinates: Position[]): Geometry => ({
  type: "LineString",
  coordinates,
});
const ring = (...coordinates: Position[]): Geometry => ({
  type: "Polygon",
  coordinates: [coordinates],
});

/** The map's shape in the model's numbers, as a projection answers it. */
const projected = (shape: Geometry): Geometry => {
  const back = (tree: unknown): unknown =>
    typeof (tree as unknown[])[0] === "number"
      ? (tree as number[]).map((v) => v * 10)
      : (tree as unknown[]).map(back);
  return {
    ...shape,
    coordinates: back(shape.coordinates) as Geometry["coordinates"],
  };
};

function start(shape: Geometry, stored: Geometry): VertexOrigins {
  const origins = originsOf(shape, stored);
  if (origins === null) throw new Error("the shapes do not match");
  return origins;
}

/** The model's geometry after the map's shape went through `steps`. */
function after(shape: Geometry, stored: Geometry, ...steps: Geometry[]) {
  const origins = steps.reduce(originsFollowing, start(shape, stored));
  return withUntouchedVertices(origins, projected(steps.at(-1) ?? shape))
    .coordinates;
}

describe("the vertices of a reshaped feature", () => {
  const square = ring(a, b, c, d, a);
  const SQUARE = ring(A, B, C, D, A);

  it("are the model's own where nothing was changed", () => {
    expect(after(square, SQUARE)).toEqual(SQUARE.coordinates);
    expect(after(line(a, b), line(A, B), line(a, b))).toEqual([A, B]);
  });

  it("stay, but for the one that was dragged", () => {
    expect(after(square, SQUARE, ring(a, b, put, d, a))).toEqual([
      [A, B, PUT, D, A],
    ]);
    expect(after(line(a, b, c), line(A, B, C), line(a, b, put))).toEqual([
      A,
      B,
      PUT,
    ]);
  });

  it("stay around the closing vertex, which moves with the first", () => {
    expect(after(square, SQUARE, ring(put, b, c, d, put))).toEqual([
      [PUT, B, C, D, PUT],
    ]);
  });

  it("stay around an added one, before the closing vertex too", () => {
    expect(after(square, SQUARE, ring(a, b, put, c, d, a))).toEqual([
      [A, B, PUT, C, D, A],
    ]);
    expect(after(square, SQUARE, ring(a, b, c, d, put, a))).toEqual([
      [A, B, C, D, PUT, A],
    ]);
  });

  it("stay when another is removed, and the ring closes on a new first", () => {
    expect(after(square, SQUARE, ring(a, b, d, a))).toEqual([[A, B, D, A]]);
    expect(after(square, SQUARE, ring(b, c, d, b))).toEqual([[B, C, D, B]]);
  });

  it("stay through several changes, however many are between two answers", () => {
    expect(
      after(
        square,
        SQUARE,
        ring(a, b, put, c, d, a),
        ring(b, put, c, d, b),
        ring(b, put, c, [9, 9], b),
      ),
    ).toEqual([[B, PUT, C, [90, 90], B]]);
  });

  it("are all the map's once the whole feature was moved", () => {
    const moved = [a, b, c, d, a].map(([x, y]): Position => [x + 1, y]);
    expect(after(square, SQUARE, ring(...moved))).toEqual(
      projected(ring(...moved)).coordinates,
    );
  });

  it("do not come back when a dragged vertex ends where it began", () => {
    // It was touched: what stands there is where the user dropped it.
    expect(after(line(a, b), line(A, B), line(a, put), line(a, b))).toEqual([
      A,
      b.map((v) => v * 10),
    ]);
  });

  it("keep their heights, and a closing vertex that differs from the first", () => {
    const high = (p: Position, z: number) => [...p, z] as unknown as Position;
    const stored = ring(high(A, 1), high(B, 2), high(C, 3), high(A, 4));
    const shape = ring(a, b, c, a);
    expect(after(shape, stored, ring(a, put, c, a))).toEqual([
      [high(A, 1), PUT, high(C, 3), high(A, 4)],
    ]);
  });

  it("tell two neighbours apart that are one place on the map", () => {
    const B2: Position = [20.011, 10.021];
    expect(
      after(line(a, b, b, c), line(A, B, B2, C), line(a, b, put, c)),
    ).toEqual([A, B, PUT, C]);
  });

  it("keep their number when dragged, and no number is used twice", () => {
    const numbers = (...steps: Geometry[]) =>
      steps.reduce(originsFollowing, start(square, SQUARE)).ids;
    expect(numbers(ring(a, put, c, d, a))).toEqual([0, 1, 2, 3]);
    const added = ring(a, b, c, d, put, a);
    expect(numbers(added)).toEqual([0, 1, 2, 3, 4]);
    expect(numbers(added, square, added)).toEqual([0, 1, 2, 3, 5]);
  });

  it("have no origin in a geometry of another shape", () => {
    expect(originsOf(line(a, b), line(A, B, C))).toBeNull();
    expect(originsOf(line(a, b), ring(A, B, C, A))).toBeNull();
  });

  it("are one for a point", () => {
    const point = (coordinates: Position): Geometry => ({
      type: "Point",
      coordinates,
    });
    expect(after(point(a), point(A))).toEqual(A);
    expect(after(point(a), point(A), point(put))).toEqual(PUT);
  });
});
