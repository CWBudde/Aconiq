import { createElement, type ReactNode } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ModelSaveResult, ProjectEventListener, RunSpec } from "./backend";
import type {
  ActiveRunStatus,
  LastRunStatus,
  RunLog,
  RunSummary,
} from "./client";
import { buildCreateRunRequest } from "./http-backend";
import {
  useCancelRun,
  useCreateRun,
  useDeleteRun,
  useIsSavingModel,
  useRunLog,
  useRuns,
  useSaveModel,
} from "./hooks";
import { queryKeys } from "./query-keys";
import { queryClient } from "./query-client";

const saveState = vi.hoisted(() => ({
  respond: (): Promise<ModelSaveResult> =>
    Promise.resolve({ featureCount: 0, warnings: [], hash: null }),
}));

const backendState = vi.hoisted(() => ({
  runsChangeExternally: true,
  streamsProjectEvents: false,
  runsAreCancellable: false,
  runs: [] as RunSummary[],
  log: { run_id: "", lines: [] } as RunLog,
}));

/**
 * What the mocked `startRun` does with the hooks it is handed. Replaced per
 * test: one wants the reporter called, another wants the signal watched, and
 * neither can be expressed by a fixture that resolves straight away.
 */
const startRun = vi.hoisted(() =>
  vi.fn<
    (
      spec: unknown,
      hooks?: {
        onProgress?: (done: number, total: number) => void;
        signal?: AbortSignal;
      },
    ) => Promise<RunSummary>
  >(),
);

const cancelRun = vi.hoisted(() =>
  vi.fn<(runId: string) => Promise<RunSummary>>(),
);

const getRuns = vi.hoisted(() =>
  vi.fn(() => Promise.resolve(backendState.runs)),
);
const getRunLog = vi.hoisted(() =>
  vi.fn<(runId: string) => Promise<RunLog>>(() =>
    Promise.resolve(backendState.log),
  ),
);

/**
 * The event stream as the hooks see it: the listener the one open
 * subscription was handed, or `null` while none is open. A test plays the
 * server by calling it.
 */
const eventStream = vi.hoisted(() => ({
  listener: null as ProjectEventListener | null,
  opened: 0,
  closed: 0,
}));

vi.mock("./backend", () => ({
  backend: {
    capabilities: {
      kind: "http",
      canExport: false,
      runsAgainstSavedModel: true,
      get runsChangeExternally() {
        return backendState.runsChangeExternally;
      },
      get streamsProjectEvents() {
        return backendState.streamsProjectEvents;
      },
      get runsAreCancellable() {
        return backendState.runsAreCancellable;
      },
    },
    subscribeProjectEvents: (listener: ProjectEventListener) => {
      eventStream.listener = listener;
      eventStream.opened++;
      return () => {
        eventStream.listener = null;
        eventStream.closed++;
      };
    },
    saveModel: () => saveState.respond(),
    getProjectStatus: () => Promise.resolve(null),
    getRuns,
    getRunLog,
    startRun,
    deleteRun: (runId: string) => Promise.resolve({ runId, retainedPaths: [] }),
    cancelRun,
  },
  // The real predicate, restated rather than imported: a mock factory
  // replaces the whole module, and `hooks.ts` both calls this and re-exports
  // it. Keeping it in step with `backend.ts` is what the name is for — a
  // second name here would let the two drift without a test noticing.
  isRunCancelled: (error: unknown) =>
    error instanceof Error && error.name === "KernelCancelled",
}));

function wrapper({ children }: { children: ReactNode }) {
  return createElement(QueryClientProvider, { client: queryClient }, children);
}

function runWithStatus(status: RunSummary["status"]): RunSummary {
  return {
    id: `run-${status}`,
    scenario_id: "default",
    standard_id: "rls19-road",
    version: "2019",
    status,
    started_at: "2026-01-01T00:00:00Z",
    finished_at: "",
    log_path: "",
    artifacts: [],
  };
}

