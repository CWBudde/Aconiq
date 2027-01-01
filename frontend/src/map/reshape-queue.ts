/**
 * Finished drags on their way into the model.
 *
 * Over a model in metres a drag is projected before it is written, and the user
 * drags on meanwhile. So the drags wait here, in the order they ended, and are
 * written in that order whatever the order of the answers: one that is answered
 * waits for those before it. Each is one undo step. One whose projection fails
 * leaves the queue; a later one of the same feature holds its shape too, and
 * writes both.
 *
 * The queue belongs to the model and not to the page, like the undo stack: a
 * drag lands after the page was left, and before one made when it is open again.
 */

import { useModelStore } from "@/model/model-store";
import type { Geometry, Position } from "@/model/types";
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
  /** Taken out by an undo, a redo or a change of the CRS. */
  dropped: boolean;
}

let queue: readonly Reshape[] = [];

const warnOfLoss = (event: BeforeUnloadEvent) => {
  event.preventDefault();
};

/**
 * The model does not count as changed by a drag that is still on its way, so the
 * warning before the tab is closed (`use-autosave.ts`) would not come for it.
 */
function setQueue(next: readonly Reshape[]): void {
  queue = next;
  if (queue.length > 0) window.addEventListener("beforeunload", warnOfLoss);
  else window.removeEventListener("beforeunload", warnOfLoss);
}

/** The store's own geometry for a feature or receiver, by reference. */
export function storedGeometry(id: string, receiver: boolean): Geometry | null {
  const state = useModelStore.getState();
  const geometry = receiver
    ? state.receivers.find((r) => r.id === id)?.geometry
    : state.features.find((f) => f.id === id)?.geometry;
  return geometry ?? null;
}

const isCurrent = ({ id, receiver, written }: Reshaped) =>
  storedGeometry(id, receiver) === written.geometry;

/** Writes `geometry`, terra-draw's copy in the model's CRS, into the model. */
export function writeReshape(reshaped: Reshaped, geometry: Geometry): void {
  const { id, receiver, origins, written } = reshaped;
  // The shape was made over one that another edit has replaced, or removed.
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
): Reshape {
  const reshape: Reshape = {
    id,
    receiver,
    origins,
    written,
    shape,
    projected: null,
    dropped: false,
  };
  setQueue([...queue, reshape]);
  projectIntoModel(
    shape,
    crs,
    (projected) => {
      reshape.projected = projected;
      writeAnswered();
    },
    () => {
      setQueue(queue.filter((other) => other !== reshape));
      writeAnswered();
    },
  );
  return reshape;
}

/** The last drag of a feature that is on its way, if the model still takes it. */
export function lastQueued(id: string, receiver: boolean): Reshape | undefined {
  return queue
    .filter((r) => r.id === id && r.receiver === receiver && isCurrent(r))
    .at(-1);
}

function writeAnswered(): void {
  for (let first = queue[0]; first !== undefined; first = queue[0]) {
    // One the model takes no more is not waited for.
    if (first.projected === null && isCurrent(first)) return;
    setQueue(queue.slice(1));
    if (first.projected === null) continue;
    writeReshape(first, first.projected);
    useModelStore.getState().sealHistory();
  }
}

useModelStore.subscribe((now, before) => {
  // An undo takes the step before a drag that has not landed, and a write after
  // it would take the redo of that away; so the drag counts as undone with it.
  // What is projected for a CRS the model has left must not be written either.
  if (now.historyMoves !== before.historyMoves || now.crs !== before.crs) {
    for (const reshape of queue) reshape.dropped = true;
    setQueue([]);
    return;
  }
  // Another edit may have replaced or removed the shape the others wait for. They
  // are written after it and not within it, where it is not on the undo stack yet.
  const first = queue[0];
  if (first !== undefined && !isCurrent(first)) queueMicrotask(writeAnswered);
});
