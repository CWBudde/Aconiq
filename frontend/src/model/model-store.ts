import { markLinesLeftBehind } from "./directional-sources";
import { reshapedFeature } from "./line-heights";
import { create } from "zustand";
import type {
  CalcArea,
  FeatureKind,
  Geometry,
  ModelFeature,
  ModelReceiver,
  Position,
} from "./types";
import { CommandStack } from "./command-stack";
import { bboxContains, footprintCentroid, isLonLatCRS } from "./footprint";
import type { LonLatBBox } from "./footprint";

/**
 * The CRS a workspace is in when nothing says otherwise. `aconiq init` defaults
 * a project to the same one, and the map draws in it.
 */
export const DEFAULT_MODEL_CRS = "EPSG:4326";

interface ModelState {
  features: ModelFeature[];
  receivers: ModelReceiver[];
  calcArea: CalcArea | null;
  /**
   * The CRS the stored coordinates are in.
   *
   * It is state rather than the constant it used to be because it decides what
   * a run does with the model: a geographic CRS has to be projected into a
   * metric one before any distance is measured, and a metric one must be left
   * alone. A hardcoded EPSG:4326 got that wrong in both directions — it would
   * project a model already in metres, and it could not tell a lon/lat pair
   * from an easting/northing pair that happens to look like one.
   */
  crs: string;
  dirty: boolean;
  canUndo: boolean;
  canRedo: boolean;

  /** Declares which CRS the stored coordinates are in. It moves nothing. */
  setCRS: (crs: string) => void;

  addFeature: (feature: ModelFeature) => void;
  updateFeature: (feature: ModelFeature) => void;
  /**
   * Replaces many features as **one** undo step.
   *
   * Not a loop over {@link updateFeature}: that would push one command per
   * feature, so taking back a sign-off over 608 imported sources would be 608
   * presses of Ctrl+Z. A bulk action the reader cannot take back in one move
   * is one they are right to be afraid of.
   *
   * Ids the store does not hold are skipped rather than added — this replaces
   * features, it does not create them.
   */
  updateFeatures: (features: ModelFeature[]) => void;
  /**
   * Replaces a feature's geometry and nothing else, as a **coalescing** edit.
   *
   * Separate from {@link updateFeature} because of where it is called from: a
   * reshape on the map arrives as one command per pointer move, and each of
   * those going onto the undo stack as its own step is a Ctrl+Z that walks the
   * shape back a pixel at a time. The commands carry `geometry:<id>`, so the
   * stack merges a run of them into one step and `sealHistory` ends it.
   */
  updateFeatureGeometry: (
    id: string,
    geometry: Geometry,
    /** Which vertex each one of a line was, for its height: `reshapedFeature`. */
    origins?: readonly number[],
  ) => void;
  removeFeature: (id: string) => void;
  /**
   * Replaces one feature by `replacements`, in its place in the list, as
   * **one** undo step — a road split into its direction groups (P18 E1) is
   * one edit to the reader, and one Ctrl+Z brings the road back. An id the
   * store does not hold is ignored.
   */
  replaceFeature: (id: string, replacements: ModelFeature[]) => void;
  reset: () => void;
  markClean: () => void;

  undo: () => void;
  redo: () => void;
  /**
   * Counts the undos asked for and the redos made. An edit that waits for an
   * answer compares it: one made before an undo must not land after it, where it
   * would clear the redo stack as well. An undo counts with nothing on the stack
   * too, because the user then means the edit that is not there yet. A redo with
   * nothing to redo means nothing, and must not take that edit away.
   */
  historyMoves: number;
  /**
   * Counts the times another model took the place of this one: a load, the
   * project's own, a reset. A merge is an edit and does not count. A save that
   * waits for a drag compares it, and does not save a model nobody asked it to.
   */
  replacements: number;
  /**
   * Ends the current coalescing run, so the next edit is a new undo step even
   * when it carries the same key. Called by whoever knows a gesture finished.
   */
  sealHistory: () => void;

  getFeatureById: (id: string) => ModelFeature | undefined;
  featuresByKind: (kind: FeatureKind) => ModelFeature[];

