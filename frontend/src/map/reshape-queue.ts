/**
 * Finished drags on their way into the model.
 *
 * Over a model in metres a drag is projected before it is written, and the user
 * drags on meanwhile. So the drags wait here, in the order they ended, and are
 * written in that order whatever the order of the answers: one that is answered
 * waits for those before it. Each is one undo step. One whose projection fails
 * leaves the queue; a later one of the same feature holds its shape too, and
 * writes both. Without a later one on its way the failed one is a
 * {@link ReshapeFailure}, which the map names.
 *
 * The queue belongs to the model and not to the page, like the undo stack: a
 * drag lands after the page was left, and before one made when it is open again.
 * So do the failures.
 */

import { create } from "zustand";
import { useModelStore } from "@/model/model-store";
import { useReshapesOnTheirWay } from "@/model/reshapes-on-their-way";
import type {
  FeatureKind,
  Geometry,
  ModelFeature,
  ModelReceiver,
  Position,
} from "@/model/types";
import { projectIntoModel } from "./use-inverse-projection";
import { withUntouchedVertices } from "./vertex-origins";
import type { VertexOrigins } from "./vertex-origins";

/**
 * What the model holds of a feature that is being reshaped, as of the last
 * write. All its drags share one: a later one is made over the writes of those
 * before it, whether they have landed or not.
 */
interface Written {
  /**
   * The store's geometry object, by reference. One that is not this object came
   * from somewhere else — an undo, a redo, another writer — and terra-draw's
   * copy is stale against it.
   */
  geometry: Geometry;
  /** The vertices of it, by their number in {@link VertexOrigins}. */
  ids: readonly number[];
  /**
   * An undo, a redo or a change of the CRS took out a drag on its way. Whatever
   * was made over these writes may contain that one, so none of it lands, and
   * terra-draw's copy is as stale as against another geometry.
   */
  dropped?: true;
}

/** A feature in terra-draw's hands, and what the model holds of it. */
export interface Reshaped {
  id: string;
  /** Receivers are a separate store array with a separate command. */
  receiver: boolean;
  /** Which of the vertices terra-draw holds are still the model's. */
  origins: VertexOrigins;
  written: Written;
}

/** A finished drag. */
export interface Reshape extends Reshaped {
  /** Terra-draw's copy when the drag ended. */
  shape: Geometry;
  /** The same in the model's CRS, once the projection has answered. */
  projected: Geometry | null;
  /** A later one, which holds this shape too, has failed: what there is to say. */
  superseded: boolean;
}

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
  /** The store's geometry object, by reference as in {@link Written}. */
  geometry: Geometry;
  crs: string;
  /** Drags of the feature that ended before it: they land without it. */
  ahead: readonly Reshape[];
}

/** One for each feature, the newest first. */
export const useReshapeFailures = create<{
  failures: readonly ReshapeFailure[];
}>(() => ({ failures: [] }));

let queue: readonly Reshape[] = [];

const warnOfLoss = (event: BeforeUnloadEvent) => {
  event.preventDefault();
};

/**
 * Says whether a drag is on its way, after every change of the queue. Last of
 * all, because a save goes ahead at the moment there is none: the drag that left
 * the queue is then in the model, or has been counted as lost.
 *
 * The model does not count as changed by a drag that is still on its way, so the
 * warning before the tab is closed (`use-autosave.ts`) would not come for it.
 */
function publishQueue(): void {
  useReshapesOnTheirWay.setState({ any: queue.length > 0 });
  if (queue.length > 0) window.addEventListener("beforeunload", warnOfLoss);
  else window.removeEventListener("beforeunload", warnOfLoss);
}

function stored(
  id: string,
  receiver: boolean,
): ModelFeature | ModelReceiver | undefined {
  const { features, receivers } = useModelStore.getState();
  return (receiver ? receivers : features).find((entry) => entry.id === id);
}

/** The store's own geometry for a feature or receiver, by reference. */
export function storedGeometry(id: string, receiver: boolean): Geometry | null {
  return stored(id, receiver)?.geometry ?? null;
}

/** Whether terra-draw's copy still is the model's shape and drags made over it. */
export const isCurrent = ({ id, receiver, written }: Reshaped) =>
  written.dropped !== true && storedGeometry(id, receiver) === written.geometry;

/** Writes `geometry`, terra-draw's copy in the model's CRS, into the model. */
export function writeReshape(reshaped: Reshaped, geometry: Geometry): void {
  const { id, receiver, origins, written } = reshaped;
  // The shape was made over one that another edit has replaced, or removed, or
  // contains a drag that was taken back.
  if (!isCurrent(reshaped)) return;

  const next = withUntouchedVertices(origins, geometry);
  const store = useModelStore.getState();
  if (receiver) {
    if (next.type !== "Point") return;
    store.updateReceiverGeometry(id, next.coordinates as Position);
  } else {
    const places = new Map(written.ids.map((vertex, at) => [vertex, at]));
    store.updateFeatureGeometry(
      id,
      next,
      origins.ids.map((vertex) => places.get(vertex) ?? -1),
    );
  }

  // Read back rather than remember what was handed over: the store may build a
  // geometry of its own, for a receiver and for a line with heights.
  written.geometry = storedGeometry(id, receiver) ?? written.geometry;
  written.ids = origins.ids;
}

