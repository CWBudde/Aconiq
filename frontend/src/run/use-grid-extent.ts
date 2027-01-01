/**
 * The extent the automatic receiver grid will cover, in metres, while the run
 * dialog is open.
 *
 * The dialog cannot simply read the store and count cells. The store holds
 * EPSG:4326 by default, and `grid_resolution_m` is metres: over a whole city
 * a geographic extent measures 0.05 units, so a 10 m grid over it would
 * preview as a single receiver and the field would read as though it cost
 * nothing. The run does not have that problem because `resolveComputeModel`
 * projects the workspace before any builder reads a coordinate — so this hook
 * calls that same function, not a projection of its own. The preview's extent
 * is the run's extent, and not an approximation of it.
 *
 * Calling it rather than `projectWorkspace` also means the two share its
 * memo, which is keyed on the workspace alone: opening the dialog warms the
 * projection the run then reuses, so the preview costs the round trip the run
 * was going to pay anyway. The transform is reached through `backend` rather
 * than through a kernel handle because the dialog has none and API mode has
 * no kernel at all; in browser mode it is the very same kernel call.
 *
 * The whole workspace is projected, not just the features that decide the
 * extent. The UTM zone is picked from the centre of all its geometries, so
 * projecting a subset could land the preview in a different zone than the run.
 *
 * The grid is laid over the sources the run computes, not every source in
 * the store: a run leaves out its rejected sources and those its standard
 * leaves out as another standard's — a rail line under RLS-19, a road under a
 * normative Schall 03 run — and both `aconiq run` and a browser run build the
 * automatic grid from what remains. Which those are is the run's answer
 * (`reviewSources`, through `useSourceReview`), handed in as `leftOut`; while
 * it is not in, `null` keeps every source, as the preview always did.
 *
 * Where a source lies is the standard's, too. An RLS-19 run moves a road's line
 * by its lanes and computes its directional sources instead of its geometry, so
 * that extent is the kernel's answer (`rls19SourceExtent`), from the code both
 * runs lay their grid with. The validation Worker gives it: it is there in API
 * mode, and it is free while a run computes. Without an answer the preview has
 * failed; it never falls back to the lines as drawn, which no run lays a grid
 * over. The other standards compute the geometry as it is, and for them nothing
 * is asked.
 *
 * It projects and asks again when the model changes and never when a parameter
 * does: resolution and padding are arithmetic on top of this, which is what
 * lets the count follow the field keystroke by keystroke without a round trip.
 *
 * The exact receiver count is the free half of "what will this run cost". The
 * other half is wall time, which cannot be derived from the count alone; it is
 * `useRunEstimate`'s, measured by the backend's own probe of the run. The
 * extent here still serves it: a suggested coarser spacing is counted over
 * this extent, with the arithmetic the run builds its grid from.
 */

import { useEffect, useRef, useState } from "react";
import { backend } from "@/api/backend";
import { resolveComputeModel } from "@/model/compute-crs";
import {
  drawnSourceExtent,
  getFeatureBBox,
  gridExtentFrom,
  resolveGridExtent,
  type GridExtent,
} from "@/model/grid-estimate";
import { useModelStore } from "@/model/model-store";
import { featuresToGeoJSON } from "@/model/to-geojson";
import type { ModelFeature } from "@/model/types";
import { rls19SourceExtentWithKernel } from "@/wasm/validation-kernel";

/** The only standard whose run lays its grid over other lines than the drawn. */
const RLS19_ROAD = "rls19-road";

/** Where the preview's extent is. */
export type GridExtentState =
  /** Nobody asked — the dialog is in custom-receiver mode. */
  | { status: "idle" }
  /** The backend cannot project, so no metric extent can be had. */
  | { status: "unavailable" }
  /** The projection, or the kernel's answer after it, is in flight. */
  | { status: "projecting" }
  /**
   * The model has no calculation area and no source, so there is nothing to
   * lay a grid over. A real state: the run refuses in it too.
   */
  | { status: "no-extent" }
  /** One of the two failed; the dialog says so rather than quoting a number. */
  | { status: "failed" }
  /** The extent, in the CRS the run will compute in. */
  | { status: "ready"; extent: GridExtent };

export function useGridExtent(
  enabled: boolean,
  leftOut: ReadonlySet<string> | null = null,
  standardId = RLS19_ROAD,
): GridExtentState {
  const features = useModelStore((s) => s.features);
  const receivers = useModelStore((s) => s.receivers);
  const calcArea = useModelStore((s) => s.calcArea);
  const crs = useModelStore((s) => s.crs);

  // Keyed on the ids, not the set: the caller may rebuild it without an id
  // changing, and that must not project again.
  const leftOutKey =
    leftOut === null ? null : JSON.stringify([...leftOut].sort());

  const [state, setState] = useState<GridExtentState>({ status: "idle" });

  // Monotonic and compared on arrival, as in `useInverseProjection`: a model
  // edited while a projection or the kernel's answer is out must not have the
  // earlier answer land on top of the later one.
  const requestRef = useRef(0);

  useEffect(() => {
    const request = (requestRef.current += 1);

    if (!enabled) {
      setState({ status: "idle" });
      return;
    }
    if (!backend.capabilities.canReprojectForDisplay) {
      setState({ status: "unavailable" });
      return;
    }
    const omitted = new Set(
      leftOutKey === null ? [] : (JSON.parse(leftOutKey) as string[]),
    );
    const computed = (model: { features: ModelFeature[] }) =>
      model.features.filter(
        (feature) => feature.kind === "source" && !omitted.has(feature.id),
      );

    // Asked before the transform, not after: an empty model has no coordinate
    // to send, and "there is nothing to lay a grid over" is true in every CRS.
    // A road may have its only coordinates in its directional lines.
    const sources = computed({ features });
    if (
      resolveGridExtent(
        calcArea,
        standardId === RLS19_ROAD
          ? drawnSourceExtent(sources)
          : getFeatureBBox(sources),
      ) === null
    ) {
      setState({ status: "no-extent" });
      return;
    }

    const extentInComputeCRS = async (): Promise<GridExtent | null> => {
      // The whole workspace is projected, as the run projects it — the zone is
      // picked from the centre of it all — and only then are the sources it
      // leaves out set aside, as the run sets them aside.
      const model = await resolveComputeModel(
        { transform: (req) => backend.transformCoordinates(req) },
        { features, receivers, calcArea, crs },
      );
      const area = resolveGridExtent(model.calcArea, null);
      // Stale answers are dropped below; a stale question is not worth asking.
      if (area !== null || requestRef.current !== request) return area;

      const projected = computed(model);
      if (standardId !== RLS19_ROAD) return getFeatureBBox(projected);
      const { extent, unreadable } = await rls19SourceExtentWithKernel({
        crs: model.projection.computeCRS,
        model: featuresToGeoJSON(projected),
      });
      if (unreadable !== undefined) throw new Error(unreadable);
      return gridExtentFrom(extent);
    };

    setState({ status: "projecting" });
    void extentInComputeCRS().then(
      (extent) => {
        if (requestRef.current !== request) return;
        setState(
          extent === null
            ? { status: "no-extent" }
            : { status: "ready", extent },
        );
      },
      () => {
        if (requestRef.current !== request) return;
        // The reason is deliberately dropped. A refused CRS reads as a wall of
        // Go error text, and this is a preview: the dialog says it cannot
        // estimate, and the run — which refuses in the same words — is where
        // the reader is owed the detail.
        setState({ status: "failed" });
      },
    );
  }, [enabled, features, receivers, calcArea, crs, leftOutKey, standardId]);

  return state;
}
