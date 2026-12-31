import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  queryOptions,
  useIsMutating,
  useMutation,
  useQuery,
} from "@tanstack/react-query";
import type { Query } from "@tanstack/react-query";
import { backend, isRunCancelled } from "./backend";
import type {
  ContourOptions,
  OsmImportRequest,
  RunSpec,
  TerrainFile,
} from "./backend";
import type {
  LglnImportRequest,
  ModelSaveRequest,
  RasterMetadata,
  ReceiverTable,
  RunSummary,
} from "./client";
import { acquireProjectEvents, pushedRunIds } from "./project-events";
import { queryKeys } from "./query-keys";
import { queryClient } from "./query-client";
import { withLegacyUnits } from "@/map/result-units";

export function useHealth() {
  return useQuery({
    queryKey: queryKeys.health.all,
    queryFn: () => backend.getHealth(),
    staleTime: 60_000,
  });
}

export function useProjectStatus() {
  return useQuery({
    queryKey: queryKeys.project.status(),
    queryFn: () => backend.getProjectStatus(),
  });
}

export function useStandards() {
  return useQuery({
    queryKey: queryKeys.standards.all,
    queryFn: () => backend.getStandards(),
    staleTime: 5 * 60_000,
  });
}

/*
 * A running run's progress is pushed; everything else about runs is polled.
 *
 * The API's event stream (`/api/v1/events`) sends the project's status
 * whenever it changes, and the last run's `progress` is part of it, so while
 * the stream is up the progress bar moves without a request of its own
 * (`project-events.ts`). The stream is read with `fetch` rather than an
 * `EventSource`, which cannot send the `--api-token` header (`event-stream.ts`).
 *
 * Polling stays, as the fallback and for what the stream does not carry. While
 * the stream is down — not yet connected, dropped, refused — the list polls by
 * activity exactly as it did before there was a stream: near zero while
 * nothing is running, and every couple of seconds while something is, each
 * poll bringing every running run's `progress` with it. While it is up, the
 * list polls at the idle rate unless a run is active that the stream is not
 * carrying — it carries every open run, so that is one it has not said yet
 * or one that has just settled. Run logs are not on the stream at all and are
 * polled while their run is running.
 */

/**
 * Runs-list poll interval while a run is pending or running and the event
 * stream is not carrying it.
 */
export const ACTIVE_RUNS_POLL_MS = 2_000;
/**
 * Runs-list poll interval while every run is settled. Slow, but not off: a
 * run started from the CLI or another tab still shows up while a runs list
 * is on screen.
 */
export const IDLE_RUNS_POLL_MS = 15_000;
/** Poll interval for the log of a run that is still running. */
export const RUN_LOG_POLL_MS = 1_000;

function isRunActive(run: RunSummary): boolean {
  return run.status === "pending" || run.status === "running";
}

/**
 * Needs nothing from the render, so it lives outside the hook. Re-read by
 * TanStack whenever the list's data changes; `project-events.ts` invalidates
 * the list when the stream drops, so falling back is never one idle period
 * late.
 */
function runsRefetchInterval(query: Query<RunSummary[]>): number {
  const runs = query.state.data ?? [];
  const pushed = pushedRunIds();
  const unpushed = runs.some((run) => isRunActive(run) && !pushed.has(run.id));
  return unpushed ? ACTIVE_RUNS_POLL_MS : IDLE_RUNS_POLL_MS;
}

/**
 * Drops what is cached of a run whose id now names another one, or none: it may
 * name another by the time it is listed again.
 *
 * A finished run's results are cached for good under ids made from its own. An
 * id is normally never used twice, but in browser mode a run that could not be
 * stored exists in one tab only, and on a full disk its id cannot be reserved:
 * another tab may store a run of its own under it, and the first tab would show
 * its old levels as that run's. Where there is another run the entries are reset
 * rather than removed, so that an open map fetches again.
 */
function forgetReplacedRuns(listed: readonly RunSummary[]) {
  const known = queryClient.getQueryData<RunSummary[]>(queryKeys.runs.list());
  const startedAt = new Map(listed.map((run) => [run.id, run.started_at]));
  for (const run of known ?? []) {
    const now = startedAt.get(run.id);
    if (now === run.started_at) continue;
    for (const queryKey of [
      queryKeys.runs.log(run.id),
      queryKeys.contours.run(run.id),
      ...run.artifacts.map(({ id }) => queryKeys.artifacts.one(id)),
    ]) {
      if (now === undefined) queryClient.removeQueries({ queryKey });
      else void queryClient.resetQueries({ queryKey });
    }
  }
}

