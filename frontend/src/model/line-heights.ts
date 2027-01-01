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
 * Heights that did not fit the line before are left alone: there is nothing to
 * tell which vertex they belong to.
 */
export function reshapedFeature(
  previous: ModelFeature,
  geometry: Geometry,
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

  const z = heightsOf(before.map((position) => position[2]));
  if (z !== null) {
    const carried = carryHeights(before, after, z);
    next.geometry = {
      ...geometry,
      coordinates: after.map((p, i) => [
        p[0],
        p[1],
        carried[i] ?? 0,
      ]) as unknown as Position[],
    };
  }

  const listed = previous.properties?.[PROP_ELEVATIONS];
  const list = Array.isArray(listed) ? heightsOf(listed) : null;
  if (list !== null && list.length === before.length) {
    next.properties = {
      ...previous.properties,
      [PROP_ELEVATIONS]: carryHeights(before, after, list),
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

function carryHeights(
  before: readonly Vertex[],
  after: readonly Vertex[],
  heights: readonly number[],
): number[] {
  const added = after.length - before.length;
  if (added === 0) return [...heights];
  const at = changedAt(before, after);
  if (added < 0) return heights.filter((_, i) => i < at || i >= at - added);

  const left = heights[at - 1];
  const right = heights[at];
  // Distances along the new line, from the vertex before the added ones.
  const along = [0];
  for (let i = at; i <= at + added && i < after.length; i++) {
    along.push((along.at(-1) ?? 0) + distance(after[i - 1], after[i]));
  }
  const total = along[added + 1] ?? 0;
  const between = Array.from({ length: added }, (_, i) => {
    if (left === undefined || right === undefined) return left ?? right ?? 0;
    const share = total > 0 ? (along[i + 1] ?? 0) / total : 0;
    return left + (right - left) * share;
  });
  return [...heights.slice(0, at), ...between, ...heights.slice(at)];
}

/**
 * Where the one run of added or removed vertices starts.
 *
 * By the best fit of all others and not by equality: over a metric model the
 * vertices that did not move come back from a projection, off by a rounding.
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
