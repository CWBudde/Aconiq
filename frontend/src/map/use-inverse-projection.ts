/**
 * The one place a coordinate travels from the map into the model.
 *
 * `display-model.ts` states the invariant this file is the exception to: the
 * map is a projection *of* the model, never a source *for* it. Editing geometry
 * is the deliberate exception, and it only works in one direction — terra-draw
 * emits WGS84 whatever the store holds, so a shape drawn or dragged over a
 * project in EPSG:25832 arrives in degrees and has to be moved into the store's
 * CRS before anything writes it. Until `POST /api/v1/transform` landed there was
 * no inverse in API mode at all, and drawing was simply switched off over a
 * metric model.
 *
 * The projection is `aconiq.transform`'s, reached through
 * `backend.transformCoordinates`, and the target CRS is **explicit** rather than
 * `"auto"`: the store's CRS is not a question the kernel gets to answer here,
 * and an `auto` request would resolve a zone from the shape instead of
 * honouring the one the model is already in.
 *
 * A store already in {@link DISPLAY_CRS} takes no transform and stays
 * synchronous, which is the common path and the one where the new-feature
 * dialog must open on the same tick the shape is finished.
 *
 * There is deliberately one implementation, {@link projectIntoModel}, and two
 * callers: {@link useInverseProjection} for a finished shape, of which only the
 * newest counts, and `reshape-queue.ts` for reshaped features, of which each
 * one does. Both drop what is on its way when the CRS changes, and the
 * projection checks it once more before it hands anything over.
 */

import { useCallback, useEffect, useRef, useState } from "react";
import { isServerUnreachable } from "@/api/api-error";
import { backend, isKernelLoadFailure, isRunCancelled } from "@/api/backend";
import { projectGeometry } from "@/model/compute-crs";
import { useModelStore } from "@/model/model-store";
import type { Geometry } from "@/model/types";
import { DISPLAY_CRS } from "./display-model";
import { m } from "@/i18n/messages";

/** Where a map-side shape is on its way into the store. */
export type InverseProjectionStatus =
  | { status: "idle" }
  | { status: "projecting"; targetCRS: string }
  | { status: "failed"; targetCRS: string; error: Error };

export interface InverseProjection {
  /** The CRS the store holds, which is what `project` targets. */
  crs: string;
  status: InverseProjectionStatus;
  /**
   * Takes a WGS84 geometry and hands `deliver` the same geometry in the store's
   * CRS — synchronously where the store is already in {@link DISPLAY_CRS}, and
   * otherwise once the transform answers.
   *
   * `deliver` runs with coordinates in the store's CRS, or not at all: a failed
   * or superseded projection is reported through {@link status} and the shape is
   * dropped. Dropping it silently is what the old CRS gate was put there to
   * avoid, so the caller must make the outcome visible.
   */
  project: (geometry: Geometry, deliver: (geometry: Geometry) => void) => void;
  /** Clears a failure the reader has read. */
  dismiss: () => void;
}

/**
 * Projects a WGS84 geometry into `crs`, the one the store is in, and hands it to
 * `deliver`, or to nobody if the store has left that CRS meanwhile.
 */
export function projectIntoModel(
  geometry: Geometry,
  crs: string,
  deliver: (geometry: Geometry) => void,
  fail: (error: Error) => void,
): void {
  void projectGeometry(
    (req) => backend.transformCoordinates(req),
    geometry,
    DISPLAY_CRS,
    crs,
  ).then(
    (projected) => {
      // The store's CRS as of now, not as of the render that started this
      // request. The callers catch a CRS change too, the hook below only once
      // React has re-rendered; this catches one that lands in the window
      // between the store updating and that render. Writing here is the
      // irreversible half, so it is checked twice.
      if (useModelStore.getState().crs !== crs) return;
      deliver(projected.geometry);
    },
    (error: unknown) => {
      fail(error instanceof Error ? error : new Error(String(error)));
    },
  );
}

/**
 * Why a projection failed, for the notice that names what was lost. Asked when
 * that is rendered, because the language can change while it stands. What has no
 * sentence here says it itself.
 */
export function projectionFailureReason(error: Error): string {
  if (isServerUnreachable(error)) return m.error_server_unreachable();
  if (isRunCancelled(error)) return m.error_projection_cancelled();
  if (isKernelLoadFailure(error)) return m.error_kernel_not_loaded();
  return error.message;
}

export function useInverseProjection(): InverseProjection {
  const crs = useModelStore((s) => s.crs);
  const [status, setStatus] = useState<InverseProjectionStatus>({
    status: "idle",
  });

  // Monotonic and compared on arrival, as in `useDisplayModel`: a second shape
  // handed over while the first is still in flight, or a CRS change underneath
  // one, must not land the answer to the earlier question.
  const requestRef = useRef(0);

  // `project` is the only other place the token advances, so without this a CRS
  // change under a pending transform would leave the token matching and the
  // answer landing: coordinates projected for the CRS the store has just left,
  // written into the store that now declares a different one. Undoing a model
  // merge restores `previousCRS` and does exactly that.
  //
  // Clearing the status is the other half. A callback that bails leaves
  // whatever was last set standing, so dropping an answer without this would
  // strand the map on "projecting" for a shape nothing is going to deliver —
  // and `pages/map.tsx` keeps the toolbar disabled while that status is up.
  useEffect(() => {
    requestRef.current += 1;
    setStatus({ status: "idle" });
  }, [crs]);

  const project = useCallback(
    (geometry: Geometry, deliver: (geometry: Geometry) => void) => {
      if (crs === DISPLAY_CRS) {
        requestRef.current += 1;
        setStatus({ status: "idle" });
        deliver(geometry);
        return;
      }

      const request = (requestRef.current += 1);
      setStatus({ status: "projecting", targetCRS: crs });

      projectIntoModel(
        geometry,
        crs,
        (projected) => {
          if (requestRef.current !== request) return;
          setStatus({ status: "idle" });
          deliver(projected);
        },
        (error) => {
          if (requestRef.current !== request) return;
          setStatus({ status: "failed", targetCRS: crs, error });
        },
      );
    },
    [crs],
  );

  const dismiss = useCallback(() => {
    setStatus({ status: "idle" });
  }, []);

  return { crs, status, project, dismiss };
}
