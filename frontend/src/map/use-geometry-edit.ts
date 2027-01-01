/**
 * Reshaping a feature that is already in the model.
 *
 * `useDraw` has always built `TerraDrawSelectMode` with draggable features and
 * draggable, deletable midpoints — it was simply never fed anything: nothing in
 * the app called `draw.addFeatures`, so select mode was armed over an empty
 * terra-draw store and clicking a feature did nothing. This hook is the feed.
 * While select mode is armed and the workspace has a feature selected, that
 * feature's geometry is handed to terra-draw, selected, dragged by the user, and
 * read back into the model.
 *
 * Six things are load-bearing.
 *
 * **The geometry comes from the display model, not from the store.** Terra-draw
 * draws on MapLibre and therefore in WGS84; the store may hold metres. The
 * page's one `useDisplayModel()` result is the model already projected for the
 * map, so taking the shape from there is what makes the handle the user grabs
 * land on the feature they can see. The way back is `projectIntoModel`, the same
 * transform a drawn shape takes, so the map still has exactly one path by which a
 * coordinate reaches the model. While a drag is on that way the display model
 * shows the shape before it, and the feature is armed with the dragged one.
 *
 * **There are two commit triggers, and which one applies is decided by the
 * store's CRS.** Over a model already in `DISPLAY_CRS` the inverse is the
 * identity, so every `change` commits straight away — free, and the map redraws
 * from the model as the drag happens. Over a metric model each commit would be
 * a `POST /api/v1/transform`, one per pointer move, so the latest display
 * geometry is held and projected **once**, when the gesture ends; then it waits
 * in `reshape-queue.ts` for its turn to be written. The asymmetry is deliberate:
 * the cheap path gets live feedback, the expensive one gets a single round trip,
 * and both produce exactly one undo step.
 *
 * **One gesture is one undo step, and `finish` is what ends a gesture.** Every
 * commit carries `geometry:<id>`, and `CommandStack` merges a run of same-key
 * commands keeping the newest `execute` and the oldest `undo` — see its
 * `execute` for why that asymmetry is the only correct one. `sealHistory()`
 * closes the run. The boundary is terra-draw's `finish`, which it fires from
 * its drag-end path and which leaves the feature selected: waiting for
 * `deselect` instead would seal once for a whole run of drags, and over a
 * metric model would leave every drag but the last unwritten.
 *
 * **A session outlives its own writes.** Over a metric model a drag is written
 * only when its projection has answered, and the next one may be under the
 * pointer by then. Each write also sends the display model back to "projecting".
 * Neither ends the session: terra-draw's copy is what was written, or is ahead
 * of it.
 *
 * **The model can move under an armed session, and terra-draw would not know.**
 * Its copy of the feature is its own; an undo, a redo or any other writer
 * changes the store without touching it, and the next `change` would commit the
 * stale copy straight back over the edit that just landed. So the geometry object
 * the store held after the last write is remembered, and a store geometry that
 * is no longer that object re-arms the session on the model's version and drops
 * a commit still on its way. Reference identity is exact here rather than approximate:
 * the remembered object is read back out of the store, and undo restores the
 * distinct object it captured. An undo or a redo also takes out the drags still on
 * their way, which changes no geometry; a session whose copy holds one of them is
 * armed again too, whatever became of the later drags it holds (`isCurrent`).
 *
 * **A vertex the user did not touch is written back as the model had it.**
 * Terra-draw's copy is rounded, and over a metric model projected besides; see
 * `vertex-origins.ts` for what writing it back whole does to a building.
 */

import { useCallback, useEffect, useRef, useState } from "react";
import { ValidateNotSelfIntersecting } from "terra-draw";
import { useModelStore } from "@/model/model-store";
import type { Geometry, ModelFeature, ModelReceiver } from "@/model/types";
import {
  isCurrent,
  lastQueued,
  queueReshape,
  storedGeometry,
  writeReshape,
} from "./reshape-queue";
import type { Reshaped } from "./reshape-queue";
import { originsFollowing, originsOf } from "./vertex-origins";
import { DISPLAY_CRS } from "./display-model";
import type { DisplayModel } from "./display-model";
import { useDrawContext } from "./use-draw-context";