export function useRuns() {
  // Only where runs change behind the UI's back: elsewhere nothing would
  // ever be said on it.
  useEffect(
    () =>
      backend.capabilities.runsChangeExternally
        ? acquireProjectEvents()
        : undefined,
    [],
  );

  const query = useQuery({
    queryKey: queryKeys.runs.list(),
    queryFn: async () => {
      const listed = await backend.getRuns();
      forgetReplacedRuns(listed);
      return listed;
    },
    refetchInterval: backend.capabilities.runsChangeExternally
      ? runsRefetchInterval
      : false,
  });

  // A run's log is fetched once more when the run settles, so the lines
  // written between the last log poll and completion arrive. The transition
  // is detected here, where the status data lives, rather than in
  // `useRunLog`: a detail panel may be unmounted while the run completes, and
  // invalidating the cache entry marks it stale so the next mount refetches
  // regardless of `staleTime`, while an active observer refetches at once.
  const runs = query.data;
  const previousRuns = useRef(runs);
  useEffect(() => {
    const was = previousRuns.current;
    previousRuns.current = runs;
    if (!was || !runs) return;
    const wasActive = new Set(was.filter(isRunActive).map((run) => run.id));
    for (const run of runs) {
      if (wasActive.has(run.id) && !isRunActive(run)) {
        void queryClient.invalidateQueries({
          queryKey: queryKeys.runs.log(run.id),
        });
      }
    }
  }, [runs]);

  return query;
}

/**
 * @param isRunning Whether the run is still being executed by the server.
 *   While set, the log polls and a remount fetches immediately. The one
 *   extra fetch after the run settles is driven by `useRuns`, which sees the
 *   status change. No capability check is needed here: in browser mode a run
 *   completes inside `startRun`, so a caller never observes a running one
 *   and passes `false` throughout.
 */
export function useRunLog(runId: string | null, isRunning: boolean) {
  return useQuery({
    queryKey: queryKeys.runs.log(runId ?? ""),
    queryFn: () => {
      if (!runId) throw new Error("Run ID is required");
      return backend.getRunLog(runId);
    },
    enabled: runId !== null,
    refetchInterval: isRunning ? RUN_LOG_POLL_MS : false,
    staleTime: isRunning ? 0 : 30_000,
  });
}

export function useArtifactContent<T>(artifactId: string | null) {
  return useQuery({
    queryKey: queryKeys.artifacts.content(artifactId ?? ""),
    queryFn: () => {
      if (!artifactId) throw new Error("Artifact ID is required");
      return backend.getArtifactContent<T>(artifactId);
    },
    enabled: artifactId !== null,
    staleTime: 5 * 60_000,
  });
}

/**
 * The raw bytes of a binary artifact — the result raster the map draws.
 *
 * `staleTime: Infinity` because these bytes are a file inside a finished run:
 * nothing rewrites them, so a refetch could only return what is already held.
 * `gcTime` is bounded all the same, and deliberately not infinite — the entry
 * is megabytes, and once the user has switched away from the run there is no
 * one left to hold them for.
 */
export function useArtifactBytes(artifactId: string | null) {
  return useQuery({
    queryKey: queryKeys.artifacts.bytes(artifactId ?? ""),
    queryFn: () => {
      if (!artifactId) throw new Error("Artifact ID is required");
      return backend.getArtifactBytes(artifactId);
    },
    enabled: artifactId !== null,
    staleTime: Infinity,
    gcTime: 5 * 60_000,
  });
}

/**
 * `staleTime: Infinity` for the reason `useArtifactBytes` has it.
 *
 * `networkMode: "always"` because the API normally runs on this machine, and
 * browser mode asks no server at all. The default pauses the query while the
 * browser reports no network, which reads as a report that never loads.
 *
 * `retry: false` for the same reason: a retry waits until the page is visible
 * again, and the tab a report is opened in hides this one.
 */
function artifactBlobQuery(artifactId: string) {
  return queryOptions({
    queryKey: queryKeys.artifacts.blob(artifactId),
    queryFn: () => backend.getArtifactBlob(artifactId),
    staleTime: Infinity,
    networkMode: "always",
    retry: false,
  });
}

/** An artifact as a file, to show from an object URL. */
export function useArtifactBlob(artifactId: string) {
  return useQuery(artifactBlobQuery(artifactId));
}

/** The same file from an event handler, out of the cache where it is held. */
export function fetchArtifactBlob(artifactId: string): Promise<Blob> {
  return queryClient.fetchQuery(artifactBlobQuery(artifactId));
}

/**
 * A run's contours, traced by the same Go marching squares in both modes.
 *
 * `staleTime: Infinity` for the reason `useArtifactBytes` has it: the raster
 * behind this is a file in a finished run, so a refetch could only return what
 * is already held. `gcTime` is bounded all the same — a dense grid is a lot of
 * vertices to hold for a run the user has switched away from.
 *
 * `null` disables it, which is how a caller says "this run has no raster" or
 * "the panel has no CRS to ask in" without the hook having to know either.
 */