  addReceiver: (receiver: ModelReceiver) => void;
  updateReceiver: (receiver: ModelReceiver) => void;
  /** {@link updateFeatureGeometry} for a receiver, which is always one point. */
  updateReceiverGeometry: (id: string, position: Position) => void;
  removeReceiver: (id: string) => void;
  loadModel: (model: LoadedModel) => void;
  mergeModel: (model: LoadedModel) => MergeSkips;
  /**
   * Replaces the OpenStreetMap buildings inside `bbox` with `model`, as **one**
   * undoable step. See {@link planReplaceBuildings} for what is removed and
   * what lands.
   */
  replaceBuildingsInBBox: (
    model: LoadedModel,
    bbox: LonLatBBox,
  ) => ReplaceBuildingsResult;
  hydrateModel: (model: LoadedModel) => void;
  getReceiverById: (id: string) => ModelReceiver | undefined;

  setCalcArea: (area: CalcArea) => void;
  clearCalcArea: () => void;
}

/** A complete model (draft restore, import) — replaced in, or merged in. */
export interface LoadedModel {
  features: ModelFeature[];
  receivers: ModelReceiver[];
  calcArea: CalcArea | null;
  /**
   * The CRS the carried coordinates are in. Optional: a draft written before
   * the store held a CRS carries none, and so does a caller that has nothing to
   * say about it. Absent means {@link DEFAULT_MODEL_CRS} on a replacement, and
   * means "keep what the workspace has" on a merge.
   */
  crs?: string;
}

/**
 * How many objects a model holds: features, receivers, and the calculation
 * area, which counts as one.
 *
 * The area is an object the import carries and installs like any other — a file
 * holding nothing else still replaces the workspace when Replace is confirmed —
 * so leaving it out made the import wizard offer "Import 0 objects" for exactly
 * that file, and under-report every mixed file by one. One function because the
 * preview's button and the page's confirmation and done step must not disagree
 * about what "this many" means.
 */
export function countModelObjects({
  features,
  receivers,
  calcArea,
}: LoadedModel): number {
  return features.length + receivers.length + (calcArea === null ? 0 : 1);
}

/** What a {@link ModelState.mergeModel} left behind, for the caller to report. */
export interface MergeSkips {
  /** Features whose id the workspace already held. */
  features: number;
  /** Receivers whose id the workspace already held. */
  receivers: number;
  /** True when the merge carried a calculation area and the workspace kept its own. */
  calcArea: boolean;
}

/** What a merge would land, and what it would leave behind. */
export interface MergePlan {
  features: ModelFeature[];
  receivers: ModelReceiver[];
  calcArea: CalcArea | null;
  /** The CRS the merged workspace is in — see {@link planMerge}. */
  crs: string;
  skipped: MergeSkips;
}

/**
 * What merging `incoming` into `current` would do — computed without touching
 * the store, so the import page can say it before the reader commits rather
 * than report it afterwards.
 *
 * An id `current` already holds is skipped, not re-minted and not overwritten.
 * Re-minting would turn a re-import of the same file into a second copy of
 * every feature, and ids are what the project keys on; skipping is what makes
 * a merge idempotent. Ids are one namespace across features and receivers,
 * because the validator checks them as one — which also covers a
 * duplicate inside `incoming` itself.
 *
 * An existing calculation area wins over an imported one. The model holds at
 * most one, and the one the reader drew is the one they can see.
 *
 * The CRS follows the same principle with one exception: a workspace that
 * already holds something keeps its own, because its coordinates are in it and
 * relabelling them would move nothing while claiming otherwise. An *empty*
 * workspace adopts the incoming CRS instead — there is nothing there for the
 * default to be true of, and dropping it would read a metric file as lon/lat.
 */
