/**
 * The newly drawn shape that is not in the model yet, and the one that was lost.
 *
 * `map/drawn-shape.ts` fills this, and the map shows it. It is not in the model
 * before its details are entered, so a save and a run do not wait for it, as
 * they do for a drag. It is apart from the map's code for the reason
 * `reshapes-on-their-way.ts` is: the header and the run dialog read it.
 */

import { create } from "zustand";
import type { Geometry } from "./types";

export interface DrawnShape {
  /**
   * In the model's CRS, and null while it is being projected. Then the shape
   * waits for its details, for which the map opens the dialog.
   */
  geometry: Geometry | null;
}

export const useDrawnShape = create<{
  /**
   * One at a time: the draw tools are paused while it is being projected, and
   * then lie under the dialog.
   */
  shape: DrawnShape | null;
  /** The newest failed projection, until the map's notice is closed. */
  failure: Error | null;
}>(() => ({ shape: null, failure: null }));