/**
 * Advances fake time and lets the queries settle in between. TanStack hands
 * React its notifications through `setTimeout(cb, 0)`, and fake-timers gives
 * a zero-delay timer created during a tick a 1 ms delay, so one scheduled by
 * a poll firing at the very end of the window needs one more millisecond.
 */
async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
    await vi.advanceTimersByTimeAsync(1);
  });
}

const baseSpec: RunSpec = {
  standardId: "rls19-road",
  version: "2019",
  profile: "default",
  params: {},
  receiverMode: "auto-grid",
};

/**
 * The request body is the contract the API gates on: a scaffold-tier standard
 * is refused unless `experimental` is present, and a standard that needs no
 * acknowledgement must not carry one.
 */
describe("buildCreateRunRequest", () => {
  it("carries the acknowledgement for a scaffold-tier run", () => {
    const request = buildCreateRunRequest({
      ...baseSpec,
      standardId: "cnossos-road",
      experimental: true,
    });

    expect(request.experimental).toBe(true);
    expect(request.standard_id).toBe("cnossos-road");
  });

  it("omits the field entirely when nothing was acknowledged", () => {
    const request = buildCreateRunRequest(baseSpec);

    expect(request).not.toHaveProperty("experimental");
    expect(Object.keys(request)).not.toContain("experimental");
  });

  it("omits the field rather than sending false", () => {
    const request = buildCreateRunRequest({
      ...baseSpec,
      experimental: false,
    });

    expect(request).not.toHaveProperty("experimental");
  });

  it("maps the rest of the spec onto the API field names", () => {
    const request = buildCreateRunRequest({
      ...baseSpec,
      profile: "strict",
      params: { temperature_c: "10" },
      receiverMode: "custom",
    });

    expect(request).toMatchObject({
      standard_id: "rls19-road",
      standard_version: "2019",
      standard_profile: "strict",
      receiver_mode: "custom",
      params: { temperature_c: "10" },
    });
  });

  it("sends a facade run's set and opt-in under the API's field names", () => {
    const request = buildCreateRunRequest({
      ...baseSpec,
      receiverMode: "facade",
      facade: {
        buildings: ["way/1", "Musterstraße 1"],
        spacingM: 2.5,
        includeCourtyard: true,
      },
      allowUnconfirmed: true,
    });

    expect(request).toMatchObject({
      receiver_mode: "facade",
      facade_buildings: ["way/1", "Musterstraße 1"],
      facade_spacing_m: 2.5,
      facade_include_courtyard: true,
      allow_unconfirmed: true,
    });
  });

  it("sends no facade field outside the facade mode, and no false opt-in", () => {
    const request = buildCreateRunRequest({
      ...baseSpec,
      receiverMode: "custom",
      facade: { buildings: ["a"], spacingM: 5, includeCourtyard: false },
      allowUnconfirmed: false,
    });

    for (const key of [
      "facade_buildings",
      "facade_spacing_m",
      "facade_include_courtyard",
      "allow_unconfirmed",
    ]) {
      expect(request).not.toHaveProperty(key);
    }
  });
});

/**
 * `useIsSavingModel` reads the mutation cache by key rather than the state of
 * one `useSaveModel` instance, so every surface sees a save any surface
 * started. This runs both under the app's own query client, the way the
 * app does.
 */
describe("useIsSavingModel", () => {
  beforeEach(() => {
    queryClient.clear();
  });

  it("is true while a save is pending and false after it settles", async () => {
    let resolve: (() => void) | undefined;
    saveState.respond = () =>
      new Promise((r) => {
        resolve = () => {
          r({ featureCount: 1, warnings: [], hash: null });
        };
      });

    const save = renderHook(() => useSaveModel(), { wrapper });
    const observer = renderHook(() => useIsSavingModel(), { wrapper });
    expect(observer.result.current).toBe(false);

    let done: Promise<ModelSaveResult> | undefined;
    act(() => {
      done = save.result.current.mutateAsync({
        model: { type: "FeatureCollection", features: [] },
      });
    });
    await waitFor(() => {
      expect(observer.result.current).toBe(true);
    });

    await act(async () => {
      resolve?.();
      await done;
    });
    await waitFor(() => {
      expect(observer.result.current).toBe(false);
    });
  });
});

