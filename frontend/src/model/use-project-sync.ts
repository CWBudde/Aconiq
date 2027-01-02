/**
 * The one owner of "save the workspace to the project". The header's sync
 * state and the run dialog's gate both read from here, so there is a single
 * definition of what `dirty` means, one payload builder, and one place that
 * decides when the flag may be cleared.
 *
 * It lives next to the model store rather than under `api/` because the
 * question it answers — does the workspace differ from the project? — is a
 * model question; the API call is only how the answer gets reset.
 */

import { useCallback } from "react";
import { create } from "zustand";
import { asAPIRequestError } from "@/api/api-error";
import { backend } from "@/api/backend";
import { useIsSavingModel, useProjectStatus, useSaveModel } from "@/api/hooks";
import { useModelStore } from "@/model/model-store";
import {
  reshapesLanded,
  useReshapesOnTheirWay,
} from "@/model/reshapes-on-their-way";
import { modelToGeoJSON } from "@/model/to-geojson";
import { writeDraft } from "@/model/use-autosave";

export type ProjectSyncStatus = "clean" | "dirty" | "saving" | "error";

export interface ProjectSync {
  /**
   * Whether a project save is something this workspace can do at all: the
   * backend runs against the saved model and a project is loaded. When not
   * set, the draft is the persistence and the header shows nothing.
   */
  enabled: boolean;
  status: ProjectSyncStatus;
  /**
   * The workspace differs from what the project holds. A finished drag on its way
   * into the model does too, although the store is not `dirty` by it yet.
   */
  dirty: boolean;
  /** The last failed save; cleared by the next successful one. */
  error: Error | null;
  /**
   * Sends the model. With a drag on its way it waits for that first, and then
   * sends nothing when nothing is unsaved any more, when a drag was lost, or when
   * the model was replaced (`reshapesLanded`). That is no failed save.
   *
   * Never rejects: a failure lands in `error` and `status === "error"`.
   */
  save: () => Promise<void>;
}

interface ProjectSyncState {
  /** The last failed save; cleared by the next successful one. */
  error: Error | null;
  /**
   * Re-entrancy guard that does not wait for a render or for react-query's
   * mutation cache: a second `save()` in the same tick — Ctrl+S in the header
   * and the dialog's inline button are two surfaces over one model — must
   * see the first one already running. It is set while a save waits for a drag,
   * too, before there is a request.
   */
  inFlight: boolean;
}

/**
 * Module-level rather than per hook instance: the header and the run dialog
 * each mount their own `useProjectSync`, and a save is a fact about the
 * model, not about whoever started it — an error from one surface has to
 * show on the other, and the in-flight guard has to hold across both. It is
 * a separate store from the model store because this is transport state
 * (did the last POST fail?), not model content, and the model store's
 * undo/redo and `dirty` bookkeeping should not have to know about requests.
 * Exported for tests to reset between cases.
 */
export const projectSyncStore = create<ProjectSyncState>(() => ({
  error: null,
  inFlight: false,
}));

/** Back to "no save has happened". For test isolation. */
export function resetProjectSyncStore(): void {
  projectSyncStore.setState({ error: null, inFlight: false });
}

export function useProjectSync(): ProjectSync {
  const edited = useModelStore((s) => s.dirty);
  const reshaping = useReshapesOnTheirWay((s) => s.any);
  const dirty = edited || reshaping;
  const markClean = useModelStore((s) => s.markClean);
  const project = useProjectStatus();
  const { mutateAsync } = useSaveModel();
  // Derived from the mutation cache rather than this instance's mutation, so
  // every surface shows "saving" for a save any surface started. One that waits
  // for a drag has no mutation yet.
  const requesting = useIsSavingModel();
  const saving = projectSyncStore((s) => s.inFlight) || requesting;
  const error = projectSyncStore((s) => s.error);

  const enabled =
    backend.capabilities.runsAgainstSavedModel && project.data != null;

  const save = useCallback(async () => {
    if (projectSyncStore.getState().inFlight) return;
    projectSyncStore.setState({ inFlight: true });
    try {
      if (useReshapesOnTheirWay.getState().any) {
        const meant = await reshapesLanded();
        if (!meant || !useModelStore.getState().dirty) return;
      }
      // Read the store directly rather than through selectors: the snapshot
      // taken here is what gets sent, and it is what the flag is compared
      // against afterwards.
      const before = useModelStore.getState();
      // The CRS the store says its coordinates are in, not a constant. The
      // server transforms from it into the project CRS, so declaring EPSG:4326
      // over a model held in metres would have it reproject an easting as a
      // longitude.
      const saved = await mutateAsync({
        crs: before.crs,
        model: modelToGeoJSON(before),
      });
      // An edit made while the request was in flight is not in the project,
      // so the flag stays set for it. Reference equality is enough: every
      // edit replaces the array, and the calculation area — not part of the
      // payload, but part of the workspace — is included so a change to it
      // is not silently declared synced either.
      const after = useModelStore.getState();
      if (
        after.features === before.features &&
        after.receivers === before.receivers &&
        after.calcArea === before.calcArea
      ) {
        markClean();
        // The draft is crash recovery, and after a save it would be older
        // than the project: a later "Restore draft" would offer the pre-save
        // model. Writing what was just saved keeps the two in agreement.
        //
        // Only in this branch: when an edit landed in flight, the autosave
        // owns the newer draft — and may already have written it if the
        // request outlasted its debounce — so writing the stale snapshot
        // here would roll it back with nothing left to re-trigger a save.
        //
        // This is also the one place a draft is ever stamped with a hash, and
        // it is the only place where doing so is true: the branch has already
        // established that the store has not moved since the snapshot that
        // was sent, so these are byte-for-byte the features that produced the
        // file the server hashed. Every other writer leaves the field out —
        // a hash on a draft that has outrun the project would be restored on
        // the next start as though it were the project's own model.
        writeDraft({
          features: before.features,
          receivers: before.receivers,
          calcArea: before.calcArea,
          crs: before.crs,
          ...(saved.hash === null ? {} : { hash: saved.hash }),
        });
      }
      projectSyncStore.setState({ error: null });
    } catch (err) {
      // An API refusal is the server's answer and the header explains it.
      // Anything else — a network failure, or a bug in the payload builder —
      // would otherwise be rendered as the same "saving failed" and vanish;
      // the console keeps what the UI cannot show.
      if (asAPIRequestError(err) === null) console.error("model save", err);
      projectSyncStore.setState({
        error: err instanceof Error ? err : new Error(String(err)),
      });
    } finally {
      projectSyncStore.setState({ inFlight: false });
    }
  }, [mutateAsync, markClean]);

  let status: ProjectSyncStatus;
  if (saving) status = "saving";
  else if (error !== null) status = "error";
  else if (dirty) status = "dirty";
  else status = "clean";

  return { enabled, status, dirty, error, save };
}
