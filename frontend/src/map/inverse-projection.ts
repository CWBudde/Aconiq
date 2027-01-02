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
 * A store already in {@link DISPLAY_CRS} needs no transform. The callers do not
 * ask for one there, and stay synchronous.
 *
 * There is deliberately one implementation, {@link projectIntoModel}, and two
 * callers: `drawn-shape.ts` for a newly drawn shape, of which there is one at a
 * time, and `reshape-queue.ts` for reshaped features, of which there can be many.
 * Both drop what is on its way when the CRS changes, and the projection checks it
 * once more before it hands anything over.
 */

import { ServerTimeout, isServerUnreachable } from "@/api/api-error";
import { backend, isRunCancelled } from "@/api/backend";
import { projectGeometry } from "@/model/compute-crs";
import { useModelStore } from "@/model/model-store";
import type { Geometry } from "@/model/types";
import { failureText } from "@/ui/failure-text";
import { DISPLAY_CRS } from "./display-model";
import { m } from "@/i18n/messages";

/**
 * Projects a WGS84 geometry into `crs`, the one the store is in, and hands it to
 * `deliver`, or to nobody if the store has left that CRS meanwhile.
 *
 * It fails after `capabilities.projectionLimitMs`, because a save, a run, later
 * drags and the draw tools wait for it, and nothing it brings after that counts.
 * What is returned drops it: then neither function is called any more.
 */
export function projectIntoModel(
  geometry: Geometry,
  crs: string,
  deliver: (geometry: Geometry) => void,
  fail: (error: Error) => void,
): () => void {
  const request = new AbortController();
  let over = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const end = () => {
    over = true;
    clearTimeout(timer);
  };
  const drop = () => {
    end();
    request.abort();
  };
  const limitMs = backend.capabilities.projectionLimitMs;
  if (limitMs !== null) {
    timer = setTimeout(() => {
      drop();
      fail(new ServerTimeout(limitMs));
    }, limitMs);
  }
  void projectGeometry(
    (req) => backend.transformCoordinates(req, request.signal),
    geometry,
    DISPLAY_CRS,
    crs,
  ).then(
    (projected) => {
      if (over) return;
      end();
      // The store's CRS as of now, not as of the request. The callers drop what
      // is on its way when it changes; writing is the irreversible half, so it
      // is checked twice.
      if (useModelStore.getState().crs !== crs) return;
      deliver(projected.geometry);
    },
    (error: unknown) => {
      if (over) return;
      end();
      fail(error instanceof Error ? error : new Error(String(error)));
    },
  );
  return drop;
}

/**
 * Why a projection failed, for the notice that names what was lost. Asked when
 * that is rendered, because the language can change while it stands. What has no
 * sentence here says it itself.
 */
export function projectionFailureReason(error: Error): string {
  if (isServerUnreachable(error)) return m.error_server_unreachable();
  if (error instanceof ServerTimeout) return m.error_server_timeout();
  if (isRunCancelled(error)) return m.error_projection_cancelled();
  return failureText(error);
}