/**
 * Runs are polled rather than pushed (see the note in `hooks.ts`), so the
 * interval is what keeps a run started from the CLI or another tab visible.
 * The assertions count calls on the mocked backend rather than reading the
 * query options: what matters is that a fetch actually happens.
 */
describe("useRuns", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    queryClient.clear();
    getRuns.mockClear();
    backendState.runsChangeExternally = true;
    backendState.runs = [];
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("polls every 2 s while a run is running", async () => {
    backendState.runs = [runWithStatus("running"), runWithStatus("completed")];

    const hook = renderHook(() => useRuns(), { wrapper });
    await advance(0);
    expect(getRuns).toHaveBeenCalledTimes(1);
    expect(hook.result.current.data).toHaveLength(2);

    await advance(2_000);
    expect(getRuns).toHaveBeenCalledTimes(2);
    await advance(2_000);
    expect(getRuns).toHaveBeenCalledTimes(3);
  });

  it("polls every 15 s, not every 2 s, while every run is settled", async () => {
    backendState.runs = [runWithStatus("completed"), runWithStatus("failed")];

    renderHook(() => useRuns(), { wrapper });
    await advance(0);
    expect(getRuns).toHaveBeenCalledTimes(1);

    await advance(2_000);
    expect(getRuns).toHaveBeenCalledTimes(1);
    await advance(13_000);
    expect(getRuns).toHaveBeenCalledTimes(2);
  });

  it("speeds up once a run appears that is still running", async () => {
    backendState.runs = [runWithStatus("completed")];

    renderHook(() => useRuns(), { wrapper });
    await advance(0);
    expect(getRuns).toHaveBeenCalledTimes(1);

    // Started elsewhere between polls; the idle poll picks it up.
    backendState.runs = [runWithStatus("completed"), runWithStatus("pending")];
    await advance(15_000);
    expect(getRuns).toHaveBeenCalledTimes(2);
    await advance(2_000);
    expect(getRuns).toHaveBeenCalledTimes(3);
  });

  it("does not poll in browser mode, where a run completes inside startRun", async () => {
    backendState.runsChangeExternally = false;
    backendState.runs = [runWithStatus("running")];

    renderHook(() => useRuns(), { wrapper });
    await advance(0);
    expect(getRuns).toHaveBeenCalledTimes(1);

    await advance(30_000);
    expect(getRuns).toHaveBeenCalledTimes(1);
  });
});

describe("useRuns when an id comes to name another run", () => {
  const artifactId = "artifact-run-completed-raster-bin";
  const run: RunSummary = {
    ...runWithStatus("completed"),
    artifacts: [
      {
        id: artifactId,
        kind: "run.result.raster_binary",
        path: "",
        created_at: "",
      },
    ],
  };
  const keys = [
    queryKeys.artifacts.bytes(artifactId),
    queryKeys.artifacts.blob(artifactId),
    queryKeys.contours.forRun(run.id, "EPSG:25832", 5),
    queryKeys.runs.log(run.id),
  ];

  it.each([
    ["drops the results of the first", "2026-01-01T09:00:00Z", undefined],
    ["keeps the results of the same run", run.started_at, "held"],
  ])("%s", async (_name, startedAt, expected) => {
    queryClient.clear();
    backendState.runsChangeExternally = false;
    queryClient.setQueryData(queryKeys.runs.list(), [run]);
    for (const key of keys) queryClient.setQueryData(key, "held");
    backendState.runs = [{ ...run, started_at: startedAt }];

    const { result } = renderHook(() => useRuns(), { wrapper });
    await act(() => result.current.refetch());

    await waitFor(() => {
      expect(result.current.data?.[0]?.started_at).toBe(startedAt);
    });
    for (const key of keys) {
      expect(queryClient.getQueryData(key)).toBe(expected);
    }
  });
});