export function planMerge(
  current: LoadedModel,
  incoming: LoadedModel,
): MergePlan {
  const taken = new Set<string>([
    ...current.features.map((f) => f.id),
    ...current.receivers.map((r) => r.id),
  ]);

  const features: ModelFeature[] = [];
  for (const feature of incoming.features) {
    if (taken.has(feature.id)) continue;
    taken.add(feature.id);
    features.push(feature);
  }

  const receivers: ModelReceiver[] = [];
  for (const receiver of incoming.receivers) {
    if (taken.has(receiver.id)) continue;
    taken.add(receiver.id);
    receivers.push(receiver);
  }

  const empty =
    current.features.length === 0 &&
    current.receivers.length === 0 &&
    current.calcArea === null;

  return {
    features,
    receivers,
    calcArea: current.calcArea ?? incoming.calcArea,
    crs:
      (empty ? (incoming.crs ?? current.crs) : current.crs) ??
      DEFAULT_MODEL_CRS,
    skipped: {
      features: incoming.features.length - features.length,
      receivers: incoming.receivers.length - receivers.length,
      calcArea: current.calcArea !== null && incoming.calcArea !== null,
    },
  };
}

/** The `import_format` the LGLN LoD2 import stamps on every building. */
export const LGLN_IMPORT_FORMAT = "lgln-lod2";

/**
 * Whether a feature is a building the OpenStreetMap import brought.
 *
 * Both importers — `internal/io/osmimport` behind `aconiq serve` and
 * `overpassWayToFeature` in browser mode — mint `osm-way-<id>` and set
 * `osm_id`; neither sets an `import_format`. Either mark counts, so an id the
 * reader renamed still identifies the building by its tag. A building that
 * says it came from LGLN is never one, whatever else it carries.
 */
export function isOSMBuilding(feature: ModelFeature): boolean {
  if (feature.kind !== "building") return false;
  if (feature.properties?.["import_format"] === LGLN_IMPORT_FORMAT) {
    return false;
  }
  return (
    feature.id.startsWith("osm-way-") ||
    feature.properties?.["osm_id"] !== undefined
  );
}

/** What a {@link planReplaceBuildings} would do. */
export interface ReplaceBuildingsPlan {
  /** The workspace's OSM buildings the replacement removes. */
  removed: ModelFeature[];
  /** What then lands of `incoming`, with {@link planMerge}'s semantics. */
  merge: MergePlan;
  /**
   * False when the workspace holds something in a projected CRS. Its
   * coordinates cannot be compared against a box in degrees, and the LGLN
   * buildings, which are in degrees, cannot be put beside them: nothing is
   * reprojected on the way in. The replacement is refused, and the page has
   * to say why.
   */
  comparable: boolean;
}

/** What {@link ModelState.replaceBuildingsInBBox} did, for the caller to report. */
export interface ReplaceBuildingsResult {
  removed: number;
  skipped: MergeSkips;
}

/**
 * What replacing the OSM buildings in `bbox` with `incoming` would do,
 * computed without touching the store so the preview can say it first.
 *
 * Removed: every {@link isOSMBuilding} whose footprint centroid lies inside
 * the box — the rule the LGLN server applies to its own buildings, so a
 * building on the box edge is either in both sets or in neither. Everything
 * else stays: roads, barriers, receivers, the calculation area, a building the
 * reader drew, and the buildings a previous LGLN load brought.
 *
 * Then `incoming` is merged exactly as {@link planMerge} merges, into the
 * workspace without the removed buildings. That is what makes a second load of
 * the same box a no-op: the LGLN ids are already held, so every one is skipped.
 */
export function planReplaceBuildings(
  current: LoadedModel,
  incoming: LoadedModel,
  bbox: LonLatBBox,
): ReplaceBuildingsPlan {
  const empty =
    current.features.length === 0 &&
    current.receivers.length === 0 &&
    current.calcArea === null;
  const comparable = empty || isLonLatCRS(current.crs ?? DEFAULT_MODEL_CRS);
  const removed = comparable
    ? current.features.filter((feature) => {
        if (!isOSMBuilding(feature)) return false;
        const centroid = footprintCentroid(feature.geometry);
        return centroid !== null && bboxContains(bbox, centroid);
      })
    : [];

  const gone = new Set(removed);
  const merge = planMerge(
    {
      ...current,
      features: current.features.filter((feature) => !gone.has(feature)),
    },
    incoming,
  );

  return { removed, merge, comparable };
}

