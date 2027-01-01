import { goNumber } from "./normalize";
import { effectiveSourceType } from "./types";
import type { Geometry, ModelFeature, Position } from "./types";

/** The property that lists a road's directional lines. */
export const PROP_DIRECTIONAL_SOURCES = "rls19_directional_sources";

/** One line of a road, with the entry that states it. */
export interface DirectionalSource {
  /** The entry's own properties: its heights are read here, not off the road. */
  entry: Record<string, unknown>;
  /** The coordinate tree of its line. */
  line: unknown;
}

/**
 * The lines an RLS-19 run computes instead of a road's geometry, or null where
 * it computes the geometry.
 *
 * As the run reads `rls19_directional_sources`
 * (`extractRLS19DirectionalSourceSpecs`): null there means the property is not
 * set, a Parkplatz has none, and an entry's line is its `centerline`, or its
 * `coordinates` where that is missing or null. What the run refuses, it refuses
 * before anything here matters to it.
 */
export function directionalSources(
  feature: ModelFeature,
): DirectionalSource[] | null {
  const listed = feature.properties?.[PROP_DIRECTIONAL_SOURCES];
  if (effectiveSourceType(feature) === "area" || !Array.isArray(listed)) {
    return null;
  }

  return listed.flatMap((entry: unknown) => {
    if (typeof entry !== "object" || entry === null) return [];
    const own = entry as Record<string, unknown>;
    return [{ entry: own, line: own["centerline"] ?? own["coordinates"] }];
  });
}

/**
 * A road's directional lines as the map draws them: where the model has them,
 * with no lane offset. The model has to be in degrees, as the map's is.
 *
 * A line the map cannot draw whole is left out. Its findings are validation's,
 * and one position off the globe must not cost the map its view of the rest.
 */
export function drawnDirectionalLines(feature: ModelFeature): Position[][] {
  if (feature.kind !== "source") return [];
  return (directionalSources(feature) ?? []).flatMap(({ line }) => {
    if (!Array.isArray(line) || line.length < 2) return [];
    const positions = line.flatMap((position: unknown): Position[] => {
      if (!Array.isArray(position)) return [];
      const [x, y] = [goNumber(position[0]), goNumber(position[1])];
      return Math.abs(x) <= 180 && Math.abs(y) <= 90 ? [[x, y]] : [];
    });
    return positions.length === line.length ? [positions] : [];
  });
}

/** Whether a road states any line for an RLS-19 run to compute instead of it. */
export function hasDirectionalLines(feature: ModelFeature): boolean {
  return (directionalSources(feature) ?? []).some(({ line }) =>
    Array.isArray(line),
  );
}

/**
 * The geometries a road was given on the map while it had directional lines.
 *
 * Kept by identity, so that an undo, which puts the geometry from before back,
 * takes the mark away with it and a redo brings it back. It is not saved: a
 * road moved in an earlier session cannot be told from one that never was.
 */
const reshapedGeometries = new WeakSet<Geometry>();

/** Notes that `reshaped` has a new geometry and its directional lines the old. */
export function markLinesLeftBehind(reshaped: ModelFeature): void {
  if (hasDirectionalLines(reshaped)) reshapedGeometries.add(reshaped.geometry);
}

/** Whether the road was changed on the map and its directional lines stayed. */
export function linesLeftBehind(feature: ModelFeature): boolean {
  return (
    hasDirectionalLines(feature) && reshapedGeometries.has(feature.geometry)
  );
}