it("useRuns drops the results of a run that is no longer listed", async () => {
  queryClient.clear();
  backendState.runsChangeExternally = false;
  const run = runWithStatus("completed");
  const key = queryKeys.contours.forRun(run.id, "EPSG:25832", 5);
  queryClient.setQueryData(queryKeys.runs.list(), [run]);
  queryClient.setQueryData(key, "held");
  backendState.runs = [];

  const { result } = renderHook(() => useRuns(), { wrapper });
  await act(() => result.current.refetch());

  expect(queryClient.getQueryData(key)).toBeUndefined();
});

describe("useRuns with the event stream", () => {
  const progress = (done: number) => ({
    done,
    total: 10,
    started_at: "2026-01-01T00:00:00Z",
    updated_at: `2026-01-01T00:00:${String(done).padStart(2, "0")}Z`,
  });

  /**
   * Plays the server: one `project_status` event naming `lastRun`. Like the
   * server, it carries every open run in `active_runs` — by default the last
   * run, when it is open; `others` are open runs listed before it.
   */
  async function push(
    lastRun: Partial<LastRunStatus> & { id: string },
    others: (Partial<ActiveRunStatus> & { id: string })[] = [],
  ) {
    const last = { status: "running", ...lastRun };
    const open = (status: string) =>
      status === "pending" || status === "running";
    const activeRuns = [...others, last]
      .map((run) => ({
        status: "running",
        standard_id: "schall03",
        ...run,
      }))
      .filter((run) => open(run.status))
      .map(({ id, status, standard_id, progress }) =>
        progress === undefined
          ? { id, status, standard_id }
          : { id, status, standard_id, progress },
      );
    await act(async () => {
      eventStream.listener?.onProjectStatus({
        time: "2026-01-01T00:00:00Z",
        project_available: true,
        project: {
          project_id: "p",
          name: "p",
          project_path: "/p",
          manifest_version: 1,
          crs: "EPSG:25832",
          scenario_count: 1,
          run_count: 1,
          last_run: {
            status: "running",
            standard_id: "schall03",
            version: "2012",
            started_at: "2026-01-01T00:00:00Z",
            finished_at: "",
            ...lastRun,
          },
          ...(activeRuns.length > 0 ? { active_runs: activeRuns } : {}),
        },
      });
      await vi.advanceTimersByTimeAsync(1);
    });
  }

  async function setConnected(connected: boolean) {
    await act(async () => {
      eventStream.listener?.onConnectionChange(connected);
      await vi.advanceTimersByTimeAsync(1);
    });
  }

  beforeEach(() => {
    vi.useFakeTimers();
    queryClient.clear();
    getRuns.mockClear();
    backendState.runsChangeExternally = true;
    backendState.streamsProjectEvents = true;
    backendState.runs = [];
    eventStream.listener = null;
    eventStream.opened = 0;
    eventStream.closed = 0;
  });

  afterEach(() => {
    backendState.streamsProjectEvents = false;
    vi.useRealTimers();
  });

  it("opens one stream for every list on screen and closes it with the last", async () => {
    const first = renderHook(() => useRuns(), { wrapper });
    const second = renderHook(() => useRuns(), { wrapper });
    await advance(0);
    expect(eventStream.opened).toBe(1);

    first.unmount();
    expect(eventStream.closed).toBe(0);
    second.unmount();
    expect(eventStream.closed).toBe(1);
  });

  it("gives the connection back while the tab is hidden, and takes it again when shown", async () => {
    const visibility = vi.spyOn(document, "visibilityState", "get");
    try {
      const hook = renderHook(() => useRuns(), { wrapper });
      await advance(0);
      expect(eventStream.opened).toBe(1);

      visibility.mockReturnValue("hidden");
      await act(async () => {
        document.dispatchEvent(new Event("visibilitychange"));
        await vi.advanceTimersByTimeAsync(1);
      });
      expect(eventStream.closed).toBe(1);

      visibility.mockReturnValue("visible");
      await act(async () => {
        document.dispatchEvent(new Event("visibilitychange"));
        await vi.advanceTimersByTimeAsync(1);
      });
      expect(eventStream.opened).toBe(2);

      hook.unmount();
      expect(eventStream.closed).toBe(2);

      // Released for good: a later change of visibility opens nothing.
      document.dispatchEvent(new Event("visibilitychange"));
      expect(eventStream.opened).toBe(2);
    } finally {
      visibility.mockRestore();
    }
  });

  it("opens none where the backend has no stream", async () => {
    backendState.streamsProjectEvents = false;
    renderHook(() => useRuns(), { wrapper });
    await advance(0);
    expect(eventStream.opened).toBe(0);
  });

  it("moves a running run's progress by push, without a request", async () => {
    backendState.runs = [
      { ...runWithStatus("running"), progress: progress(1) },
    ];
    const hook = renderHook(() => useRuns(), { wrapper });
    await advance(0);
    expect(getRuns).toHaveBeenCalledTimes(1);

    await setConnected(true);
    await push({ id: "run-running", progress: progress(5) });

    expect(hook.result.current.data?.[0]?.progress?.done).toBe(5);
    expect(getRuns).toHaveBeenCalledTimes(1);
  });

  it("polls at the idle rate while the stream carries the running run, and fast again the moment it drops", async () => {
    backendState.runs = [
      { ...runWithStatus("running"), progress: progress(1) },
    ];
    renderHook(() => useRuns(), { wrapper });
    await advance(0);
    await setConnected(true);
    await push({ id: "run-running", progress: progress(2) });

    await advance(2_000);
    expect(getRuns).toHaveBeenCalledTimes(1);
    await advance(13_000);
    expect(getRuns).toHaveBeenCalledTimes(2);

    // Dropped: the list is refetched at once, and polls fast from there.
    await setConnected(false);
    expect(getRuns).toHaveBeenCalledTimes(3);
    await advance(2_000);
    expect(getRuns).toHaveBeenCalledTimes(4);
  });

  it("slows the poll once the stream carries a running run that reports no progress", async () => {
    backendState.runs = [runWithStatus("running")];
    renderHook(() => useRuns(), { wrapper });
    await advance(0);
    await setConnected(true);
    // Nothing in the summary moves, so only the run being carried changed.
    await push({ id: "run-running" });

    const fetched = getRuns.mock.calls.length;
    await advance(2_000);
    expect(getRuns).toHaveBeenCalledTimes(fetched);
    await advance(13_000);
    expect(getRuns).toHaveBeenCalledTimes(fetched + 1);
  });

  it("keeps polling fast for a run the stream says has settled until the list says so too", async () => {
    backendState.runs = [runWithStatus("running")];
    renderHook(() => useRuns(), { wrapper });
    await advance(0);
    await setConnected(true);
    await push({ id: "run-running", progress: progress(2) });

    // The refetch the settled event asks for still answers `running` — a
    // stale or failed one would leave the same summary in the cache.
    await push({ id: "run-running", status: "completed" });
    const fetched = getRuns.mock.calls.length;
    await advance(2_000);
    expect(getRuns).toHaveBeenCalledTimes(fetched + 1);
  });

  it("carries every running run, not only the last one", async () => {
    backendState.runs = [
      { ...runWithStatus("running"), id: "run-a", progress: progress(1) },
      { ...runWithStatus("running"), id: "run-b", progress: progress(1) },
    ];
    const hook = renderHook(() => useRuns(), { wrapper });
    await advance(0);
    await setConnected(true);
    await push({ id: "run-b", progress: progress(3) }, [
      { id: "run-a", progress: progress(4) },
    ]);

    // Both moved by push, neither by a request.
    const byId = new Map(hook.result.current.data?.map((run) => [run.id, run]));
    expect(byId.get("run-a")?.progress?.done).toBe(4);
    expect(byId.get("run-b")?.progress?.done).toBe(3);
    const fetched = getRuns.mock.calls.length;
    await advance(2_000);
    expect(getRuns).toHaveBeenCalledTimes(fetched);
    await advance(13_000);
    expect(getRuns).toHaveBeenCalledTimes(fetched + 1);
  });

  it("keeps polling fast for an active run the stream is not carrying", async () => {
    backendState.runs = [
      { ...runWithStatus("running"), id: "run-a", progress: progress(1) },
      { ...runWithStatus("running"), id: "run-b", progress: progress(1) },
    ];
    renderHook(() => useRuns(), { wrapper });
    await advance(0);
    await setConnected(true);
    // run-a settled on the server while the list still holds it as running:
    // the stream no longer carries it, and the list is asked again.
    await push({ id: "run-b", progress: progress(3) });

    const fetched = getRuns.mock.calls.length;
    expect(fetched).toBe(2);
    await advance(2_000);
    expect(getRuns).toHaveBeenCalledTimes(fetched + 1);
  });

  it("refetches the list when the stream names a status the list does not hold", async () => {
    backendState.runs = [runWithStatus("running")];
    renderHook(() => useRuns(), { wrapper });
    await advance(0);
    await setConnected(true);

    // Settled: the summary now has artifacts and a finish time the event
    // cannot carry, so the list is asked for them.
    backendState.runs = [runWithStatus("completed")];
    await push({ id: "run-running", status: "completed" });
    expect(getRuns).toHaveBeenCalledTimes(2);

    // And a run the list has never seen is fetched too.
    await push({ id: "run-started-elsewhere" });
    expect(getRuns).toHaveBeenCalledTimes(3);
  });
});

