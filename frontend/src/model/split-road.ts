/**
 * One road split into its two direction groups (P18 E1).
 *
 * The two lines, their `lane_count`, `split_from` and divided traffic counts
 * are `roadsplit.Split`'s — through the WASM kernel in browser mode and
 * `POST /api/v1/sources/split-road` in API mode. The browser offsets no road
 * of its own; what is here is the move into the compute CRS and back, the
 * same one `@/facade/place-window` makes for a window.
 */

import type { Backend } from "@/api/backend";
import {
  projectWorkspace,
  resolveComputeModel,
  type Workspace,
} from "./compute-crs";
import { normalizeModelGeoJSON } from "./normalize";
import { featuresToGeoJSON } from "./to-geojson";
import type { GeoJSONFeatureCollection, ModelFeature } from "./types";

export interface SplitRoadOptions {
  forwardLanes: number;
  backwardLanes: number;
  /** The forward group's share of the traffic, in [0, 1]. */
  forwardShare: number;
}

/**
 * Splits the road `featureId` and returns the two roads in the workspace's
 * CRS, forward first.
 *
 * It asks in the compute CRS a run would use — `roadsplit` refuses a
 * geographic one, because a lane is metres wide — and moves the answer back
 * as a save through another CRS moves it. An id the answer names that the
 * model already holds is refused: two features under one id is a
 * `feature.id.duplicate` the run would refuse later.
 */
export async function splitRoadFeature(
  backend: Pick<Backend, "splitRoad" | "transformCoordinates">,
  workspace: Workspace,
  featureId: string,
  options: SplitRoadOptions,
): Promise<ModelFeature[]> {
  const transform = (req: Parameters<Backend["transformCoordinates"]>[0]) =>
    backend.transformCoordinates(req);
  const { features, projection } = await resolveComputeModel(
    { transform },
    workspace,
  );
  const road = features.find((f) => f.id === featureId);
  if (road === undefined) {
    throw new Error(`feature "${featureId}" is not in the model`);
  }

  const [feature] = featuresToGeoJSON([road]).features;
  const answer = await backend.splitRoad({
    crs: projection.computeCRS,
    feature,
    forward_lanes: options.forwardLanes,
    backward_lanes: options.backwardLanes,
    forward_share: options.forwardShare,
  });

  const split = normalizeModelGeoJSON({
    type: "FeatureCollection",
    features: answer.features,
  } as GeoJSONFeatureCollection).features.map((f) => {
    // `id`, `kind` and `source_type` are the feature's own fields in the
    // store, not properties; `featuresToGeoJSON` writes them back on save.
    const properties = { ...f.properties };
    delete properties.id;
    delete properties.kind;
    delete properties.source_type;
    return { ...f, properties };
  });

  const taken = new Set(
    [...workspace.features, ...workspace.receivers]
      .map((f) => f.id)
      .filter((id) => id !== featureId),
  );
  const clash = split.find((f) => taken.has(f.id));
  if (clash !== undefined) {
    throw new Error(`the model already holds a feature "${clash.id}"`);
  }

  if (!projection.applied) return split;

  const back = await projectWorkspace(
    transform,
    {
      features: split,
      receivers: [],
      calcArea: null,
      crs: projection.computeCRS,
    },
    workspace.crs,
  );
  return back.features;
}

const ONEWAY_VALUES = new Set(["yes", "true", "1", "-1"]);

/** Whether OSM tagged the road one-way (`osm_oneway`), as the import reads it. */
export function isTaggedOneway(feature: ModelFeature): boolean {
  const value = feature.properties?.["osm_oneway"];
  return typeof value === "string" && ONEWAY_VALUES.has(value);
}

function lanesTag(feature: ModelFeature, key: string): number | undefined {
  const value = feature.properties?.[key];
  return typeof value === "number" && Number.isInteger(value) && value >= 1
    ? value
    : undefined;
}

/**
 * The lane counts the split dialog opens with: OSM's `lanes:forward` /
 * `lanes:backward` where both are tagged, else half of `lanes` per direction,
 * rounded up, else one each.
 */
export function splitLanePrefill(feature: ModelFeature): {
  forward: number;
  backward: number;
} {
  const forward = lanesTag(feature, "osm_lanes_forward");
  const backward = lanesTag(feature, "osm_lanes_backward");
  if (forward !== undefined && backward !== undefined) {
    return { forward, backward };
  }
  const total = lanesTag(feature, "osm_lanes");
  if (total !== undefined) {
    const each = Math.max(1, Math.ceil(total / 2));
    return { forward: forward ?? each, backward: backward ?? each };
  }
  return { forward: forward ?? 1, backward: backward ?? 1 };
}