export function useRunContours(
  runId: string | null,
  options: ContourOptions | null,
) {
  return useQuery({
    queryKey: queryKeys.contours.forRun(
      runId ?? "",
      options?.crs ?? "",
      options?.interval,
    ),
    queryFn: () => {
      if (!runId || !options) throw new Error("A run and a CRS are required");
      return backend.getRunContours(runId, options);
    },
    enabled: runId !== null && options !== null,
    staleTime: Infinity,
    gcTime: 5 * 60_000,
    // A run whose receivers were not a grid refuses every time, in the same
    // words. Retrying spends three round trips to be told so three times.
    retry: false,
  });
}

// Both of these read an artifact that may predate the per-channel unit, and
// `useArtifactContent` is a type assertion over raw JSON — it converts
// nothing. `withLegacyUnits` is where the old scalar is expanded, mirroring
// what Go does in `LoadReceiverTableJSON` and `RasterMetadata.UnmarshalJSON`.
// Applied here rather than at each call site so a new consumer cannot forget.
export function useReceiverTable(artifactId: string | null) {
  const query = useArtifactContent<ReceiverTable>(artifactId);
  const { data } = query;

  // Memoised on the fetched value. `withLegacyUnits` returns its argument
  // untouched for a current container, but builds a new object for a legacy
  // one — and react-query hands back a stable reference, so without this an
  // old run would produce a fresh table every render and re-run every memo
  // and effect keyed on it, the raster's colourising among them.
  const withUnits = useMemo(
    () =>
      data === undefined
        ? undefined
        : withLegacyUnits(data, data.indicator_order),
    [data],
  );

  return { ...query, data: withUnits };
}

export function useRasterMetadata(artifactId: string | null) {
  const query = useArtifactContent<RasterMetadata>(artifactId);
  const { data } = query;

  const withUnits = useMemo(
    () =>
      data === undefined ? undefined : withLegacyUnits(data, data.band_names),
    [data],
  );

  return { ...query, data: withUnits };
}

export function useImportFromLGLN() {
  return useMutation({
    mutationFn: (req: LglnImportRequest) => backend.importFromLGLN(req),
  });
}

/** The terrain runs compute over; asked only where the UI can import one. */
export function useTerrain() {
  return useQuery({
    queryKey: queryKeys.terrain.all,
    queryFn: () => backend.getTerrain(),
    enabled: backend.capabilities.canImportTerrain,
    // Another tab may have replaced it.
    staleTime: 0,
  });
}

export function useImportTerrain() {
  return useMutation({
    mutationFn: (file: TerrainFile) => backend.importTerrain(file),
    onSuccess: (terrain) => {
      queryClient.setQueryData(queryKeys.terrain.all, terrain);
    },
  });
}

export function useRemoveTerrain() {
  return useMutation({
    mutationFn: () => backend.removeTerrain(),
    onSuccess: () => {
      queryClient.setQueryData(queryKeys.terrain.all, null);
    },
  });
}

export function useImportFromOSM() {
  return useMutation({
    mutationFn: (req: OsmImportRequest) => backend.importFromOSM(req),
  });
}

/**
 * Telling a cancelled run apart from a failed one, re-exported so the UI never
 * imports from `@/wasm/`. See `backend.ts`.
 */
export { isRunCancelled } from "./backend";

/** How far a run has got, as the backend reported it last. */
export interface RunProgress {
  /** Receivers computed so far. */
  done: number;
  /** Receivers this run will compute in total. */
  total: number;
  /**
   * Seconds left at the rate so far, where the backend estimates one — the
   * API does, from its progress file; the browser kernel's reports carry
   * none.
   */
  etaSeconds?: number;
}

/**
 * Ask a running run to stop (`capabilities.canCancelRunningRun`).
 *
 * The run does not stop on the spot — it stops at its next check — so
 * success means "the server has passed the request on", not "the run has
 * ended". The list is invalidated so the next poll fetches the run as it
 * stands, and polling carries it to `failed` from there.
 */
export function useCancelRun() {
  return useMutation({
    mutationFn: (runId: string) => backend.cancelRun(runId),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.runs.all });
    },
  });
}

/**
 * After a failure too: a run that was computed and could not be stored is
 * listed in browser mode, and its error says to open it there. Not awaited, so
 * the error does not wait for the list.
 */
function relistRuns() {
  void queryClient.invalidateQueries({ queryKey: queryKeys.runs.all });
}