/**
 * The geometry types terra-draw can edit.
 *
 * It models a point, a linestring and a polygon and nothing else, so a building
 * imported as a `MultiPolygon` — which `docs/geojson-schema-v1.md` allows — has
 * no editable form here. Refusing to arm on one is the honest answer: handing
 * terra-draw only the first ring would silently drop the rest of the feature on
 * the first commit.
 */
const EDITABLE: Record<string, string> = {
  Point: "point",
  LineString: "linestring",
  Polygon: "polygon",
};

/** Why the map cannot reshape the selected feature. */
export type ReshapeObstacle =
  /** Made of several parts. */
  | "parts"
  /** A polygon with a courtyard or another hole. */
  | "hole"
  /** A window, or a receiver on a facade: a place on its building's wall. */
  | "facade"
  /** Refused by terra-draw, or its id is not its own; the console says which. */
  | "refused";

/** What the editor says about reshaping the selected feature. */
export type ReshapeNote =
  | ReshapeObstacle
  /**
   * It has handles, but its outline crosses or touches itself. Terra-draw then
   * takes no drag of a corner after which it still does. It takes a corner
   * deleted or added, and the whole shape moved, which it does not check.
   */
  | "crossing";

/**
 * What in the feature itself keeps the map from reshaping it.
 *
 * A point on a facade is one of them because its facade key and a window's frame
 * say where it is, and a run goes by them. Dragged, it would keep both, and
 * validation, which compares the key with the building, would find nothing.
 */
function obstacleIn(
  item: ModelFeature | ModelReceiver,
): ReshapeObstacle | null {
  const { type, coordinates }: Geometry = item.geometry;
  const isReceiver = !("kind" in item);
  if (isReceiver ? item.properties?.["facade"] != null : item.kind === "window")
    return "facade";
  if (EDITABLE[type] === undefined) return "parts";
  return type === "Polygon" && coordinates.length > 1 ? "hole" : null;
}

/** The decimals of a degree terra-draw accepts by default: a tenth of a millimetre. */
const TERRA_DRAW_DECIMALS = 9;

/**
 * A geometry as terra-draw takes it: it rejects a position with a height, and one
 * with more decimals than its precision, which every projected one has. What
 * that takes from a vertex comes back with `withUntouchedVertices`, and a moved
 * or added one of a line gets its height from the model store
 * (`reshapedFeature`). Nothing reads a height of a point or an area.
 */
function forTerraDraw(geometry: Geometry): Geometry {
  const flat = (tree: unknown): unknown =>
    Array.isArray(tree)
      ? typeof tree[0] === "number"
        ? tree
            .slice(0, 2)
            .map((v) => Number(Number(v).toFixed(TERRA_DRAW_DECIMALS)))
        : tree.map(flat)
      : tree;
  return {
    type: geometry.type,
    coordinates: flat(geometry.coordinates) as Geometry["coordinates"],
  };
}

/** Whether terra-draw holds the corners of this shape back: {@link ReshapeNote}. */
function isCrossing(geometry: Geometry): boolean {
  // A line may cross itself (`use-draw.ts`).
  if (geometry.type !== "Polygon") return false;
  return !ValidateNotSelfIntersecting({
    type: "Feature",
    properties: {},
    geometry: geometry as GeoJSON.Polygon,
  }).valid;
}

/** What the hook is currently editing, and what it has not committed yet. */
interface EditSession extends Reshaped {
  /** The store's CRS; in `DISPLAY_CRS` a commit costs no transform. */
  crs: string;
  /**
   * The coordinates terra-draw last held, as text. It reports a change for a
   * mere selection too, which is not one of the shape.
   */
  drawn: string;
  /** The latest display-CRS geometry, held for the single deferred commit. */
  pending: Geometry | null;
}