describe("useRunLog", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    queryClient.clear();
    getRuns.mockClear();
    getRunLog.mockClear();
    backendState.runsChangeExternally = true;
    backendState.runs = [{ ...runWithStatus("running"), id: "run-1" }];
    backendState.log = { run_id: "run-1", lines: ["started"] };
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  /** The runs list is what carries a run from running to settled. */
  function settleRun1() {
    backendState.runs = [{ ...runWithStatus("completed"), id: "run-1" }];
    backendState.log = { run_id: "run-1", lines: ["started", "done"] };
  }

  it("polls while the run is running", async () => {
    renderHook(() => useRunLog("run-1", true), { wrapper });
    await advance(0);
    expect(getRunLog).toHaveBeenCalledTimes(1);

    await advance(2_000);
    expect(getRunLog).toHaveBeenCalledTimes(3);
    expect(getRunLog).toHaveBeenLastCalledWith("run-1");
  });

  it("fetches once more after the run completes, then stops", async () => {
    // Both hooks, the way `RunDetail` under `RunPage` has them: the status
    // that stops the log poll is the same one `useRuns` sees settle.
    const hook = renderHook(
      ({ isRunning }: { isRunning: boolean }) => {
        useRuns();
        return useRunLog("run-1", isRunning);
      },
      { wrapper, initialProps: { isRunning: true } },
    );
    await advance(1_000);
    expect(getRunLog).toHaveBeenCalledTimes(2);

    // The final lines land between the last poll and the status flip.
    settleRun1();
    hook.rerender({ isRunning: false });
    await advance(1_000); // the runs poll at 2 s picks up the settled run
    expect(getRunLog).toHaveBeenCalledTimes(3);
    expect(hook.result.current.data?.lines).toEqual(["started", "done"]);

    await advance(30_000);
    expect(getRunLog).toHaveBeenCalledTimes(3);
  });

  it("refetches a log cached while running when it is mounted again after the run settled", async () => {
    renderHook(() => useRuns(), { wrapper });
    const detail = renderHook(() => useRunLog("run-1", true), { wrapper });
    await advance(0);
    expect(getRunLog).toHaveBeenCalledTimes(1);

    // The user looks elsewhere while the run finishes.
    detail.unmount();
    settleRun1();
    await advance(2_000);
    expect(getRunLog).toHaveBeenCalledTimes(1);

    // Back within `staleTime`: the cached log is truncated and must not be
    // served as final.
    const again = renderHook(() => useRunLog("run-1", false), { wrapper });
    await advance(0);
    expect(getRunLog).toHaveBeenCalledTimes(2);
    expect(again.result.current.data?.lines).toEqual(["started", "done"]);

    await advance(30_000);
    expect(getRunLog).toHaveBeenCalledTimes(2);
  });

  it("does not poll a run that is not running", async () => {
    renderHook(() => useRunLog("run-1", false), { wrapper });
    await advance(0);
    expect(getRunLog).toHaveBeenCalledTimes(1);

    await advance(30_000);
    expect(getRunLog).toHaveBeenCalledTimes(1);
  });
});