const commandStack = new CommandStack();

export const useModelStore = create<ModelState>((set, get) => {
  return {
    features: [],
    receivers: [],
    calcArea: null,
    crs: DEFAULT_MODEL_CRS,
    dirty: false,
    canUndo: false,
    canRedo: false,
    historyMoves: 0,
    replacements: 0,

    // Not an undoable command and not a `dirty` edit: it declares what the
    // stored coordinates already were, rather than changing them.
    setCRS: (crs) => {
      set({ crs });
    },

    addFeature: (feature) => {
      commandStack.execute({
        description: `Add ${feature.kind} ${feature.id}`,
        execute: () => {
          set((s) => ({ features: [...s.features, feature], dirty: true }));
        },
        undo: () => {
          set((s) => ({
            features: s.features.filter((f) => f.id !== feature.id),
            dirty: true,
          }));
        },
      });
    },

    updateFeature: (feature) => {
      const previous = get().features.find((f) => f.id === feature.id);
      if (!previous) return;
      commandStack.execute({
        description: `Update ${feature.kind} ${feature.id}`,
        execute: () => {
          set((s) => ({
            features: s.features.map((f) =>
              f.id === feature.id ? feature : f,
            ),
            dirty: true,
          }));
        },
        undo: () => {
          set((s) => ({
            features: s.features.map((f) =>
              f.id === feature.id ? previous : f,
            ),
            dirty: true,
          }));
        },
      });
    },

    updateFeatures: (features) => {
      const held = get().features;
      // Resolved to **positions**, not ids. An id is not a key here: the model
      // can hold two features under one — `feature.id.duplicate` is a finding
      // the validator raises rather than a state the store refuses — and a
      // replacement keyed by id would overwrite both entries with whichever one
      // the map happened to keep, silently discarding the other's geometry. A
      // position addresses exactly one feature whatever the model looks like.
      //
      // Indexed up front, because the obvious spelling — a `find` over the
      // store per incoming feature — is quadratic, and a sign-off over an
      // imported district hands this 608 of them.
      const free = new Map<string, number[]>();
      held.forEach((f, index) => {
        const positions = free.get(f.id);
        if (positions) positions.push(index);
        else free.set(f.id, [index]);
      });

      const next = new Map<number, ModelFeature>();
      const previous = new Map<number, ModelFeature>();
      for (const feature of features) {
        // `shift`, so two incoming features sharing an id take two distinct
        // positions rather than fighting over the first.
        const index = free.get(feature.id)?.shift();
        const current = index === undefined ? undefined : held[index];
        if (index === undefined || current === undefined) continue;
        next.set(index, feature);
        previous.set(index, current);
      }
      if (next.size === 0) return;

      // By position on the way back too, which is the same assumption
      // `removeFeature`'s undo already makes: the stack is linear, so when this
      // command is undone the array is the shape it was left in.
      const swap = (replacements: Map<number, ModelFeature>) => {
        set((s) => ({
          features: s.features.map((f, index) => replacements.get(index) ?? f),
          dirty: true,
        }));
      };

      commandStack.execute({
        description: `Update ${String(next.size)} features`,
        execute: () => {
          swap(next);
        },
        undo: () => {
          swap(previous);
        },
      });
    },

    // `previous` is read here, before the command runs — the same shape
    // `updateFeature` has, and the reason `CommandStack` keeps the *oldest*
    // `undo` when it merges. Each step of a drag holds the geometry it
    // personally replaced, so only this first one holds the shape the drag
    // started from.
    updateFeatureGeometry: (id, geometry, origins) => {
      const previous = get().features.find((f) => f.id === id);
      if (!previous) return;
      const next = reshapedFeature(previous, geometry, origins);
      markLinesLeftBehind(next);
      commandStack.execute({
        description: `Reshape ${previous.kind} ${id}`,
        coalesceKey: `geometry:${id}`,
        execute: () => {
          set((s) => ({
            features: s.features.map((f) => (f.id === id ? next : f)),
            dirty: true,
          }));
        },
        undo: () => {
          set((s) => ({
            features: s.features.map((f) => (f.id === id ? previous : f)),
            dirty: true,
          }));
        },
      });
    },

    removeFeature: (id) => {
      const feature = get().features.find((f) => f.id === id);
      if (!feature) return;
      const index = get().features.indexOf(feature);
      commandStack.execute({
        description: `Remove ${feature.kind} ${feature.id}`,
        execute: () => {
          set((s) => ({
            features: s.features.filter((f) => f.id !== id),
            dirty: true,
          }));
        },
        undo: () => {
          set((s) => {
            const next = [...s.features];
            next.splice(index, 0, feature);
            return { features: next, dirty: true };
          });
        },
      });
    },

    // By position, as `removeFeature`'s undo is: the stack is linear, so
    // when this is undone the array is the shape `execute` left.
    replaceFeature: (id, replacements) => {
      const held = get().features;
      const index = held.findIndex((f) => f.id === id);
      const feature = held[index];
      if (feature === undefined) return;
      commandStack.execute({
        description: `Replace ${feature.kind} ${feature.id} with ${String(replacements.length)} features`,
        execute: () => {
          set((s) => {
            const next = [...s.features];
            next.splice(index, 1, ...replacements);
            return { features: next, dirty: true };
          });
        },
        undo: () => {
          set((s) => {
            const next = [...s.features];
            next.splice(index, replacements.length, feature);
            return { features: next, dirty: true };
          });
        },
      });
    },

    reset: () => {
      commandStack.clear();
      set((s) => ({
        features: [],
        receivers: [],
        calcArea: null,
        crs: DEFAULT_MODEL_CRS,
        dirty: false,
        canUndo: false,
        canRedo: false,
        replacements: s.replacements + 1,
      }));
    },

    markClean: () => {
      set({ dirty: false });
    },

    undo: () => {
      commandStack.undo();
      set((s) => ({ historyMoves: s.historyMoves + 1 }));
    },

    redo: () => {
      if (!commandStack.canRedo()) return;
      commandStack.redo();
      set((s) => ({ historyMoves: s.historyMoves + 1 }));
    },

    sealHistory: () => {
      commandStack.seal();
    },

    getFeatureById: (id) => {
      return get().features.find((f) => f.id === id);
    },

    featuresByKind: (kind) => {
      return get().features.filter((f) => f.kind === kind);
    },

    addReceiver: (receiver) => {
      commandStack.execute({
        description: `Add receiver ${receiver.id}`,
        execute: () => {
          set((s) => ({ receivers: [...s.receivers, receiver], dirty: true }));
        },
        undo: () => {
          set((s) => ({
            receivers: s.receivers.filter((r) => r.id !== receiver.id),
            dirty: true,
          }));
        },
      });
    },

    updateReceiver: (receiver) => {
      const previous = get().receivers.find((r) => r.id === receiver.id);
      if (!previous) return;
      commandStack.execute({
        description: `Update receiver ${receiver.id}`,
        execute: () => {
          set((s) => ({
            receivers: s.receivers.map((r) =>
              r.id === receiver.id ? receiver : r,
            ),
            dirty: true,
          }));
        },
        undo: () => {
          set((s) => ({
            receivers: s.receivers.map((r) =>
              r.id === receiver.id ? previous : r,
            ),
            dirty: true,
          }));
        },
      });
    },

    updateReceiverGeometry: (id, position) => {
      const previous = get().receivers.find((r) => r.id === id);
      if (!previous) return;
      const next: ModelReceiver = {
        ...previous,
        geometry: { type: "Point", coordinates: position },
      };
      commandStack.execute({
        description: `Move receiver ${id}`,
        coalesceKey: `geometry:${id}`,
        execute: () => {
          set((s) => ({
            receivers: s.receivers.map((r) => (r.id === id ? next : r)),
            dirty: true,
          }));
        },
        undo: () => {
          set((s) => ({
            receivers: s.receivers.map((r) => (r.id === id ? previous : r)),
            dirty: true,
          }));
        },
      });
    },

    removeReceiver: (id) => {
      const receiver = get().receivers.find((r) => r.id === id);
      if (!receiver) return;
      const index = get().receivers.indexOf(receiver);
      commandStack.execute({
        description: `Remove receiver ${receiver.id}`,
        execute: () => {
          set((s) => ({
            receivers: s.receivers.filter((r) => r.id !== id),
            dirty: true,
          }));
        },
        undo: () => {
          set((s) => {
            const next = [...s.receivers];
            next.splice(index, 0, receiver);
            return { receivers: next, dirty: true };
          });
        },
      });
    },

    // A bulk replacement is not an undoable edit: the command stack still
    // holds closures over the *previous* features/receivers, so undoing after a
    // load would splice stale objects back into the new model. Clearing the
    // stack is what keeps undo coherent — the former `loadReceivers` set the
    // array behind the stack's back and left it stale.
    //
    // `dirty` means "the workspace differs from what the project holds", not
    // "there is an edit the draft has not seen". Content that arrives through
    // a load — a file, an OSM fetch, a recovered draft — comes from outside
    // the project, so a load leaves the model dirty; only `markClean` clears
    // it, and only a successful save (or, in browser mode, the draft write)
    // calls that.
    //
    // It replaces the *whole* model. The former `loadFeatures` took features
    // alone and emptied `receivers` and `calcArea` with them, which is how an
    // import used to delete every placed receiver; it is deleted rather than
    // documented, so nothing can reach for it again.
    loadModel: ({ features, receivers, calcArea, crs }) => {
      commandStack.clear();
      set((s) => ({
        features,
        receivers,
        calcArea,
        // A replacement replaces the CRS too: the coordinates that arrive are
        // in the CRS they arrive in, and keeping the previous one would label
        // them with a system they are not in.
        crs: crs ?? DEFAULT_MODEL_CRS,
        dirty: true,
        canUndo: false,
        canRedo: false,
        replacements: s.replacements + 1,
      }));
    },

    // Adds a model to the workspace instead of replacing it, as *one*
    // undoable command: a merge the reader regrets is one Ctrl+Z, not one per
    // imported feature. {@link planMerge} decides what of it lands.
    //
    // `dirty: true`, like `loadModel`: the content comes from outside the
    // project.
    mergeModel: (model) => {
      const state = get();
      const plan = planMerge(
        {
          features: state.features,
          receivers: state.receivers,
          calcArea: state.calcArea,
          crs: state.crs,
        },
        model,
      );

      const { features: addedFeatures, receivers: addedReceivers } = plan;
      const previousArea = state.calcArea;
      const previousCRS = state.crs;

      // A merge that changes nothing pushes nothing. Executing an empty
      // command would still clear the redo stack, so the second import of the
      // same file would be idempotent in the model and not in the history.
      if (
        addedFeatures.length === 0 &&
        addedReceivers.length === 0 &&
        plan.calcArea === previousArea &&
        plan.crs === previousCRS
      ) {
        return plan.skipped;
      }

      const addedIDs = new Set<string>([
        ...addedFeatures.map((f) => f.id),
        ...addedReceivers.map((r) => r.id),
      ]);

      commandStack.execute({
        description: `Merge ${String(addedFeatures.length)} features and ${String(addedReceivers.length)} receivers`,
        execute: () => {
          set((s) => ({
            features: [...s.features, ...addedFeatures],
            receivers: [...s.receivers, ...addedReceivers],
            calcArea: plan.calcArea,
            crs: plan.crs,
            dirty: true,
          }));
        },
        undo: () => {
          set((s) => ({
            features: s.features.filter((f) => !addedIDs.has(f.id)),
            receivers: s.receivers.filter((r) => !addedIDs.has(r.id)),
            calcArea: previousArea,
            crs: previousCRS,
            dirty: true,
          }));
        },
      });

      return plan.skipped;
    },

    // `mergeModel` with a removal in front of it, still as *one* command: the
    // reader who regrets swapping a district's buildings wants the OSM ones
    // back with the same Ctrl+Z that takes the LGLN ones away.
    //
    // Undo restores the arrays as they were rather than filtering the added
    // ids back out, because the removed buildings have positions to return
    // to. The stack is linear, so when this is undone the workspace is the
    // one `execute` left — the assumption `removeFeature`'s undo makes too.
    replaceBuildingsInBBox: (model, bbox) => {
      const state = get();
      const plan = planReplaceBuildings(
        {
          features: state.features,
          receivers: state.receivers,
          calcArea: state.calcArea,
          crs: state.crs,
        },
        model,
        bbox,
      );
      const { removed, merge } = plan;
      const result = { removed: removed.length, skipped: merge.skipped };

      // Lon/lat buildings in a metric model would be stored as metres.
      if (!plan.comparable) {
        return { removed: 0, skipped: merge.skipped };
      }

      if (
        removed.length === 0 &&
        merge.features.length === 0 &&
        merge.receivers.length === 0 &&
        merge.calcArea === state.calcArea &&
        merge.crs === state.crs
      ) {
        return result;
      }

      const before = {
        features: state.features,
        receivers: state.receivers,
        calcArea: state.calcArea,
        crs: state.crs,
      };
      const gone = new Set(removed);

      commandStack.execute({
        description: `Replace ${String(removed.length)} OSM buildings with ${String(merge.features.length)} features`,
        execute: () => {
          set((s) => ({
            features: [
              ...s.features.filter((f) => !gone.has(f)),
              ...merge.features,
            ],
            receivers: [...s.receivers, ...merge.receivers],
            calcArea: merge.calcArea,
            crs: merge.crs,
            dirty: true,
          }));
        },
        undo: () => {
          set({ ...before, dirty: true });
        },
      });

      return result;
    },

    // `loadModel`'s twin for content that comes *from* the project rather than
    // from outside it: same replacement, but it lands clean.
    //
    // The difference is not cosmetic. Hydrating through `loadModel` would mark
    // a freshly reloaded workspace dirty, which arms the `beforeunload` guard
    // on every reload and makes the autosave write a draft of the project's
    // own model two seconds later — a draft carrying no hash, which then
    // guarantees a fetch on every subsequent start. Clean is also what keeps
    // the autosave idle, so a divergent draft survives to be offered.
    hydrateModel: ({ features, receivers, calcArea, crs }) => {
      commandStack.clear();
      set((s) => ({
        features,
        receivers,
        calcArea,
        crs: crs ?? DEFAULT_MODEL_CRS,
        dirty: false,
        canUndo: false,
        canRedo: false,
        replacements: s.replacements + 1,
      }));
    },

    getReceiverById: (id) => {
      return get().receivers.find((r) => r.id === id);
    },

    setCalcArea: (area) => {
      const previous = get().calcArea;
      commandStack.execute({
        description: "Set calculation area",
        execute: () => {
          set({ calcArea: area, dirty: true });
        },
        undo: () => {
          set({ calcArea: previous, dirty: true });
        },
      });
    },

    clearCalcArea: () => {
      const previous = get().calcArea;
      if (!previous) return;
      commandStack.execute({
        description: "Clear calculation area",
        execute: () => {
          set({ calcArea: null, dirty: true });
        },
        undo: () => {
          set({ calcArea: previous, dirty: true });
        },
      });
    },
  };
});

// Mirroring the command stack into `canUndo`/`canRedo` happens *outside* the
// store initializer. Subscribing from inside it captured that initializer's
// `set`, and `CommandStack.subscribe` returns an unsubscribe function that was
// thrown away — so every re-evaluation of this module (HMR, a test that resets
// module state) added another listener that kept writing to the store it was
// created with. Keeping the disposer lets those cases detach cleanly.
const unsubscribeCommandStack = commandStack.subscribe(() => {
  useModelStore.setState({
    canUndo: commandStack.canUndo(),
    canRedo: commandStack.canRedo(),
  });
});

/** Detaches the command-stack listener. For HMR and test teardown. */
export function disposeModelStore(): void {
  unsubscribeCommandStack();
}

if (import.meta.hot) {
  import.meta.hot.dispose(disposeModelStore);
}