export function useCreateRun() {
  // The bar's state, not the mutation's: react-query holds a result, and
  // progress is not one — it changes many times per run and is gone once the
  // run settles. Held here so the dialog gets it without a store of its own.
  const [progress, setProgress] = useState<RunProgress | null>(null);
  // The controller of the run in flight, if this mode can stop one. A ref
  // rather than state: nothing renders differently for holding it, and the
  // Cancel button must reach *this* run's controller, not the one a render
  // captured.
  const abort = useRef<AbortController | null>(null);

  const mutation = useMutation({
    // A refusal is thrown whole: the run dialog reads `code` and `hint` off
    // the envelope to explain one the user can act on.
    mutationFn: (spec: RunSpec) => {
      // Cleared here rather than on settle, so the panel of the previous run
      // cannot be what the next one starts from.
      setProgress(null);
      // Only where aborting means something. A signal handed to a backend
      // that ignores it would let `cancel()` report a cancellation that never
      // happened while the run went on regardless.
      const controller = backend.capabilities.runsAreCancellable
        ? new AbortController()
        : null;
      abort.current = controller;
      return backend.startRun(spec, {
        onProgress: (done, total) => {
          setProgress({ done, total });
        },
        ...(controller ? { signal: controller.signal } : {}),
      });
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.runs.all });
      await queryClient.invalidateQueries({ queryKey: queryKeys.project.all });
    },
    onError: relistRuns,
    onSettled: () => {
      // A settled run's controller aborts nothing, and holding it would let a
      // late Cancel tear down the kernel a *later* run is using.
      abort.current = null;
    },
  });

  /**
   * Stop the run in flight. A no-op where nothing is running, and where the
   * mode cannot stop one — `mutationFn` allocates no controller there, which
   * is the same fact stated once rather than twice.
   */
  const cancel = useCallback(() => {
    abort.current?.abort();
  }, []);

  return {
    ...mutation,
    progress,
    cancel,
    /**
     * Derived from the failure rather than from the button press: pressing
     * Cancel asks, and only the rejection that follows says the run actually
     * stopped. A flag set on the press would claim a cancellation for a run
     * that finished in the meantime.
     */
    cancelled: mutation.isError && isRunCancelled(mutation.error),
  };
}

export function useCreateExport() {
  return useMutation({
    mutationFn: (runId: string) => backend.createExport(runId),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.runs.all });
    },
    onError: relistRuns,
  });
}

/**
 * What `useDeleteRun` needs to clear up after itself.
 *
 * The artifact ids travel with the request rather than being looked up here:
 * artifact payloads are cached under `queryKeys.artifacts.content(id)` and
 * `.bytes(id)`, which `runId` alone cannot address, and by the time the
 * deletion has succeeded the run that listed them is gone. The caller holds
 * `run.artifacts` already.
 */
export interface DeleteRunVariables {
  runId: string;
  /** `run.artifacts.map((a) => a.id)` — empty for a run that produced none. */
  artifactIds: string[];
}

export function useDeleteRun() {
  return useMutation({
    mutationFn: ({ runId }: DeleteRunVariables) => backend.deleteRun(runId),
    onSuccess: async (_result, { runId, artifactIds }) => {
      // The run's own cached log and artifact payloads are removed rather than
      // invalidated: there is nothing left to refetch, and the artifact
      // entries are the larger objects.
      queryClient.removeQueries({ queryKey: queryKeys.runs.log(runId) });
      for (const artifactId of artifactIds) {
        queryClient.removeQueries({
          queryKey: queryKeys.artifacts.content(artifactId),
        });
        // Every key, because the raster is cached under `bytes` and would
        // otherwise outlive the run it belongs to for the whole `gcTime` —
        // megabytes held for something that no longer exists.
        queryClient.removeQueries({
          queryKey: queryKeys.artifacts.bytes(artifactId),
        });
        queryClient.removeQueries({
          queryKey: queryKeys.artifacts.blob(artifactId),
        });
      }
      await queryClient.invalidateQueries({ queryKey: queryKeys.runs.all });
      // `ProjectStatusResponse.run_count` changed, exactly as it does when a
      // run is created.
      await queryClient.invalidateQueries({ queryKey: queryKeys.project.all });
    },
    onError: relistRuns,
  });
}

/**
 * Keyed so that "is a save in flight?" can be asked from anywhere
 * (`useIsSavingModel`), not only by the component that started it.
 */
export const MODEL_SAVE_MUTATION_KEY = ["model", "save"] as const;

export function useSaveModel() {
  return useMutation({
    mutationKey: MODEL_SAVE_MUTATION_KEY,
    mutationFn: (req: ModelSaveRequest) => backend.saveModel(req),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.project.all });
    },
  });
}

/** True while any `useSaveModel` mutation is running, whichever surface started it. */
export function useIsSavingModel(): boolean {
  return (
    useIsMutating({ mutationKey: MODEL_SAVE_MUTATION_KEY }, queryClient) > 0
  );
}

// The run dialog's time estimate. Its own module for its debounce and
// revision bookkeeping; exported from here with the other queries, so a test
// that replaces this module replaces it too.
export { useRunEstimate, type RunEstimateState } from "./use-run-estimate";