/**
 * The half of the run seam the dialog reads: how far a run has got, how to
 * stop it, and whether the failure it ended with was a stop rather than a
 * fault.
 *
 * `mutate(spec)` must keep taking exactly one argument — every caller passes a
 * spec and nothing else — so the callback and the signal are assembled here
 * and asserted through what `startRun` was handed.
 */
describe("useCreateRun", () => {
  /** A run that hangs until the test settles it, with the hooks it was given. */
  function hangingRun() {
    let settle: {
      resolve: (run: RunSummary) => void;
      reject: (cause: Error) => void;
    } | null = null;
    startRun.mockImplementation(
      () =>
        new Promise<RunSummary>((resolve, reject) => {
          settle = { resolve, reject };
        }),
    );
    return {
      hooks: () => startRun.mock.calls[0]?.[1],
      reject: (cause: Error) => {
        settle?.reject(cause);
      },
    };
  }

  function cancelledError(): Error {
    const error = new Error("kernel cancelled");
    error.name = "KernelCancelled";
    return error;
  }

  beforeEach(() => {
    backendState.runsAreCancellable = true;
    startRun.mockReset();
  });

  it("reports the receivers computed so far, and starts the next run at none", async () => {
    const run = hangingRun();
    const { result } = renderHook(() => useCreateRun(), { wrapper });

    expect(result.current.progress).toBeNull();
    act(() => {
      result.current.mutate(baseSpec);
    });

    await waitFor(() => {
      expect(startRun).toHaveBeenCalledTimes(1);
    });
    act(() => {
      run.hooks()?.onProgress?.(256, 1024);
    });
    expect(result.current.progress).toEqual({ done: 256, total: 1024 });
  });

  it("lists the runs again when one fails, for it may be open in memory", async () => {
    startRun.mockRejectedValue(new Error("could not be stored"));
    queryClient.setQueryData(queryKeys.runs.list(), []);
    const { result } = renderHook(() => useCreateRun(), { wrapper });

    act(() => {
      result.current.mutate(baseSpec);
    });

    await waitFor(() => {
      expect(result.current.isError).toBe(true);
    });
    expect(
      queryClient.getQueryState(queryKeys.runs.list())?.isInvalidated,
    ).toBe(true);
  });

  it("aborts the run's signal when cancelled, and calls the failure a cancellation", async () => {
    const run = hangingRun();
    const { result } = renderHook(() => useCreateRun(), { wrapper });

    act(() => {
      result.current.mutate(baseSpec);
    });
    await waitFor(() => {
      expect(startRun).toHaveBeenCalledTimes(1);
    });

    const signal = run.hooks()?.signal;
    expect(signal?.aborted).toBe(false);
    act(() => {
      result.current.cancel();
    });
    expect(signal?.aborted).toBe(true);

    // The backend answers the abort by rejecting, exactly as the kernel does
    // when its worker is torn down. Only then is the run really cancelled —
    // which is why the flag is derived from the failure and not from the
    // button press.
    act(() => {
      run.reject(cancelledError());
    });
    await waitFor(() => {
      expect(result.current.cancelled).toBe(true);
    });
  });

  it("calls an ordinary failure a failure", async () => {
    const run = hangingRun();
    const { result } = renderHook(() => useCreateRun(), { wrapper });

    act(() => {
      result.current.mutate(baseSpec);
    });
    await waitFor(() => {
      expect(startRun).toHaveBeenCalledTimes(1);
    });
    act(() => {
      run.reject(new Error("Request failed: 500"));
    });

    await waitFor(() => {
      expect(result.current.isError).toBe(true);
    });
    expect(result.current.cancelled).toBe(false);
  });

  it("hands no signal to a backend that cannot stop a run", async () => {
    // API mode. A signal here would let `cancel()` report a cancellation
    // while the server went on computing and the run turned up in the list.
    backendState.runsAreCancellable = false;
    const run = hangingRun();
    const { result } = renderHook(() => useCreateRun(), { wrapper });

    act(() => {
      result.current.mutate(baseSpec);
    });
    await waitFor(() => {
      expect(startRun).toHaveBeenCalledTimes(1);
    });

    expect(run.hooks()?.signal).toBeUndefined();
    // And pressing Cancel is a no-op rather than a lie.
    act(() => {
      result.current.cancel();
    });
    expect(result.current.cancelled).toBe(false);
  });
});

