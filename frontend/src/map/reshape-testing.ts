// Finished drags and drawn shapes for the tests of what is said of them and who
// waits for them: real ones, without a map. How the map makes a drag is
// `use-geometry-edit.test.tsx`'s, and a shape `pages/map-drawn-shape.test.tsx`'s.

import { useModelStore } from "@/model/model-store";
import type { Geometry, Position } from "@/model/types";
import type { TransformRequest, TransformResponse } from "@/wasm/types";
import { acceptDrawn } from "./drawn-shape";
import { queueReshape, storedGeometry } from "./reshape-queue";
import type { Reshaped } from "./reshape-queue";
import { originsFollowing, originsOf } from "./vertex-origins";

/** A projection on its way, until the test answers it. */
interface Held {
  answer: () => void;
  fail: (reason?: string) => void;
}

/** What was asked, in the order the drags ended. Empty it before each test. */
export const held: Held[] = [];

/** Stands in for `backend.transformCoordinates`: made up, and held back. */
export function holdProjection(
  req: TransformRequest,
): Promise<TransformResponse> {
  return new Promise((resolve, reject) => {
    held.push({
      answer: () => {
        resolve({
          source_crs: req.source_crs,
          target_crs: req.target_crs,
          applied: true,
          coordinates: req.coordinates.map(projected),
        });
      },
      fail: (reason = "no answer") => {
        reject(new Error(reason));
      },
    });
  });
}

/** Where {@link holdProjection} puts a coordinate. */
export const projected = (degrees: number) => degrees * 1000;

/**
 * Takes hold of a point of the model. Every call of what it returns is one drag
 * that has ended; each later one holds those before it, as on the map.
 */
export function grab(id: string): (to: Position) => void {
  const { receivers, crs } = useModelStore.getState();
  const receiver = receivers.some((entry) => entry.id === id);
  const geometry = storedGeometry(id, receiver);
  const origins = geometry && originsOf(geometry, geometry);
  if (!geometry || !origins) throw new Error(`no ${id} in the model`);
  const reshaped: Reshaped = {
    id,
    receiver,
    origins,
    written: { geometry, ids: origins.ids },
  };
  return (to) => {
    const shape: Geometry = { type: "Point", coordinates: to };
    reshaped.origins = originsFollowing(reshaped.origins, shape);
    queueReshape(reshaped, shape, crs);
  };
}

/** Finishes a newly drawn point. */
export function drawPoint(): void {
  acceptDrawn("point", {
    type: "Feature",
    properties: {},
    geometry: { type: "Point", coordinates: [10, 51] },
  });
}
