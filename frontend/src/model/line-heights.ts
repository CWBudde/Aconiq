import { directionalSources } from "./directional-sources";
import type { Geometry, ModelFeature, Position } from "./types";

/** A position with the height GeoJSON allows it and `Position` does not name. */
export type Vertex = [x: number, y: number, z?: number];

/** The list of heights a line may carry beside its coordinates. */
const PROP_ELEVATIONS = "centerline_elevations";

/**
 * A reshaped line with the heights of the one it replaces.
 *
 * The map edits in two dimensions, so a dragged or added vertex arrives without
 * a height, and `centerline_elevations` keeps its old length. An RLS-19 run
 * refuses both. Vertices that stay keep their height, a new one gets the height
 * between its neighbours, and a removed one takes its own with it.
 *
 * `origins` names for each vertex the one of the line before that it is, moved
 * or not, and -1 for an added one. Without it they are found by the best fit.
 *
 * Heights that did not fit the line before are left alone: there is nothing to
 * tell which vertex they belong to.
 */
export function reshapedFeature(
  previous: ModelFeature,
  geometry: Geometry,
  origins?: readonly number[],
): ModelFeature {
  const next: ModelFeature = { ...previous, geometry };
  if (
    previous.geometry.type !== "LineString" ||
    geometry.type !== "LineString"
  ) {
    return next;
  }
  const before = previous.geometry.coordinates as Vertex[];
  const after = geometry.coordinates as Vertex[];
  const from = origins ?? fittedOrigins(before, after);

  const z = heightsOf(before.map((position) => position[2]));
  if (z !== null) {
    const carried = carryHeights(after, z, from);
    next.geometry = {
      ...geometry,
      coordinates: after.map((p, i) => [
        p[0],
        p[1],
        carried[i] ?? 0,
        // Nothing reads what may follow a height, and a save keeps it.
        ...(p as readonly number[]).slice(3),
      ]) as unknown as Position[],
    };
  }

  const listed = previous.properties?.[PROP_ELEVATIONS];
  const list = Array.isArray(listed) ? heightsOf(listed) : null;
  if (list !== null && list.length === before.length) {
    next.properties = {
      ...previous.properties,
      [PROP_ELEVATIONS]: carryHeights(after, list, from),
    };
  }
  return next;
}

/**
 * The heights as numbers, or null unless every one is. A number written as text
 * is one, as it is to a run.
 */
function heightsOf(values: readonly unknown[]): number[] | null {
  const heights = values
    .map((v) => (typeof v === "string" && v.trim() !== "" ? Number(v) : v))
    .filter((v): v is number => typeof v === "number" && Number.isFinite(v));
  return heights.length > 0 && heights.length === values.length
    ? heights
    : null;
}

/** Each vertex's own height, and an added one's between its neighbours'. */
function carryHeights(
  after: readonly Vertex[],
  heights: readonly number[],
  from: readonly number[],
): number[] {
  return after.map((_, i) => {
    const own = heights[from[i] ?? -1];
    if (own !== undefined) return own;

    const isOld = (at: number) => heights[from[at] ?? -1] !== undefined;
    let first = i;
    while (first >= 0 && !isOld(first)) first--;
    let last = i;
    while (last < after.length && !isOld(last)) last++;
    const left = heights[from[first] ?? -1];
    const right = heights[from[last] ?? -1];
    if (left === undefined || right === undefined) return left ?? right ?? 0;
    const total = lengthBetween(after, first, last);
    const share = total > 0 ? lengthBetween(after, first, i) / total : 0;
    return left + (right - left) * share;
  });
}

function lengthBetween(
  line: readonly Vertex[],
  first: number,
  last: number,
): number {
  let length = 0;
  for (let i = first + 1; i <= last; i++) {
    length += distance(line[i - 1], line[i]);
  }
  return length;
}

/** The origins if one run of vertices was added or removed, or none was. */
function fittedOrigins(
  before: readonly Vertex[],
  after: readonly Vertex[],
): number[] {
  const added = after.length - before.length;
  const at = added === 0 ? after.length : changedAt(before, after);
  return after.map((_, i) => {
    if (i < at) return i;
    return i < at + added ? -1 : i - added;
  });
}

/**
 * Where the one run of added or removed vertices starts.
 *
 * By the best fit of all others and not by equality: vertices that did not move
 * may come back from a projection, off by a rounding.
 */
function changedAt(
  before: readonly Vertex[],
  after: readonly Vertex[],
): number {
  const [short, long] =
    before.length < after.length ? [before, after] : [after, before];
  const shift = long.length - short.length;
  let misfit = short.reduce(
    (sum, p, i) => sum + distance(p, long[i + shift]),
    0,
  );
  let best = 0;
  let least = misfit;
  short.forEach((p, i) => {
    misfit += distance(p, long[i]) - distance(p, long[i + shift]);
    if (misfit < least) {
      least = misfit;
      best = i + 1;
    }
  });
  return best;
}

function distance(a: Vertex | undefined, b: Vertex | undefined): number {
  return a === undefined || b === undefined
    ? 0
    : Math.hypot(a[0] - b[0], a[1] - b[1]);
}

/**
 * Whether any road or Parkplatz states a height other than 0, the sources
 * `leftOut` of the run aside. For a notice only: what a run reads as a height is
 * the kernel's.
 */
export function sourcesCarryHeights(
  features: readonly ModelFeature[],
  leftOut: ReadonlySet<string> | null = null,
): boolean {
  const isHeight = (value: unknown) => value != null && Number(value) !== 0;
  const anyZ = (tree: unknown): boolean =>
    Array.isArray(tree) &&
    // A position, its x written as text or not; the run reads both.
    (Array.isArray(tree[0]) ? tree.some(anyZ) : isHeight(tree[2]));
  const stated = (properties: Record<string, unknown> = {}): boolean => {
    const { elevation_m: elevation, [PROP_ELEVATIONS]: list } = properties;
    return isHeight(elevation) || (Array.isArray(list) && list.some(isHeight));
  };

  return features.some((feature) => {
    if (feature.kind !== "source" || leftOut?.has(feature.id)) return false;
    const directional = directionalSources(feature);
    if (directional !== null) {
      return directional.some(({ entry, line }) => stated(entry) || anyZ(line));
    }
    return (
      stated(feature.properties) ||
      (feature.geometry.type.endsWith("LineString") &&
        anyZ(feature.geometry.coordinates))
    );
  });
}
