/**
 * Which vertices of a shape on the map are still the model's.
 *
 * Terra-draw holds its own copy of a feature: in degrees, rounded to nine
 * decimals, without heights. Writing that copy back moves every vertex by a few
 * hundredths of a millimetre, the ones nobody touched among them. That is not
 * harmless: of two corners with the same easting, the rounding decides which
 * comes first, and the facades of a building are numbered from its smallest
 * corner (`geo.FacadeEdge`), so one drag could detach all its facade receivers.
 *
 * So a vertex is followed from the model's position through every change of the
 * copy, and one that was not touched is written back as the model had it. No
 * distance decides that: terra-draw returns an untouched vertex as the very
 * numbers it was given, and each of its changes is one run of vertices.
 */

import type { Geometry, Position } from "@/model/types";

export interface VertexOrigins {
  /** The map's vertices now, a ring without its closing one. */
  readonly drawn: readonly Position[];
  /** For each of them the model's position, or null where the user put it. */
  readonly stored: readonly (Position | null)[];
  /**
   * For each of them a number that stays with it, dragged or not, and that no
   * other vertex of the shape ever had: what an added one's neighbours are, and
   * which ones are gone, can then be told after any number of changes.
   */
  readonly ids: readonly number[];
  readonly nextId: number;
  /**
   * The model's first and last position of a ring: a closing vertex is kept as
   * it was, a height of its own included, while the first one is.
   */
  readonly seam: { first: Position; closing: Position } | null;
}

/** The one list of vertices terra-draw edits, a ring without its closing one. */
function verticesOf({ type, coordinates }: Geometry): Position[] {
  switch (type) {
    case "Point":
      return [coordinates as Position];
    case "LineString":
      return coordinates as Position[];
    case "Polygon":
      return (coordinates as Position[][])[0]?.slice(0, -1) ?? [];
    default:
      return [];
  }
}

/**
 * The origins of a shape just given to the map: `stored`, vertex by vertex.
 * Null if the two are not one shape, as when the map has not yet caught up with
 * an edit of the model.
 */
export function originsOf(
  shape: Geometry,
  stored: Geometry,
): VertexOrigins | null {
  const drawn = verticesOf(shape);
  const vertices = verticesOf(stored);
  if (shape.type !== stored.type || drawn.length !== vertices.length) {
    return null;
  }
  const first = vertices[0];
  const closing =
    stored.type === "Polygon"
      ? (stored.coordinates as Position[][])[0]?.at(-1)
      : undefined;
  return {
    drawn,
    stored: vertices,
    ids: vertices.map((_, i) => i),
    nextId: vertices.length,
    seam: first && closing ? { first, closing } : null,
  };
}

/**
 * The origins after one change on the map: the vertices before and after the
 * changed run keep theirs, and those in it have none any more. A run as long as
 * before was dragged, one of another length had vertices added or removed.
 */
export function originsFollowing(
  { drawn: before, stored, ids, nextId, seam }: VertexOrigins,
  shape: Geometry,
): VertexOrigins {
  const drawn = verticesOf(shape);
  const shorter = Math.min(before.length, drawn.length);
  let head = 0;
  while (head < shorter && samePlace(before[head], drawn[head])) head++;
  let tail = 0;
  while (
    tail < shorter - head &&
    samePlace(before.at(-1 - tail), drawn.at(-1 - tail))
  ) {
    tail++;
  }
  const replace = <T>(list: readonly T[], run: readonly T[]): T[] => [
    ...list.slice(0, head),
    ...run,
    ...list.slice(list.length - tail),
  ];
  const run = drawn.slice(head, drawn.length - tail);
  const dragged = drawn.length === before.length;
  return {
    drawn,
    stored: replace(
      stored,
      run.map(() => null),
    ),
    ids: dragged
      ? ids
      : replace(
          ids,
          run.map((_, i) => nextId + i),
        ),
    nextId: dragged ? nextId : nextId + run.length,
    seam,
  };
}

function samePlace(a: Position | undefined, b: Position | undefined): boolean {
  return a?.[0] === b?.[0] && a?.[1] === b?.[1];
}

/**
 * `geometry`, which is the map's shape in the model's CRS, with the model's own
 * position for every vertex that was not touched.
 */
export function withUntouchedVertices(
  { stored, seam }: VertexOrigins,
  geometry: Geometry,
): Geometry {
  const vertices = verticesOf(geometry).map((put, i) => stored[i] ?? put);
  const first = vertices[0];
  if (first === undefined) return geometry;
  switch (geometry.type) {
    case "Point":
      return { ...geometry, coordinates: first };
    case "Polygon": {
      const closing = first === seam?.first ? seam.closing : first;
      return { ...geometry, coordinates: [[...vertices, closing]] };
    }
    default:
      return { ...geometry, coordinates: vertices };
  }
}
