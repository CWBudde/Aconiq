/**
 * What the rest of the app knows about the finished drags on their way into the
 * model: whether there is one, and which were lost.
 *
 * The map's queue (`map/reshape-queue.ts`) says so here, and a save, the header
 * and the run dialog go by it. It is apart from the queue because those belong
 * to every page, and must not load the map's code for it.
 */

import { create } from "zustand";
import { useModelStore } from "./model-store";
import type { FeatureKind, Geometry } from "./types";

interface ReshapesOnTheirWay {
  /**
   * Whether a drag is on its way. It turns false only once the model holds what
   * became of the last one, and {@link losses} counts it if it was lost.
   *
   * Ctrl+Z takes such a drag back although it is no undo step yet, so the undo
   * button goes by this beside `canUndo`.
   */
  any: boolean;
  /** Counts the drags the model did not take: each `ReshapeFailure` there was. */
  losses: number;
}

export const useReshapesOnTheirWay = create<ReshapesOnTheirWay>(() => ({
  any: false,
  losses: 0,
}));

/**
 * A drag the model did not take because its projection failed.
 *
 * It is one for as long as the model holds the shape the drag was lost over. A
 * later drag of the feature, another edit of its shape, its deletion and another
 * model all put a different geometry object there, or none.
 */
export interface ReshapeFailure {
  id: string;
  kind: FeatureKind | "receiver";
  error: Error;
  /** The store's geometry object, by reference. */
  geometry: Geometry;
  crs: string;
  /**
   * Drags of the feature that ended before it, as the queue holds them: they
   * land without it.
   */
  ahead: readonly unknown[];
}

/**
 * One for each feature, the newest first. The queue fills it and takes out what
 * is none any more; closing the map's notice empties it.
 */
export const useReshapeFailures = create<{
  failures: readonly ReshapeFailure[];
}>(() => ({ failures: [] }));

/** Whether there is a {@link ReshapeFailure}. */
export const useReshapeLost = () =>
  useReshapeFailures((s) => s.failures.length > 0);

/**
 * Waits until no drag is on its way. Answers whether the model is then the one
 * the caller meant: not when a drag was lost, which ends the wait, nor when
 * another model or another CRS took the place of this one. A drag taken back is
 * not lost.
 *
 * It waits for as long as a projection does. Only in server mode is there a limit
 * to that (`capabilities.projectionLimitMs`).
 */
export function reshapesLanded(): Promise<boolean> {
  const { losses } = useReshapesOnTheirWay.getState();
  const { replacements, crs } = useModelStore.getState();
  return new Promise((resolve) => {
    const look = () => {
      const now = useReshapesOnTheirWay.getState();
      if (now.any && now.losses === losses) return;
      stop();
      const model = useModelStore.getState();
      resolve(
        now.losses === losses &&
          model.replacements === replacements &&
          model.crs === crs,
      );
    };
    const stop = useReshapesOnTheirWay.subscribe(look);
    look();
  });
}