describe("useCancelRun", () => {
  it("asks the backend to stop the run and refetches the list it is in", async () => {
    // The answer comes before the run has stopped, so what changes the page
    // is the next read of the list — which the invalidation asks for now
    // rather than at the next poll.
    queryClient.clear();
    cancelRun.mockResolvedValue(runWithStatus("running"));
    queryClient.setQueryData(queryKeys.runs.list(), [runWithStatus("running")]);

    const { result } = renderHook(() => useCancelRun(), { wrapper });
    act(() => {
      result.current.mutate("run-running");
    });

    await waitFor(() => {
      expect(result.current.isSuccess).toBe(true);
    });

    expect(cancelRun).toHaveBeenCalledWith("run-running");
    expect(
      queryClient.getQueryState(queryKeys.runs.list())?.isInvalidated,
    ).toBe(true);
  });
});

describe("useDeleteRun", () => {
  it("drops the deleted run's cached payloads and keeps everyone else's", async () => {
    // The artifact ids travel with the request because `runId` alone cannot
    // address `queryKeys.artifacts.content(...)`, and these are the largest
    // things in the cache: a receiver table and a raster for a run that no
    // longer exists are bytes nothing can ever ask for again.
    queryClient.setQueryData(queryKeys.runs.log("run-1"), {
      run_id: "run-1",
      lines: ["done"],
    });
    queryClient.setQueryData(queryKeys.artifacts.content("art-1"), "receivers");
    queryClient.setQueryData(queryKeys.artifacts.content("art-2"), "raster");
    queryClient.setQueryData(queryKeys.artifacts.blob("art-1"), "report");
    // Another run's artifact, which this deletion has no business touching.
    queryClient.setQueryData(queryKeys.artifacts.content("art-9"), "other run");

    const { result } = renderHook(() => useDeleteRun(), { wrapper });
    act(() => {
      result.current.mutate({
        runId: "run-1",
        artifactIds: ["art-1", "art-2"],
      });
    });

    await waitFor(() => {
      expect(result.current.isSuccess).toBe(true);
    });

    expect(
      queryClient.getQueryData(queryKeys.runs.log("run-1")),
    ).toBeUndefined();
    expect(
      queryClient.getQueryData(queryKeys.artifacts.content("art-1")),
    ).toBeUndefined();
    expect(
      queryClient.getQueryData(queryKeys.artifacts.content("art-2")),
    ).toBeUndefined();
    expect(
      queryClient.getQueryData(queryKeys.artifacts.blob("art-1")),
    ).toBeUndefined();
    expect(queryClient.getQueryData(queryKeys.artifacts.content("art-9"))).toBe(
      "other run",
    );
  });
});