/** Projects a finished drag, once, and writes it when its turn has come. */
export function queueReshape(
  { id, receiver, origins, written }: Reshaped,
  shape: Geometry,
  crs: string,
): void {
  const reshape: Reshape = {
    id,
    receiver,
    origins,
    written,
    shape,
    projected: null,
    superseded: false,
  };
  queue = [...queue, reshape];
  publishQueue();
  projectIntoModel(
    shape,
    crs,
    (projected) => {
      reshape.projected = projected;
      writeAnswered();
    },
    (error) => {
      const at = queue.indexOf(reshape);
      // Dropped meanwhile, which is not a loss.
      if (at === -1) return;
      const ahead = queue.slice(0, at);
      const after = queue.slice(at + 1);
      queue = [...ahead, ...after];
      // Not by the id: one made over a shape that was replaced since is no part
      // of this one, and is never written.
      const ofShape = (other: Reshape) => other.written === written;
      const contained = ahead.filter(ofShape);
      for (const other of contained) other.superseded = true;
      // A later one holds this shape too: it may still land, or has failed.
      if (!reshape.superseded && !after.some(ofShape)) {
        reportFailure(reshape, error, crs, contained);
      }
      writeAnswered();
    },
  );
}

function reportFailure(
  reshape: Reshape,
  error: Error,
  crs: string,
  ahead: readonly Reshape[],
): void {
  const item = stored(reshape.id, reshape.receiver);
  if (item === undefined || !isCurrent(reshape)) return;
  const { id, geometry } = item;
  const kind = "kind" in item ? item.kind : "receiver";
  useReshapeFailures.setState(({ failures }) => ({
    failures: [
      { id, kind, error, geometry, crs, ahead },
      ...failures.filter((other) => other.id !== id || other.kind !== kind),
    ],
  }));
  useReshapesOnTheirWay.setState(({ losses }) => ({ losses: losses + 1 }));
}

/** Takes out the failures that are none any more: {@link ReshapeFailure}. */
function dropSettledFailures(): void {
  const { crs } = useModelStore.getState();
  useReshapeFailures.setState(({ failures }) => ({
    failures: failures.filter(
      (failure) =>
        failure.crs === crs &&
        storedGeometry(failure.id, failure.kind === "receiver") ===
          failure.geometry,
    ),
  }));
}

/** The last drag of a feature that is on its way, if the model still takes it. */
export function lastQueued(id: string, receiver: boolean): Reshape | undefined {
  return queue
    .filter((r) => r.id === id && r.receiver === receiver && isCurrent(r))
    .at(-1);
}

/** One the model takes no more is not waited for. */
const isAwaited = (reshape: Reshape) =>
  reshape.projected === null && isCurrent(reshape);

function writeAnswered(): void {
  try {
    for (let first = queue[0]; first !== undefined; first = queue[0]) {
      if (isAwaited(first)) break;
      queue = queue.slice(1);
      if (first.projected === null) continue;
      writeReshape(first, first.projected);
      for (const failure of useReshapeFailures.getState().failures) {
        if (failure.ahead.includes(first)) {
          failure.geometry = first.written.geometry;
        }
      }
      useModelStore.getState().sealHistory();
    }
  } finally {
    // Also after a write that threw: a save and a run wait for this.
    publishQueue();
    // Only such a write leaves one that could be written, and no answer is to
    // come that would do it.
    const next = queue[0];
    if (next !== undefined && !isAwaited(next)) queueMicrotask(writeAnswered);
  }
}

useModelStore.subscribe((now, before) => {
  // Later, because this may be a write of `writeAnswered`, which still has to
  // tell the failures behind it what the model holds now.
  if (useReshapeFailures.getState().failures.length > 0) {
    queueMicrotask(dropSettledFailures);
  }
  // An undo takes the step before a drag that has not landed, and a write after
  // it would take the redo of that away; so the drag counts as undone with it.
  // What is projected for a CRS the model has left must not be written either.
  if (now.historyMoves !== before.historyMoves || now.crs !== before.crs) {
    for (const { written } of queue) written.dropped = true;
    queue = [];
    publishQueue();
    return;
  }
  // Another edit may have replaced or removed the shape the others wait for. They
  // are written after it and not within it, where it is not on the undo stack yet.
  const first = queue[0];
  if (first !== undefined && !isCurrent(first)) queueMicrotask(writeAnswered);
});
