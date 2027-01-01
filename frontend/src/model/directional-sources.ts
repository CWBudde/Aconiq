import { effectiveSourceType } from "./types";
import type { ModelFeature } from "./types";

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
  const listed = feature.properties?.["rls19_directional_sources"];
  if (effectiveSourceType(feature) === "area" || !Array.isArray(listed)) {
    return null;
  }

  return listed.flatMap((entry: unknown) => {
    if (typeof entry !== "object" || entry === null) return [];
    const own = entry as Record<string, unknown>;
    return [{ entry: own, line: own["centerline"] ?? own["coordinates"] }];
  });
}