export interface GeometryEditOptions {
  /** The page's one `useDisplayModel()` result — the model as the map draws it. */
  display: DisplayModel;
  /** The feature the workspace has selected, or null. */
  featureId: string | null;
  /**
   * Bumped by the page on every selection, including a repeat of the id already
   * selected.
   *
   * Without it a feature deselected on the map could not be picked up again: the
   * terra-draw copy is removed on deselect, so clicking the feature reaches only
   * MapLibre, which sets the same id the page already holds and changes no
   * dependency here.
   */
  selectionEpoch: number;
  /**
   * The page's `drawingDisabled`. A model the map cannot project cannot be
   * reshaped either — the same inverse transform that would refuse a drawn shape
   * would refuse this one, only after the user had already moved it.
   */
  disabled: boolean;
}

/**
 * Arms select mode on the selected feature. Answers what there is to say about
 * that, which is null where it just works, or has not been tried yet.
 */
export function useGeometryEdit({
  display,
  featureId,
  selectionEpoch,
  disabled,
}: GeometryEditOptions): ReshapeNote | null {
  const {
    activeMode,
    instanceEpoch,
    addFeatures,
    selectFeature,
    removeFeatures,
    getFeature,
    subscribeSelection,
  } = useDrawContext();

  const crs = useModelStore((s) => s.crs);
  const features = useModelStore((s) => s.features);
  const receivers = useModelStore((s) => s.receivers);
  const historyMoves = useModelStore((s) => s.historyMoves);
  const sealHistory = useModelStore((s) => s.sealHistory);

  const sessionRef = useRef<EditSession | null>(null);
  // Deselected on the map. The page does not learn of that, so this keeps the
  // feature from being armed again before it is selected again, when a drag of it
  // has landed and the display model is ready once more.
  const deselectedRef = useRef(false);

  // Re-arming on a model edit the session did not make. Bumped rather than
  // acted on directly: re-arming *is* the arming effect, and duplicating its
  // add/select here would be a second place for terra-draw's copy to come from.
  const [resyncEpoch, setResyncEpoch] = useState(0);

  // Read through a ref, so that a model edit does not re-run the arming effect.
  const displayRef = useRef(display);
  displayRef.current = display;

  // The feature in terra-draw whose outline crosses itself there, by id. Asked
  // when it is put there and when a gesture ends. Per pointer move only until the
  // crossing is gone, because the check compares every edge with every other; and
  // not again for the same outline.
  const [crossing, setCrossing] = useState<string | null>(null);
  const checkedRef = useRef({ drawn: "", crosses: false });
  const checkCrossing = useCallback(
    (id: string, drawn: string, geometry: Geometry) => {
      if (checkedRef.current.drawn !== drawn) {
        checkedRef.current = { drawn, crosses: isCrossing(geometry) };
      }
      setCrossing(checkedRef.current.crosses ? id : null);
    },
    [],
  );

  /**
   * Ends the gesture: sends whatever is still held on its way, which closes the
   * undo run once it is written, or closes the run at once.
   *
   * The deferred commit is projected here rather than at `change` time, which
   * is the whole point of holding it — one transform per drag instead of one
   * per pointer move. When a projection fails, the map names the feature and the
   * reason (`reshape-failure-notice.tsx`). The handles stay where the user left
   * them, and the model's old shape shows below them. The next drag of the
   * feature writes both; without one, the dragged shape is gone when the
   * selection changes, or an undo takes back a drag before it.
   */
  const endGesture = useCallback(
    (session: EditSession) => {
      const { pending, crs: sessionCRS } = session;
      session.pending = null;
      if (pending === null) {
        sealHistory();
      } else if (useModelStore.getState().crs === sessionCRS) {
        queueReshape(session, pending, sessionCRS);
      }
    },
    [sealHistory],
  );

  /** Ends the session with its gesture, and takes the feature out again. */
  const endSession = useCallback(
    (id: string) => {
      const session = sessionRef.current;
      sessionRef.current = null;
      if (session) endGesture(session);
      removeFeatures([id]);
      setCrossing(null);
    },
    [endGesture, removeFeatures],
  );

  // Terra-draw's own events. Subscribed once, and filtered against the session:
  // `change` also fires for the selection points and midpoints terra-draw adds
  // around the feature, which carry ids of their own.
  useEffect(() => {
    return subscribeSelection({
      onChange: (ids) => {
        const session = sessionRef.current;
        if (!session || !ids.includes(session.id)) return;

        const feature = getFeature(session.id);
        if (!feature) return;
        const geometry = feature.geometry;
        // Terra-draw models points, lines and polygons and never a
        // GeometryCollection — the one GeoJSON geometry with no `coordinates`.
        if (!("coordinates" in geometry)) return;
        const drawn = JSON.stringify(geometry.coordinates);
        if (drawn === session.drawn) return;
        session.drawn = drawn;
        session.origins = originsFollowing(
          session.origins,
          geometry as Geometry,
        );

        if (session.crs === DISPLAY_CRS) {
          writeReshape(session, geometry as Geometry);
        } else {
          session.pending = geometry as Geometry;
        }
        if (checkedRef.current.crosses) {
          checkCrossing(session.id, drawn, geometry as Geometry);
        }
      },
      onFinish: (id) => {
        // The gesture ended; the selection did not. Terra-draw keeps the
        // feature selected and in its store, and the session takes the next drag.
        const session = sessionRef.current;
        if (session?.id !== id) return;
        endGesture(session);
        const geometry = getFeature(id)?.geometry as Geometry | undefined;
        if (geometry) checkCrossing(id, session.drawn, geometry);
      },
      onDeselect: (id) => {
        if (sessionRef.current?.id !== id) return;
        deselectedRef.current = true;
        endSession(id);
      },
    });
  }, [subscribeSelection, getFeature, endGesture, endSession, checkCrossing]);

  // A selected feature that could not be armed, as the store held it: another
  // geometry may be one that can be.
  const unarmedRef = useRef<{
    id: string;
    receiver: boolean;
    geometry: Geometry;
  } | null>(null);
  useEffect(() => {
    const session = sessionRef.current;
    const held = session ?? unarmedRef.current;
    if (!held) return;
    const current = storedGeometry(held.id, held.receiver);
    // Gone from the model entirely, which ends the session by `selecting`.
    if (current === null) return;
    if (session ? isCurrent(session) : current === unarmedRef.current?.geometry)
      return;
    // Anything still held is measured against a shape the model no longer has,
    // so it is dropped rather than landed: committing it on the way out would
    // undo the undo that got us here.
    if (session) session.pending = null;
    setResyncEpoch((epoch) => epoch + 1);
    // The store's arrays, so this runs on every model edit. The comparison above
    // is what separates this session's own writes — which are most of them, since
    // the synchronous path commits per pointer move — from the edits that make
    // terra-draw's copy stale. An undo does that without an edit of the feature
    // where it takes out a drag still on its way.
  }, [features, receivers, historyMoves]);

  const found =
    featureId === null
      ? undefined
      : (features.find((f) => f.id === featureId) ??
        receivers.find((r) => r.id === featureId));
  // Not for a feature the model no longer has: the page keeps it selected when an
  // undo takes it away, and a redo may bring it back.
  const selecting =
    activeMode === "select" &&
    !disabled &&
    featureId !== null &&
    found !== undefined;
  const displayReady = display.status === "ready";

  // The stored geometry terra-draw refused, by reference: a changed one has yet
  // to be refused. Not the id, which says nothing about the shape.
  const [refused, setRefused] = useState<Geometry | null>(null);
  const selected = selecting ? found : undefined;

  // Takes the feature out again. Apart from the arming below, because a session
  // ends with what it was armed for and not with the display model.
  useEffect(() => {
    if (!selecting) return;
    deselectedRef.current = false;
    return () => {
      endSession(featureId);
    };
    // `selectionEpoch` is a dependency on purpose: re-selecting the feature the
    // page already holds has to re-arm, and nothing else about it has changed.
    // `crs` re-arms too, because it decides which commit trigger applies.
    // `instanceEpoch` is the terra-draw instance itself being rebuilt — a
    // basemap switch replaces the map and with it the store this feature was
    // put into, and nothing else in the dependency list moves when it does.
    // `resyncEpoch` is the model having been changed by someone else.
  }, [
    selecting,
    featureId,
    selectionEpoch,
    crs,
    instanceEpoch,
    resyncEpoch,
    endSession,
  ]);

  useEffect(() => {
    // `selecting` carries `featureId !== null`, and the compiler follows the
    // alias — so `featureId` is a string from here down without a second check.
    if (!selecting || sessionRef.current !== null) return;
    if (deselectedRef.current) return;
    unarmedRef.current = null;

    const state = useModelStore.getState();
    const receiver = !state.features.some((f) => f.id === featureId);
    const entries = (receiver ? state.receivers : state.features).filter(
      (entry) => entry.id === featureId,
    );
    const item = entries[0];
    if (item === undefined) return;

    // The store's geometry, not the display one handed to terra-draw: it is what
    // an untouched vertex goes back to and the baseline a later external edit is
    // measured against, and over a metric model the two are different
    // coordinates for the same shape.
    const stored = item.geometry;
    // A drag of it on its way: the display model still shows the shape before.
    const queued = lastQueued(featureId, receiver);
    // Just after a change of the CRS it may still be the model before, and the
    // feature in another place; what it says next arms this.
    const model = displayRef.current;
    const ready = model.status === "ready" && model.sourceCRS === crs;
    if (queued === undefined && !ready) return;

    const unarmed = { id: featureId, receiver, geometry: stored };
    const mode = EDITABLE[stored.type];
    if (mode === undefined || obstacleIn(item) !== null) {
      unarmedRef.current = unarmed;
      return;
    }
    // The store writes a geometry to every entry with the id, so a reshape of
    // one would overwrite the others, and its undo would again. Validation
    // reports the ids; an import does not refuse them.
    if (entries.length > 1) {
      console.warn("useGeometryEdit: more than one has the id", featureId);
      setRefused(stored);
      unarmedRef.current = unarmed;
      return;
    }

    const shown = ready
      ? (receiver ? model.receivers : model.features).find(
          (entry) => entry.id === featureId,
        )?.geometry
      : undefined;
    const shape = queued?.shape ?? (shown && forTerraDraw(shown));
    if (shape === undefined) return;
    const origins = queued?.origins ?? originsOf(shape, stored);
    // The display model is behind the store, and its next answer arms this.
    if (origins === null) return;
    const accepted = addFeatures([
      {
        type: "Feature",
        id: featureId,
        // Terra-draw keys a feature to the mode that owns it, and rejects one
        // whose `mode` names a mode the instance does not hold.
        properties: { mode },
        geometry: shape as Exclude<
          GeoJSON.Geometry,
          GeoJSON.GeometryCollection
        >,
      },
    ]);
    // No answer is no refusal: there is no terra-draw while the map is rebuilt.
    if (accepted !== undefined) setRefused(accepted ? null : stored);
    if (!accepted) {
      unarmedRef.current = unarmed;
      return;
    }

    const drawn = JSON.stringify(shape.coordinates);
    sessionRef.current = {
      id: featureId,
      receiver,
      crs,
      drawn,
      origins,
      pending: null,
      written: queued?.written ?? { geometry: stored, ids: origins.ids },
    };
    selectFeature(featureId);
    checkCrossing(featureId, drawn, shape);
    // With a session there is nothing to do here, so what else this runs on is
    // what ends one, above, and the display model having caught up.
  }, [
    selecting,
    displayReady,
    featureId,
    selectionEpoch,
    crs,
    instanceEpoch,
    resyncEpoch,
    addFeatures,
    selectFeature,
    checkCrossing,
  ]);

  if (selected === undefined) return null;
  const obstacle = obstacleIn(selected);
  if (obstacle !== null) return obstacle;
  if (selected.geometry === refused) return "refused";
  return selected.id === crossing ? "crossing" : null;
}
