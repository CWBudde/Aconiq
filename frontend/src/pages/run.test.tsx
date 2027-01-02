import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { MemoryRouter } from "react-router";
import type {
  ParameterDefinition,
  ProfileInfo,
  RunSummary,
  StandardDescriptor,
} from "@/api/client";
import type { BackendCapabilities, DeleteRunResult } from "@/api/backend";
import type { DeleteRunVariables } from "@/api/hooks";
import {
  APIRequestError,
  SourceReviewRefusal,
  ERROR_CODE_EXPERIMENTAL_OPT_IN_REQUIRED,
  ERROR_CODE_EXPORT_INSIDE_RUN,
} from "@/api/api-error";
import RunPage from "./run";
import { clearModelCheck, useSettledCheck } from "@/model/model-check";
import {
  settleModelCheck,
  settleModelCheckAsValid,
  settleModelCheckWith,
} from "@/model/model-check-testing";
import { useModelStore } from "@/model/model-store";
import { resetProjectSyncStore } from "@/model/use-project-sync";
import {
  projectHydrationStore,
  resetProjectHydration,
} from "@/model/use-project-hydration";
import type { CalcArea, ModelFeature } from "@/model/types";
import { drawPoint, grab, held, holdProjection } from "@/map/reshape-testing";
import { useDrawnShape } from "@/model/drawn-shape";
import { getStandardLabel } from "@/run/standards-meta";
import { m } from "@/i18n/messages";
import type {
  ReviewSourcesRequest,
  ReviewSourcesResponse,
  SourceExtentRequest,
  TransformRequest,
} from "@/wasm/types";

/**
 * The run dialog is where a user commits to a standard, so it is the last
 * place the evidence tier can still be missed. These cover the tier shown for
 * the pre-selected standard, the scaffold warning that must sit next to the
 * run action, the older backend that sends no tier at all, and the deliberate
 * acknowledgement a scaffold-tier standard needs before it may be run.
 */

/**
 * The answer `reviewSources` gives a model whose standard leaves nothing out:
 * every proposed source counted. Which sources a standard does leave out is
 * the Go code's, pinned by its tests; a test here that needs it says so.
 */
const countProposedSources = vi.hoisted(
  () =>
    (req: ReviewSourcesRequest): Promise<ReviewSourcesResponse> => {
      const model = req.model as {
        features: { properties: Record<string, unknown> }[];
      };
      return Promise.resolve({
        excluded_ids: [],
        left_out_ids: [],
        proposed_count: model.features.filter(
          (feature) => feature.properties["review_status"] === "proposed",
        ).length,
        left_out_proposed_count: 0,
        rejected_count: 0,
        metadata: {},
      });
    },
);

const state = vi.hoisted(() => {
  const value: {
    standards: unknown[];
    runs: unknown[];
    runSpecs: Record<string, unknown>[];
    createRunError: Error | null;
    createRunPending: boolean;
    createRunProgress: { done: number; total: number } | null;
    createRunCancelled: boolean;
    createRunCancels: number;
    runsAgainstSavedModel: boolean;
    savedModels: unknown[];
    logLines: string[];
    deletedRunIds: string[];
    deletedArtifactIds: string[];
    retainedPaths: string[];
    deleteRunError: Error | null;
    cancelledRunIds: string[];
    cancelRunRequested: boolean;
    cancelRunError: Error | null;
    runEstimate: unknown;
    estimateSpecs: unknown[];
    reviewRequests: ReviewSourcesRequest[];
    reviewAnswer: (req: ReviewSourcesRequest) => Promise<ReviewSourcesResponse>;
    gridExtentLeftOut: (ReadonlySet<string> | null)[];
    transformRequests: unknown[];
    extentRequests: unknown[];
    terrain: unknown;
  } = {
    standards: [],
    runs: [],
    runSpecs: [],
    createRunError: null,
    createRunPending: false,
    createRunProgress: null,
    createRunCancelled: false,
    createRunCancels: 0,
    runsAgainstSavedModel: true,
    savedModels: [],
    logLines: [],
    deletedRunIds: [] as string[],
    deletedArtifactIds: [] as string[],
    retainedPaths: [] as string[],
    deleteRunError: null as Error | null,
    cancelledRunIds: [] as string[],
    cancelRunRequested: false,
    cancelRunError: null as Error | null,
    runEstimate: { status: "idle" } as unknown,
    estimateSpecs: [] as unknown[],
    reviewRequests: [] as ReviewSourcesRequest[],
    reviewAnswer: countProposedSources,
    gridExtentLeftOut: [] as (ReadonlySet<string> | null)[],
    transformRequests: [] as unknown[],
    extentRequests: [] as unknown[],
    terrain: null as unknown,
  };
  return value;
});

// Explicit capabilities rather than whatever the env selects: the dialog's
// receiver messaging, submit guard and unsaved-changes gate branch on them.
//
// Typed as `BackendCapabilities`, so a flag added to the interface is a compile
// error here rather than `undefined` — which is falsy, raises nothing, and
// would silently give every test in this file the wrong branch.
vi.mock("@/wasm/validation-kernel", async () => {
  const actual = await import("@/wasm/validation-kernel-node");
  return {
    ...actual,
    rls19SourceExtentWithKernel: (req: SourceExtentRequest) => {
      state.extentRequests.push(req);
      return actual.rls19SourceExtentWithKernel(req);
    },
  };
});

vi.mock("@/api/backend", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/api/backend")>()),
  backend: {
    reviewSources: (req: ReviewSourcesRequest) => {
      state.reviewRequests.push(req);
      return state.reviewAnswer(req);
    },
    // The grid preview's projection: the coordinates as they came, said to be
    // metric, which is all a count of round trips needs.
    transformCoordinates: (req: TransformRequest) => {
      // A drag on its way into the model, which a test answers.
      if (req.target_crs !== "auto") return holdProjection(req);
      state.transformRequests.push(req);
      return Promise.resolve({
        source_crs: req.source_crs,
        target_crs: "EPSG:25832",
        applied: true,
        coordinates: req.coordinates,
      });
    },
    get capabilities(): BackendCapabilities {
      return {
        kind: state.runsAgainstSavedModel ? "http" : "browser",
        canExport: false,
        runsAgainstSavedModel: state.runsAgainstSavedModel,
        runsChangeExternally: state.runsAgainstSavedModel,
        exportsOutliveRunDelete: state.runsAgainstSavedModel,
        canReprojectForDisplay: !state.runsAgainstSavedModel,
        projectionLimitMs: null,
        // The same split the shipped modes have: browser mode owns the worker
        // and can terminate it; the API's `startRun` resolves on the 202.
        runsAreCancellable: !state.runsAgainstSavedModel,
        // ...and the API stops a run it is computing from the run's panel.
        canCancelRunningRun: state.runsAgainstSavedModel,
        canImportLGLN: state.runsAgainstSavedModel,
        streamsProjectEvents: state.runsAgainstSavedModel,
        canImportTerrain: !state.runsAgainstSavedModel,
      };
    },
  },
}));

// The real hook, with the sources it is told the run leaves out recorded: the
// dialog has to hand it what `reviewSources` answered.
vi.mock("@/run/use-grid-extent", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/run/use-grid-extent")>();
  return {
    ...actual,
    useGridExtent: (
      enabled: boolean,
      leftOut: ReadonlySet<string> | null,
      standardId: string,
    ) => {
      state.gridExtentLeftOut.push(leftOut);
      return actual.useGridExtent(enabled, leftOut, standardId);
    },
  };
});

vi.mock("@/api/hooks", () => ({
  useStandards: () => ({
    data: state.standards,
    isLoading: false,
    error: null,
  }),
  // Asked nothing of a server, so there is no answer, not even "none".
  useTerrain: () => ({
    data: state.runsAgainstSavedModel ? undefined : state.terrain,
  }),
  useRuns: () => ({ data: state.runs, isLoading: false, error: null }),
  useRunEstimate: (spec: unknown) => {
    state.estimateSpecs.push(spec);
    return state.runEstimate;
  },
  useRunLog: () => ({
    data: { run_id: "run-1", lines: state.logLines },
    isLoading: false,
  }),
  useDeleteRun: () => ({
    mutate: (
      variables: DeleteRunVariables,
      options?: { onSuccess?: (result: DeleteRunResult) => void },
    ) => {
      state.deletedRunIds.push(variables.runId);
      state.deletedArtifactIds.push(...variables.artifactIds);
      options?.onSuccess?.({
        runId: variables.runId,
        retainedPaths: state.retainedPaths,
      });
    },
    isPending: false,
    isError: state.deleteRunError !== null,
    error: state.deleteRunError,
  }),
  useCancelRun: () => ({
    mutate: (runId: string) => {
      state.cancelledRunIds.push(runId);
    },
    isPending: false,
    isSuccess: state.cancelRunRequested,
    isError: state.cancelRunError !== null,
    error: state.cancelRunError,
  }),
  useCreateRun: () => ({
    mutate: (spec: Record<string, unknown>) => {
      state.runSpecs.push(spec);
    },
    isPending: state.createRunPending,
    isError: state.createRunError !== null,
    error: state.createRunError,
    progress: state.createRunProgress,
    cancel: () => {
      state.createRunCancels += 1;
    },
    cancelled: state.createRunCancelled,
  }),
  // A project is always loaded here; `useProjectSync` runs for real on top
  // of these so the gate is tested through the hook, not around it.
  useProjectStatus: () => ({
    data: { name: "Demo", crs: "EPSG:25832", scenario_count: 1, run_count: 0 },
    isLoading: false,
    isError: false,
    error: null,
  }),
  useSaveModel: () => ({
    mutateAsync: (req: unknown) => {
      state.savedModels.push(req);
      return Promise.resolve({ featureCount: 0, warnings: [] });
    },
  }),
  useIsSavingModel: () => false,
}));

const sampleFeature: ModelFeature = {
  id: "s1",
  kind: "source",
  sourceType: "point",
  geometry: { type: "Point", coordinates: [10, 51] },
};

function standard(
  id: string,
  evidenceTier: string | undefined,
): StandardDescriptor {
  return {
    id,
    description: `${id} description`,
    default_version: "1",
    ...(evidenceTier === undefined ? {} : { evidence_tier: evidenceTier }),
    versions: [
      {
        name: "1",
        default_profile: "default",
        profiles: [
          {
            name: "default",
            supported_source_types: ["point"],
            supported_indicators: ["Lden"],
            parameters: [],
          },
        ],
      },
    ],
  };
}

/**
 * Opens the dialog against a model that has been checked and found valid.
 *
 * `beforeEach` resets the store, and the dialog refuses to start a run against
 * an empty, unchecked or invalid model, so without a feature and an answer
 * here, every test about something *else* would be testing that gate.
 *
 * A test that placed its own features keeps them: seeding the same
 * `sampleFeature` on top would duplicate its id, which is itself an error. The
 * gate's own tests pass `seedModel: false`, or settle the check themselves.
 */
function openRunDialog(
  standards: StandardDescriptor[],
  { seedModel = true }: { seedModel?: boolean } = {},
) {
  state.standards = standards;
  const store = useModelStore.getState();
  if (seedModel && store.features.length === 0) {
    // Seeding must not clear a dirty flag a test set on purpose, so the
    // model is only marked clean if it already was.
    const wasClean = !store.dirty;
    store.addFeature(sampleFeature);
    if (wasClean) useModelStore.getState().markClean();
  }
  if (seedModel && useSettledCheck.getState().settled === null) {
    settleModelCheckAsValid();
  }
  // A router, because the model gate offers a link to `/model`. The page
  // itself still reads nothing from the URL.
  render(
    <MemoryRouter>
      <RunPage />
    </MemoryRouter>,
  );
  fireEvent.click(screen.getByRole("button", { name: m.action_new_run() }));
}

function startRunButton(): HTMLElement {
  return screen.getByRole("button", { name: m.action_start_run() });
}

function acknowledgementCheckbox(): HTMLElement {
  return screen.getByLabelText(m.label_experimental_opt_in());
}

/**
 * Radix' Select opens on a pointer event and measures the viewport; jsdom
 * implements neither. These shims are what let a test change the standard the
 * way a user does, rather than reaching past the control.
 *
 * The option is found by the label the page actually shows, resolved through
 * the same `getStandardLabel` the page calls — the id is no longer on screen.
 * A substring match, because the accessible name also carries the tier badge.
 */
function selectStandard(id: string) {
  const label = getStandardLabel(id);
  fireEvent.pointerDown(
    screen.getByRole("combobox", { name: m.label_standard() }),
    { button: 0, ctrlKey: false, pointerType: "mouse" },
  );
  fireEvent.click(
    screen.getByRole("option", {
      name: (name: string) => name.includes(label),
    }),
  );
}

/**
 * The same shims for the version and profile selects, whose options carry no
 * badge and so can be matched by their exact name.
 */
function selectOption(comboboxLabel: string, option: string) {
  fireEvent.pointerDown(screen.getByRole("combobox", { name: comboboxLabel }), {
    button: 0,
    ctrlKey: false,
    pointerType: "mouse",
  });
  fireEvent.click(screen.getByRole("option", { name: option }));
}

beforeAll(() => {
  window.HTMLElement.prototype.scrollIntoView = vi.fn();
  window.HTMLElement.prototype.hasPointerCapture = vi.fn(() => false);
  window.HTMLElement.prototype.releasePointerCapture = vi.fn();
  globalThis.ResizeObserver = class {
    observe() {
      /* not measured in jsdom */
    }
    unobserve() {
      /* not measured in jsdom */
    }
    disconnect() {
      /* not measured in jsdom */
    }
  };
});

beforeEach(() => {
  state.standards = [];
  state.runs = [];
  state.runSpecs = [];
  state.createRunError = null;
  state.createRunPending = false;
  state.createRunProgress = null;
  state.createRunCancelled = false;
  state.createRunCancels = 0;
  state.runsAgainstSavedModel = true;
  state.savedModels = [];
  state.logLines = [];
  state.deletedRunIds = [];
  state.deletedArtifactIds = [];
  state.retainedPaths = [];
  state.deleteRunError = null;
  state.cancelledRunIds = [];
  state.cancelRunRequested = false;
  state.cancelRunError = null;
  state.runEstimate = { status: "idle" };
  state.estimateSpecs = [];
  state.reviewRequests = [];
  state.reviewAnswer = countProposedSources;
  state.gridExtentLeftOut = [];
  state.transformRequests = [];
  state.extentRequests = [];
  useModelStore.getState().reset();
  resetProjectSyncStore();
  resetProjectHydration();
  clearModelCheck();
});

describe("RunPage evidence tiers", () => {
  it("shows the tier of the pre-selected standard", () => {
    openRunDialog([standard("cnossos-road", "scaffold")]);

    const badges = screen.getAllByTestId("evidence-tier-badge");
    expect(badges.length).toBeGreaterThan(0);
    for (const badge of badges) {
      expect(badge).toHaveAttribute("data-tier", "scaffold");
      expect(badge).toHaveTextContent(m.evidence_tier_scaffold());
    }
  });

  it("warns next to the run action when a scaffold standard is selected", () => {
    openRunDialog([standard("cnossos-road", "scaffold")]);

    expect(screen.getByRole("alert")).toHaveTextContent(
      m.msg_evidence_tier_scaffold_warning(),
    );
  });

  it("does not warn for a normative standard", () => {
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.queryByRole("alert")).toBeNull();
    expect(
      screen.queryByText(m.msg_evidence_tier_scaffold_warning()),
    ).toBeNull();
    expect(screen.getAllByTestId("evidence-tier-badge")[0]).toHaveAttribute(
      "data-tier",
      "normative",
    );
  });

  it("renders the dialog unchanged when the backend sends no tier", () => {
    openRunDialog([standard("rls19-road", undefined)]);

    expect(screen.queryByTestId("evidence-tier-badge")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
    // The standard itself is still offered, just without a tier claim. What is
    // shown is the catalogue's sentence, not the fixture's: for the three
    // normative modules the descriptor's English is replaced, and an absent
    // tier does not change that — the tier qualifies the name, not the prose.
    expect(screen.getByText(m.standard_desc_rls19_road())).toBeInTheDocument();
  });

  it("shows a neutral badge and no warning for an unrecognised tier", () => {
    openRunDialog([standard("future-standard", "provisional")]);

    expect(screen.getAllByTestId("evidence-tier-badge")[0]).toHaveAttribute(
      "data-tier",
      "unknown",
    );
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("RunPage heights without a terrain model", () => {
  const road = (properties: Record<string, unknown>): ModelFeature => ({
    id: "road",
    kind: "source",
    sourceType: "line",
    properties,
    geometry: {
      type: "LineString",
      coordinates: [
        [10, 53],
        [10.001, 53],
      ],
    },
  });

  it.each([
    ["warns in browser mode", false, { elevation_m: 55 }, true],
    ["says nothing of a flat model", false, {}, false],
    ["leaves a server run to its log", true, { elevation_m: 55 }, false],
  ])("%s", (_name, server, properties, warned) => {
    state.runsAgainstSavedModel = server;
    useModelStore.setState({ features: [road(properties)] });
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.queryByTestId("heights-without-terrain") !== null).toBe(
      warned,
    );
  });

  it.each([
    [
      "is quiet over a terrain, and names it",
      { fileName: "dgm.tif", crs: "EPSG:25832" },
    ],
    ["is quiet until it is known", undefined],
  ])("%s", (_name, terrain) => {
    state.runsAgainstSavedModel = false;
    state.terrain = terrain;
    try {
      useModelStore.setState({ features: [road({ elevation_m: 55 })] });
      openRunDialog([standard("rls19-road", "normative")]);

      expect(screen.queryByTestId("heights-without-terrain")).toBeNull();
      expect(screen.queryByTestId("terrain")?.textContent).toBe(
        terrain &&
          m.msg_run_over_terrain({ file: "dgm.tif", crs: "EPSG:25832" }),
      );
    } finally {
      state.terrain = null;
    }
  });
});

describe("RunPage experimental opt-in", () => {
  it("asks for an acknowledgement only for a scaffold standard", () => {
    openRunDialog([standard("cnossos-road", "scaffold")]);

    const checkbox = acknowledgementCheckbox();
    expect(checkbox).toBeInTheDocument();
    expect(checkbox).not.toBeChecked();
    expect(
      screen.getByText(m.msg_experimental_opt_in_help()),
    ).toBeInTheDocument();
  });

  it("asks for no acknowledgement for a normative standard", () => {
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.queryByLabelText(m.label_experimental_opt_in())).toBeNull();
    expect(startRunButton()).toBeEnabled();
  });

  it("keeps the run action disabled until the acknowledgement is ticked", () => {
    openRunDialog([standard("cnossos-road", "scaffold")]);

    expect(startRunButton()).toBeDisabled();
    expect(startRunButton()).toHaveAttribute(
      "title",
      m.tooltip_experimental_opt_in_required(),
    );

    fireEvent.click(acknowledgementCheckbox());

    expect(acknowledgementCheckbox()).toBeChecked();
    expect(startRunButton()).toBeEnabled();
  });

  it("starts no run while the acknowledgement is missing", () => {
    openRunDialog([standard("cnossos-road", "scaffold")]);

    fireEvent.click(startRunButton());

    expect(state.runSpecs).toHaveLength(0);
  });

  it("sends experimental: true once the scaffold tier is acknowledged", () => {
    openRunDialog([standard("cnossos-road", "scaffold")]);

    fireEvent.click(acknowledgementCheckbox());
    fireEvent.click(startRunButton());

    expect(state.runSpecs).toHaveLength(1);
    expect(state.runSpecs[0]).toMatchObject({
      standardId: "cnossos-road",
      experimental: true,
    });
  });

  it("never sends the flag for a normative standard", () => {
    openRunDialog([standard("rls19-road", "normative")]);

    fireEvent.click(startRunButton());

    expect(state.runSpecs).toHaveLength(1);
    expect(state.runSpecs[0]).not.toHaveProperty("experimental");
  });

  it("asks again after the standard is switched away and back", () => {
    openRunDialog([
      standard("cnossos-road", "scaffold"),
      standard("rls19-road", "normative"),
    ]);

    fireEvent.click(acknowledgementCheckbox());
    expect(startRunButton()).toBeEnabled();

    selectStandard("rls19-road");
    expect(screen.queryByLabelText(m.label_experimental_opt_in())).toBeNull();

    selectStandard("cnossos-road");
    expect(acknowledgementCheckbox()).not.toBeChecked();
    expect(startRunButton()).toBeDisabled();
  });

  it("carries no acknowledgement over to a different standard", () => {
    openRunDialog([
      standard("cnossos-road", "scaffold"),
      standard("cnossos-rail", "scaffold"),
    ]);

    fireEvent.click(acknowledgementCheckbox());
    selectStandard("cnossos-rail");

    expect(acknowledgementCheckbox()).not.toBeChecked();
    expect(startRunButton()).toBeDisabled();
  });
});

describe("RunPage run creation errors", () => {
  it("shows the server's message and hint when the opt-in is refused", () => {
    state.createRunError = new APIRequestError({
      code: ERROR_CODE_EXPERIMENTAL_OPT_IN_REQUIRED,
      message: 'standard "cnossos-road" is evidence tier "scaffold"',
      hint: 'Set "experimental": true in the request body.',
      details: { standard_id: "cnossos-road", evidence_tier: "scaffold" },
    });
    openRunDialog([standard("cnossos-road", "scaffold")]);

    const alert = screen.getByTestId("run-create-error");
    expect(alert).toHaveAttribute(
      "data-error-code",
      ERROR_CODE_EXPERIMENTAL_OPT_IN_REQUIRED,
    );
    expect(alert).toHaveTextContent(m.msg_experimental_opt_in_required_error());
    expect(alert).toHaveTextContent(
      'standard "cnossos-road" is evidence tier "scaffold"',
    );
    expect(alert).toHaveTextContent(
      'Set "experimental": true in the request body.',
    );
  });

  it("shows a plain failure without inventing an opt-in explanation", () => {
    state.createRunError = new Error("Request failed: 500");
    openRunDialog([standard("rls19-road", "normative")]);

    const alert = screen.getByTestId("run-create-error");
    expect(alert).not.toHaveAttribute("data-error-code");
    expect(alert).toHaveTextContent("Request failed: 500");
    expect(alert).not.toHaveTextContent(
      m.msg_experimental_opt_in_required_error(),
    );
  });
});

/**
 * What the dialog shows while a run is computing, and what the footer's one
 * ghost button means at each point.
 *
 * The progress itself comes from the kernel worker and is the `Backend` seam's
 * business; what is asserted here is the half a user sees — that the bar is
 * determinate and named, that it waits for the first report rather than
 * sitting at zero, and that Cancel stops the run only where a run can be
 * stopped.
 */
describe("RunPage run progress and cancellation", () => {
  function cancelButton(name: string): HTMLElement {
    return screen.getByRole("button", { name });
  }

  it("labels the phase before the first progress report rather than showing an empty bar", () => {
    state.runsAgainstSavedModel = false;
    state.createRunPending = true;
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.getByTestId("run-progress-starting")).toHaveTextContent(
      m.status_starting_run(),
    );
    expect(screen.queryByRole("progressbar")).toBeNull();
  });

  it("shows a named, determinate bar once receivers are reported", () => {
    state.runsAgainstSavedModel = false;
    state.createRunPending = true;
    state.createRunProgress = { done: 256, total: 1024 };
    openRunDialog([standard("rls19-road", "normative")]);

    const bar = screen.getByRole("progressbar", {
      name: m.label_run_progress(),
    });
    expect(bar).toHaveAttribute("aria-valuemin", "0");
    expect(bar).toHaveAttribute("aria-valuemax", "1024");
    expect(bar).toHaveAttribute("aria-valuenow", "256");
    expect(bar).toHaveAttribute(
      "aria-valuetext",
      m.status_run_progress({ done: 256, total: 1024 }),
    );
  });

  it("turns the footer's Cancel into a run-cancel while a cancellable run is pending", () => {
    state.runsAgainstSavedModel = false;
    state.createRunPending = true;
    openRunDialog([standard("rls19-road", "normative")]);

    fireEvent.click(cancelButton(m.action_cancel_run()));

    expect(state.createRunCancels).toBe(1);
    // Cancelling the run must not also dismiss the dialog: the notice that
    // says nothing was written is shown in it.
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("keeps the close-the-dialog Cancel where runs cannot be stopped", () => {
    // API mode. A button that dismissed the dialog while the server kept
    // computing would claim to have stopped something it cannot reach.
    state.createRunPending = true;
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.queryByRole("button", { name: m.action_cancel_run() })).toBe(
      null,
    );
    fireEvent.click(cancelButton(m.action_cancel()));
    expect(state.createRunCancels).toBe(0);
  });

  it("reports a cancelled run as a neutral notice, not as a failure", () => {
    state.runsAgainstSavedModel = false;
    state.createRunError = Object.assign(new Error("cancelled"), {
      name: "KernelCancelled",
    });
    state.createRunCancelled = true;
    openRunDialog([standard("rls19-road", "normative")]);

    const notice = screen.getByTestId("run-cancelled");
    expect(notice).toHaveTextContent(m.msg_run_cancelled());
    expect(notice).toHaveAttribute("data-variant", "warning");
    // The red error callout is what a real failure gets, and the form stays
    // up so the user can start again with a smaller grid.
    expect(screen.queryByTestId("run-create-error")).toBeNull();
    expect(startRunButton()).toBeEnabled();
  });
});

describe("RunPage run-time estimate", () => {
  const longEstimate = {
    available: true,
    standard_id: "rls19-road",
    wall_s: { low: 2.2 * 3600, estimate: 3 * 3600, high: 3.9 * 3600 },
    cpu_s: { low: 60_000, estimate: 80_000, high: 100_000 },
    cpu_per_receiver_s: { low: 460, estimate: 615, high: 770 },
    parallelism: 8,
    inputs: { receivers: 130, workers: 12, units: 5_810_870 },
    probe: {
      probe_receivers: 15,
      measured_receivers: 15,
      units_timed: 40,
      budget_s: 3,
      elapsed_s: 3.1,
      prepare_s: 0.4,
      budget_exhausted: true,
      clock: "thread_cpu",
    },
    alternatives: [
      {
        params: { segment_length_mode: "distance_scaled" },
        measured: true,
        units: 147_132,
        cpu_s: { low: 1100, estimate: 1350, high: 1700 },
        wall_s: { low: 130, estimate: 220, high: 470 },
      },
    ],
  };

  it("asks for an estimate of exactly the run the dialog would start", () => {
    openRunDialog([standard("rls19-road", "normative")]);

    expect(state.estimateSpecs.at(-1)).toMatchObject({
      standardId: "rls19-road",
      version: "1",
      profile: "default",
      receiverMode: "auto-grid",
    });
  });

  it("asks for none while the run is gated", () => {
    useModelStore.getState().addFeature(sampleFeature);
    openRunDialog([standard("rls19-road", "normative")]);

    // Unsaved edits: the run would read the older saved model.
    expect(state.estimateSpecs.at(-1)).toBeNull();
  });

  it("shows that it is estimating, and leaves the run action alone", () => {
    state.runEstimate = { status: "estimating" };
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.getByTestId("run-estimate")).toHaveTextContent(
      m.status_run_estimating(),
    );
    expect(startRunButton()).toBeEnabled();
  });

  it("states a short run's band without a warning", () => {
    state.runEstimate = {
      status: "ready",
      estimate: {
        ...longEstimate,
        wall_s: { low: 400, estimate: 420, high: 500 },
      },
    };
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.getByTestId("run-estimate")).toHaveTextContent(
      m.msg_run_estimate({ band: "≈ 6–9 min" }),
    );
    expect(
      screen.queryByRole("button", { name: /distance-scaled/i }),
    ).toBeNull();
  });

  it("warns about a long run, and its suggestion reaches the run", () => {
    state.runEstimate = { status: "ready", estimate: longEstimate };
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.getByTestId("run-estimate")).toHaveTextContent(
      m.msg_run_estimate_warning(),
    );

    fireEvent.click(screen.getByRole("button", { name: /distance-scaled/i }));
    fireEvent.click(startRunButton());

    expect(state.runSpecs.at(-1)?.params).toMatchObject({
      segment_length_mode: "distance_scaled",
    });
  });

  it("says when a standard has no estimate", () => {
    state.runEstimate = {
      status: "ready",
      estimate: { available: false, reason: "no estimate available" },
    };
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.getByTestId("run-estimate")).toHaveTextContent(
      m.msg_run_estimate_unavailable(),
    );
  });
});

describe("RunPage unsaved changes", () => {
  function unsavedCallout(): HTMLElement | null {
    return screen.queryByTestId("unsaved-changes-callout");
  }

  it("gates the run action while the workspace differs from the project", () => {
    useModelStore.getState().addFeature(sampleFeature);
    openRunDialog([standard("rls19-road", "normative")]);

    expect(unsavedCallout()).toHaveTextContent(
      m.msg_unsaved_changes_before_run(),
    );
    expect(startRunButton()).toBeDisabled();
    fireEvent.click(startRunButton());
    expect(state.runSpecs).toEqual([]);
  });

  it("does not gate a clean workspace", () => {
    openRunDialog([standard("rls19-road", "normative")]);

    expect(unsavedCallout()).toBeNull();
    expect(startRunButton()).toBeEnabled();
  });

  it("does not gate in browser mode, where runs read the store directly", () => {
    state.runsAgainstSavedModel = false;
    useModelStore.getState().addFeature(sampleFeature);
    openRunDialog([standard("rls19-road", "normative")]);

    expect(unsavedCallout()).toBeNull();
    expect(startRunButton()).toBeEnabled();
  });

  it("saves from the callout and then lets the run start", async () => {
    useModelStore.getState().addFeature(sampleFeature);
    openRunDialog([standard("rls19-road", "normative")]);

    fireEvent.click(
      screen.getByRole("button", { name: m.action_save_to_project() }),
    );

    expect(await screen.findByText(m.action_start_run())).toBeEnabled();
    expect(state.savedModels).toHaveLength(1);
    expect(state.savedModels[0]).toMatchObject({ crs: "EPSG:4326" });
    expect(useModelStore.getState().dirty).toBe(false);
    expect(unsavedCallout()).toBeNull();
  });
});

describe("RunPage with a drag on its way into the model", () => {
  const note = () => screen.queryByText(m.status_reshape_on_its_way());
  const callout = () => screen.queryByTestId("unsaved-changes-callout");
  const settle = () =>
    act(async () => {
      await new Promise((resolve) => setTimeout(resolve));
    });

  /** The dialog over a saved model in metres, one drag of which is out. */
  function openWithDrag(runsAgainstSavedModel: boolean) {
    state.runsAgainstSavedModel = runsAgainstSavedModel;
    held.length = 0;
    useModelStore.getState().hydrateModel({
      features: [
        {
          ...sampleFeature,
          geometry: { type: "Point", coordinates: [500, 500] },
        },
      ],
      receivers: [],
      calcArea: null,
      crs: "EPSG:25832",
    });
    grab(sampleFeature.id)([1, 1]);
    openRunDialog([standard("rls19-road", "normative")]);
  }

  const ends: [string, () => void][] = [
    ["has failed", () => held[0]?.fail()],
    [
      "was taken back",
      () => {
        useModelStore.getState().undo();
      },
    ],
  ];

  describe.each([
    ["where runs read the saved model", true],
    ["in browser mode", false],
  ])("%s", (_, runsAgainstSavedModel) => {
    it("holds the run and its estimate, and says why", () => {
      openWithDrag(runsAgainstSavedModel);

      expect(note()).toBeVisible();
      expect(note()).toHaveAttribute("role", "status");
      expect(callout()).toBeNull();
      expect(startRunButton()).toBeDisabled();
      fireEvent.click(startRunButton());
      expect(state.runSpecs).toEqual([]);
      expect(state.estimateSpecs.length).toBeGreaterThan(0);
      expect(state.estimateSpecs.filter((spec) => spec !== null)).toEqual([]);
    });

    it.each(ends)("lets both follow once the drag %s", async (__, end) => {
      openWithDrag(runsAgainstSavedModel);
      end();
      await settle();

      expect(note()).toBeNull();
      expect(callout()).toBeNull();
      expect(startRunButton()).toBeEnabled();
      expect(state.estimateSpecs.at(-1)).not.toBeNull();
    });
  });

  it("runs over the new shape in browser mode, once it has landed and was checked", async () => {
    openWithDrag(false);
    held[0]?.answer();
    await settle();
    expect(note()).toBeNull();
    act(() => {
      settleModelCheckAsValid();
    });
    expect(startRunButton()).toBeEnabled();
    expect(state.estimateSpecs.at(-1)).not.toBeNull();
  });

  it("asks for the save of the landed drag where runs read the saved model", async () => {
    openWithDrag(true);
    held[0]?.answer();
    await settle();
    expect(note()).toBeNull();
    expect(callout()).toBeVisible();
    expect(startRunButton()).toBeDisabled();

    act(() => {
      settleModelCheckAsValid();
    });
    fireEvent.click(
      screen.getByRole("button", { name: m.action_save_to_project() }),
    );
    await settle();
    expect(state.savedModels).toHaveLength(1);
    expect(startRunButton()).toBeEnabled();
  });

  it("names the drag and not the save when there are other unsaved changes", async () => {
    openWithDrag(true);
    act(() => {
      useModelStore.getState().addFeature({ ...sampleFeature, id: "s2" });
    });
    expect(note()).toBeVisible();
    expect(callout()).toBeNull();

    held[0]?.fail();
    await settle();
    expect(note()).toBeNull();
    expect(callout()).toBeVisible();
  });

  describe.each([
    ["where runs read the saved model", true],
    ["in browser mode", false],
  ])("and lost, %s", (_, runsAgainstSavedModel) => {
    const LOST = "A change on the map was not applied.";
    const lost = () => within(screen.getByRole("dialog")).queryByText(LOST);

    it("says so and still starts the run", async () => {
      openWithDrag(runsAgainstSavedModel);
      const regions = screen.getAllByRole("status");
      expect(lost()).toBeNull();
      held[0]?.fail();
      await settle();

      expect(lost()).toBeVisible();
      // Announced: by a region that was there before its text.
      expect(regions.some((region) => region.textContent === LOST)).toBe(true);
      expect(startRunButton()).toBeEnabled();
      fireEvent.click(startRunButton());
      expect(state.runSpecs).toHaveLength(1);
    });

    it("says so of a drag that was lost before it was opened", async () => {
      openWithDrag(runsAgainstSavedModel);
      held[0]?.fail();
      await settle();
      fireEvent.click(screen.getByRole("button", { name: m.action_cancel() }));
      expect(screen.queryByText(LOST)).toBeNull();
      fireEvent.click(screen.getByRole("button", { name: m.action_new_run() }));
      expect(lost()).toBeVisible();
      expect(startRunButton()).toBeEnabled();
    });

    it("stops saying so when the shape is changed", async () => {
      openWithDrag(runsAgainstSavedModel);
      held[0]?.fail();
      await settle();
      expect(lost()).toBeVisible();
      act(() => {
        useModelStore.getState().updateFeatureGeometry(sampleFeature.id, {
          type: "Point",
          coordinates: [7, 7],
        });
      });
      await settle();
      expect(lost()).toBeNull();
    });

    it("keeps the line of another one that is on its way", async () => {
      openWithDrag(runsAgainstSavedModel);
      act(() => {
        const store = useModelStore.getState();
        store.addReceiver({
          id: "r1",
          heightM: 4,
          geometry: { type: "Point", coordinates: [500, 500] },
        });
        store.markClean();
        grab("r1")([2, 2]);
      });
      held[0]?.fail();
      await settle();
      expect(lost()).toBeVisible();
      expect(note()).toBeVisible();
      expect(startRunButton()).toBeDisabled();

      held[1]?.fail();
      await settle();
      act(() => {
        settleModelCheckAsValid();
      });
      expect(lost()).toBeVisible();
      expect(note()).toBeNull();
      expect(startRunButton()).toBeEnabled();
    });
  });
});

describe.each([
  ["where runs read the saved model", true],
  ["in browser mode", false],
])("RunPage with a newly drawn shape, %s,", (_, runsAgainstSavedModel) => {
  const DRAWN = "A newly drawn shape was not applied.";
  const DRAGGED = "A change on the map was not applied.";
  const says = (sentence: string) =>
    within(screen.getByRole("dialog")).queryByText(sentence);
  const settle = () =>
    act(async () => {
      await new Promise((resolve) => setTimeout(resolve));
    });

  beforeEach(() => {
    state.runsAgainstSavedModel = runsAgainstSavedModel;
    held.length = 0;
    useModelStore.getState().hydrateModel({
      features: [
        {
          ...sampleFeature,
          geometry: { type: "Point", coordinates: [500, 500] },
        },
      ],
      receivers: [],
      calcArea: null,
      crs: "EPSG:25832",
    });
    drawPoint();
    openRunDialog([standard("rls19-road", "normative")]);
  });

  it.each([
    ["is being projected", false],
    ["waits for its details", true],
  ])("starts a run while it %s", async (__, answered) => {
    if (answered) held[0]?.answer();
    await settle();
    expect(useDrawnShape.getState().shape?.geometry !== null).toBe(answered);
    expect(screen.queryByText(m.status_reshape_on_its_way())).toBeNull();
    expect(says(DRAWN)).toBeNull();
    expect(state.estimateSpecs.at(-1)).not.toBeNull();
    expect(startRunButton()).toBeEnabled();
    fireEvent.click(startRunButton());
    expect(state.runSpecs).toHaveLength(1);
  });

  it("says that it was lost until the map's notice is closed, and starts the run", async () => {
    const regions = screen.getAllByRole("status");
    held[0]?.fail();
    await settle();
    expect(says(DRAWN)).toBeVisible();
    // Announced: by a region that was there before its text.
    expect(regions.some((region) => region.textContent === DRAWN)).toBe(true);
    expect(says(DRAGGED)).toBeNull();
    expect(startRunButton()).toBeEnabled();
    fireEvent.click(startRunButton());
    expect(state.runSpecs).toHaveLength(1);

    act(() => {
      useDrawnShape.setState({ failure: null });
    });
    expect(says(DRAWN)).toBeNull();
  });

  it("says so beside a drag that was lost", async () => {
    act(() => {
      grab(sampleFeature.id)([1, 1]);
    });
    held[0]?.fail();
    held[1]?.fail();
    await settle();
    expect(says(DRAWN)).toBeVisible();
    expect(says(DRAGGED)).toBeVisible();
    expect(startRunButton()).toBeEnabled();
  });
});

describe("RunPage model gate", () => {
  function invalidCallout(): HTMLElement | null {
    return screen.queryByTestId("model-invalid-callout");
  }

  it("refuses a run against a model with nothing in it", () => {
    openRunDialog([standard("rls19-road", "normative")], { seedModel: false });

    // Not "1 error": the validator reports an empty model as `model.empty`,
    // and `useModelValidation` answers "empty" above the validator precisely so
    // an untouched model is not reported as a defective one.
    expect(invalidCallout()).toHaveTextContent(m.msg_model_empty_before_run());
    expect(invalidCallout()).not.toHaveTextContent(
      m.msg_validation_error_count({ count: 1 }),
    );
    expect(startRunButton()).toBeDisabled();
  });

  it("starts no run against an empty model even if the button is clicked", () => {
    openRunDialog([standard("rls19-road", "normative")], { seedModel: false });

    fireEvent.click(startRunButton());
    expect(state.runSpecs).toEqual([]);
  });

  it("refuses a run against a model that does not validate, and counts why", async () => {
    // Two features sharing an id. A receiver-blind report would not see the
    // same defect on a receiver at all, which is why the gate goes through
    // `useModelValidation`.
    useModelStore.getState().addFeature(sampleFeature);
    useModelStore.getState().addFeature({ ...sampleFeature });
    useModelStore.getState().markClean();
    await settleModelCheck();
    openRunDialog([standard("rls19-road", "normative")]);

    expect(invalidCallout()).toHaveTextContent(
      m.msg_model_invalid_before_run(),
    );
    expect(startRunButton()).toBeDisabled();
  });

  it("waits for the answer about the current model", async () => {
    // A valid answer about the model before the edit does not count.
    useModelStore.getState().addFeature(sampleFeature);
    useModelStore.getState().markClean();
    await settleModelCheck();
    useModelStore.getState().addReceiver({
      id: "r1",
      heightM: 4,
      geometry: { type: "Point", coordinates: [10, 51] },
    });
    useModelStore.getState().markClean();
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.getByText(m.status_model_checking())).toBeInTheDocument();
    expect(startRunButton()).toBeDisabled();
    fireEvent.click(startRunButton());
    expect(state.runSpecs).toEqual([]);

    await settleModelCheck();
    expect(startRunButton()).toBeEnabled();
  });

  it("leaves an unchecked model to the server that checks it itself", () => {
    useModelStore.getState().addFeature(sampleFeature);
    useModelStore.getState().markClean();
    settleModelCheckWith({ status: "failed" });
    openRunDialog([standard("rls19-road", "normative")]);

    const callout = screen.getByTestId("model-unchecked-callout");
    expect(callout).toHaveTextContent(m.msg_model_unchecked_server());
    expect(startRunButton()).toBeEnabled();
  });

  it("starts nothing over an unchecked model in browser mode", async () => {
    state.runsAgainstSavedModel = false;
    useModelStore.getState().addFeature(sampleFeature);
    settleModelCheckWith({ status: "failed" });
    openRunDialog([standard("rls19-road", "normative")]);

    const callout = screen.getByTestId("model-unchecked-callout");
    expect(callout).toHaveTextContent(m.msg_model_unchecked_browser());
    expect(startRunButton()).toBeDisabled();

    fireEvent.click(
      within(callout).getByRole("button", { name: m.action_retry() }),
    );
    await waitFor(() => {
      expect(startRunButton()).toBeEnabled();
    });
  });

  it("starts nothing over a model the validator cannot read", () => {
    useModelStore.getState().addFeature(sampleFeature);
    useModelStore.getState().markClean();
    settleModelCheckWith({ status: "unreadable", reason: "feature[0]: bad" });
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.getByText("feature[0]: bad")).toBeInTheDocument();
    expect(startRunButton()).toBeDisabled();
  });

  it("does not refuse a run over a warning", async () => {
    // Imported acoustics nobody has reviewed warn, and the road is perfectly
    // runnable; refusing on warnings would make the common case unrunnable.
    useModelStore.getState().addFeature({
      id: "road-1",
      kind: "source",
      sourceType: "line",
      geometry: {
        type: "LineString",
        coordinates: [
          [10, 51],
          [10.01, 51],
        ],
      },
      properties: { source_acoustics_review_required: true },
    });
    useModelStore.getState().markClean();
    await settleModelCheck();
    expect(useSettledCheck.getState().settled?.outcome).toMatchObject({
      report: { warnings: [{ code: "source.rls19.review_required" }] },
    });
    openRunDialog([standard("rls19-road", "normative")]);

    expect(invalidCallout()).toBeNull();
    expect(startRunButton()).toBeEnabled();
  });

  it("does not claim the project is empty when hydration never answered", () => {
    // In API mode the store is a copy of the saved model. If hydration failed,
    // an empty store says nothing about the project — and "nothing to
    // calculate" would be a claim this dialog cannot make. So the validation
    // callout stays away and the hydration one speaks instead.
    projectHydrationStore.setState({
      status: "error",
      error: new Error("boom"),
    });
    openRunDialog([standard("rls19-road", "normative")], { seedModel: false });

    expect(invalidCallout()).toBeNull();
    expect(screen.getByTestId("hydration-failed-callout")).toHaveTextContent(
      m.msg_project_model_load_failed(),
    );
  });

  it("refuses the run while the saved model could not be read", () => {
    // Not knowing is its own reason to refuse. The callout above says the
    // model could not be read and offers the retry; an enabled Start would
    // contradict it and send a run against a model nobody has seen.
    projectHydrationStore.setState({
      status: "error",
      error: new Error("boom"),
    });
    openRunDialog([standard("rls19-road", "normative")], { seedModel: false });

    expect(startRunButton()).toBeDisabled();

    fireEvent.click(startRunButton());
    expect(state.runSpecs).toEqual([]);
  });
});

describe("RunPage calculation area", () => {
  const calcArea: CalcArea = {
    geometry: {
      type: "Polygon",
      coordinates: [
        [
          [10, 51],
          [10.1, 51],
          [10.1, 51.1],
          [10, 51.1],
          [10, 51],
        ],
      ],
    },
  };

  it("reports a saved area as active where runs read the saved model", () => {
    useModelStore.getState().setCalcArea(calcArea);
    useModelStore.getState().markClean();
    openRunDialog([standard("rls19-road", "normative")]);

    // The area travels in the model payload now, so the backend's auto-grid
    // honours it and the dialog says what browser mode has always said.
    expect(screen.getByText(m.msg_calc_area_active())).toBeInTheDocument();
    expect(startRunButton()).toBeEnabled();
  });

  it("reports the area as active in browser mode, where the grid honours it", () => {
    state.runsAgainstSavedModel = false;
    useModelStore.getState().setCalcArea(calcArea);
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.getByText(m.msg_calc_area_active())).toBeInTheDocument();
  });

  it("refuses a run while a newly drawn area is still unsaved", () => {
    // The area needs no gate of its own: `setCalcArea` marks the model dirty
    // and the dialog already refuses a run against a project that has not
    // seen the workspace. This is that gate exercised through the area —
    // without it a run would compute over the source extent while the map
    // showed the drawn one.
    useModelStore.getState().setCalcArea(calcArea);
    openRunDialog([standard("rls19-road", "normative")]);

    expect(screen.getByTestId("unsaved-changes-callout")).toHaveTextContent(
      m.msg_unsaved_changes_before_run(),
    );
    expect(startRunButton()).toBeDisabled();
    fireEvent.click(startRunButton());
    expect(state.runSpecs).toEqual([]);
  });
});

describe("RunPage run deletion", () => {
  function finishedRun(status: RunSummary["status"]): RunSummary {
    return {
      id: "run-0007",
      scenario_id: "default",
      standard_id: "rls19-road",
      version: "1",
      profile: "default",
      status,
      started_at: "2026-01-01T10:00:00Z",
      finished_at: "2026-01-01T10:00:05Z",
      log_path: "runs/run-0007/run.log",
      // One artifact, so the deletion has a cached payload to drop: the ids
      // travel with the request because `runId` alone cannot address
      // `queryKeys.artifacts.content(...)`.
      artifacts: [
        {
          id: "art-1",
          kind: "results.receivers_csv",
          path: "runs/run-0007/results/receivers.csv",
          created_at: "2026-01-01T10:00:05Z",
        },
      ],
    };
  }

  function showRunPage(status: RunSummary["status"] = "completed") {
    state.runs = [finishedRun(status)];
    state.standards = [standard("rls19-road", "normative")];
    render(
      <MemoryRouter>
        <RunPage />
      </MemoryRouter>,
    );
  }

  function deleteButton(): HTMLElement {
    return screen.getByRole("button", { name: m.action_delete_run() });
  }

  it("offers no delete while the run is still writing its directory", () => {
    // The API refuses `run_not_finished`, and a button that is always refused
    // is not an offer.
    showRunPage("running");

    expect(
      screen.queryByRole("button", { name: m.action_delete_run() }),
    ).toBeNull();
  });

  it("asks before deleting, and deletes nothing until it is answered", () => {
    showRunPage();

    fireEvent.click(deleteButton());

    expect(screen.getByRole("alertdialog")).toHaveTextContent("run-0007");
    expect(state.deletedRunIds).toEqual([]);
  });

  it("says export bundles are kept where the backend keeps them", () => {
    // Which sentence is true is a property of the backend, and it has to be
    // said before the user agrees — `retainedPaths` only arrives afterwards.
    state.runsAgainstSavedModel = true;
    showRunPage();

    fireEvent.click(deleteButton());

    expect(screen.getByRole("alertdialog")).toHaveTextContent(
      m.confirm_delete_run_desc_exports_kept({ runId: "run-0007" }),
    );
  });

  it("says the bundle goes too where the backend keeps it inside the run", () => {
    state.runsAgainstSavedModel = false;
    showRunPage();

    fireEvent.click(deleteButton());

    expect(screen.getByRole("alertdialog")).toHaveTextContent(
      m.confirm_delete_run_desc_exports_lost({ runId: "run-0007" }),
    );
  });

  it("deletes the run once confirmed, and clears the selection", async () => {
    showRunPage();

    fireEvent.click(deleteButton());
    fireEvent.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: m.action_delete_run(),
      }),
    );

    expect(state.deletedRunIds).toEqual(["run-0007"]);
    expect(state.deletedArtifactIds).toEqual(["art-1"]);
    // The pane is gone; focus must not have been dropped on `<body>`. Radix
    // juggles focus across a frame on close, so this is awaited rather than
    // asserted on the spot.
    await waitFor(() => {
      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: m.action_new_run() }),
      );
    });
  });

  it("keeps the run when the confirmation is cancelled", () => {
    showRunPage();

    fireEvent.click(deleteButton());
    fireEvent.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: m.action_cancel(),
      }),
    );

    expect(state.deletedRunIds).toEqual([]);
  });

  it("shows the server's own words when the deletion is refused", () => {
    // `export_inside_run` cannot be pre-empted from here, and the hint names
    // the file to move.
    state.deleteRunError = new APIRequestError({
      code: ERROR_CODE_EXPORT_INSIDE_RUN,
      message: "export bundle lives inside the run directory",
      hint: "Move the export bundle out of .noise/runs/, then delete the run.",
    });
    showRunPage();

    const alert = screen.getByTestId("delete-run-error");
    expect(alert).toHaveAttribute(
      "data-error-code",
      ERROR_CODE_EXPORT_INSIDE_RUN,
    );
    expect(alert).toHaveTextContent("inside the run directory");
    expect(alert).toHaveTextContent("Move the export bundle out");
  });
});

/**
 * In API mode a run is computed in the background: `startRun` resolves on the
 * 202 and the run is followed through the polled list. So the page has to show
 * a running run's progress from the run itself — which is also all a reloaded
 * page has to go on — and offer to stop it there.
 */
describe("RunPage background run", () => {
  function runningRun(
    progress?: RunSummary["progress"],
    status: RunSummary["status"] = "running",
  ): RunSummary {
    return {
      id: "run-bg",
      scenario_id: "default",
      standard_id: "rls19-road",
      version: "2019",
      profile: "default",
      status,
      started_at: "2026-10-13T12:00:00Z",
      finished_at: "2026-10-13T12:00:00Z",
      log_path: ".noise/runs/run-bg/run.log",
      artifacts: [],
      ...(progress === undefined ? {} : { progress }),
    };
  }

  // What a reload in the middle of a run lands on: no dialog, no mutation,
  // only the list the server answers with.
  function showReloadedPage(run: RunSummary) {
    state.runs = [run];
    state.standards = [standard("rls19-road", "normative")];
    render(
      <MemoryRouter>
        <RunPage />
      </MemoryRouter>,
    );
  }

  it("reattaches to a running run and draws its progress with the time left", () => {
    showReloadedPage(
      runningRun({
        done: 3,
        total: 10,
        started_at: "2026-10-13T12:00:01Z",
        updated_at: "2026-10-13T12:00:31Z",
        eta_seconds: 70,
      }),
    );

    const bar = screen.getByRole("progressbar", {
      name: m.label_run_progress(),
    });
    expect(bar.getAttribute("aria-valuenow")).toBe("3");
    expect(bar.getAttribute("aria-valuemax")).toBe("10");
    expect(
      screen.getByText(m.status_run_progress({ done: 3, total: 10 })),
    ).toBeTruthy();
    // 70 s rounds up to two minutes rather than reading as one.
    expect(screen.getByTestId("run-progress-eta").textContent).toBe(
      m.status_run_eta_minutes({ minutes: 2 }),
    );
  });

  it("says the run is running, not starting, while it has no report", () => {
    // The row exists, so the run has started; a run that has not reported
    // yet, or a standard that never does (dummy-freefield), would otherwise
    // read "Starting…".
    showReloadedPage(runningRun());

    expect(screen.getByTestId("run-progress-running").textContent).toContain(
      m.msg_run_in_progress(),
    );
    expect(screen.queryByTestId("run-progress-starting")).toBeNull();
    expect(screen.queryByRole("progressbar")).toBeNull();
  });

  it("says why a failed run failed, from the last cause its log names", () => {
    state.logLines = [
      "2026-10-13T22:37:19Z run started",
      "2026-10-13T22:37:20Z computed 0 of 130 receivers",
      "2026-10-13T22:37:45Z rls19 compute failed: context canceled",
      "2026-10-13T22:37:45Z run cancelled: interrupt signal received",
      "2026-10-13T22:37:45Z run failed",
    ];
    showReloadedPage(runningRun(undefined, "failed"));

    expect(screen.getByTestId("run-failure-reason").textContent).toContain(
      "run cancelled: interrupt signal received",
    );
  });

  it("names no failure reason for a run that did not fail", () => {
    state.logLines = ["2026-10-13T22:37:45Z run completed"];
    showReloadedPage(runningRun(undefined, "completed"));

    expect(screen.queryByTestId("run-failure-reason")).toBeNull();
  });

  it("draws no bar for a run that has finished", () => {
    showReloadedPage(runningRun(undefined, "completed"));

    expect(screen.queryByTestId("run-progress")).toBeNull();
    expect(screen.queryByTestId("run-progress-starting")).toBeNull();
  });

  it("stops the run it shows when Cancel is pressed", () => {
    showReloadedPage(runningRun());

    fireEvent.click(
      screen.getByRole("button", { name: m.action_cancel_run() }),
    );

    expect(state.cancelledRunIds).toEqual(["run-bg"]);
  });

  it("says a stop was asked for until the run ends", () => {
    state.cancelRunRequested = true;
    showReloadedPage(runningRun());

    expect(screen.getByTestId("run-cancel-requested")).toBeTruthy();
    expect(
      screen
        .getByRole("button", { name: m.action_cancel_run() })
        .hasAttribute("disabled"),
    ).toBe(true);
  });

  it("shows the server's own words when the stop is refused", () => {
    state.cancelRunError = new APIRequestError({
      code: "run_not_owned",
      message: 'run "run-bg" was not started by this server',
      hint: "Stop it where it was started.",
    });
    showReloadedPage(runningRun());

    const callout = screen.getByTestId("run-cancel-error");
    expect(callout.getAttribute("data-error-code")).toBe("run_not_owned");
    expect(
      within(callout).getByText("Stop it where it was started."),
    ).toBeTruthy();
  });

  it("offers no Cancel on a finished run, nor where the backend cannot stop one", () => {
    showReloadedPage(runningRun(undefined, "failed"));
    expect(
      screen.queryByRole("button", { name: m.action_cancel_run() }),
    ).toBeNull();
  });

  it("offers no panel Cancel in browser mode, where runs end inside startRun", () => {
    state.runsAgainstSavedModel = false;
    showReloadedPage(runningRun());

    expect(
      screen.queryByRole("button", { name: m.action_cancel_run() }),
    ).toBeNull();
  });
});

describe("RunPage heading order", () => {
  const completedRun: RunSummary = {
    id: "run-1",
    scenario_id: "default",
    standard_id: "rls19-road",
    version: "1",
    profile: "default",
    status: "completed",
    started_at: "2026-01-01T10:00:00Z",
    finished_at: "2026-01-01T10:00:05Z",
    log_path: "runs/run-1/run.log",
    artifacts: [],
  };

  it("keeps heading levels contiguous with a run selected", () => {
    // Only a selected run renders the detail panel, and that is where the
    // levels once skipped from the page's h2 to h4 (axe `heading-order`).
    // The shell's h1 sits above this page, so a level of 2 is the entry.
    state.runs = [completedRun];
    state.standards = [standard("rls19-road", "normative")];
    render(
      <MemoryRouter>
        <RunPage />
      </MemoryRouter>,
    );

    const levels = screen
      .getAllByRole("heading")
      .map((h) => Number(h.tagName.slice(1)));
    expect(levels).toContain(3);
    let deepest = 1;
    for (const level of levels) {
      expect(level).toBeLessThanOrEqual(deepest + 1);
      deepest = Math.max(deepest, level);
    }
  });
});

/**
 * The progress timeline is parsed out of the raw run log by a pure function
 * the page does not export, so these drive it through `RunDetail` — the only
 * caller — with log lines shaped like the ones the CLI actually writes
 * (`backend/internal/app/run/pipeline.go`, `backend/internal/standards/modules`). Asserting on
 * the rendered steps rather than on the parser keeps them true when the parser
 * moves into a module of its own.
 */
describe("RunPage progress timeline", () => {
  // RFC3339 stamp plus the payload, exactly as `runLog.addf` emits it.
  const LOG_RUN_STARTED = "2026-01-01T10:00:00Z run started";
  const LOG_MODEL = "2026-01-01T10:00:00Z model=model/normalized.geojson";
  const LOG_SOURCES = "2026-01-01T10:00:01Z sources=12";
  const LOG_RECEIVERS = "2026-01-01T10:00:01Z receivers=400 grid=20x20";
  const LOG_COMPUTE = "2026-01-01T10:00:02Z stage=compute chunk=0 1/4";
  const LOG_OUTPUT_HASH = "2026-01-01T10:00:04Z output_hash=9f2c1b";
  const LOG_PERSISTED =
    "2026-01-01T10:00:04Z persisted=runs/run-1/results/run-summary.json";
  const LOG_COMPLETED = "2026-01-01T10:00:05Z run completed";
  const LOG_FAILED = "2026-01-01T10:00:05Z run failed";

  type StepState = "done" | "active" | "pending";

  function stepLabels(): string[] {
    return [
      m.timeline_run_started(),
      m.timeline_loading_model(),
      m.timeline_extracting_sources(),
      m.timeline_building_receivers(),
      m.timeline_computing(),
      m.timeline_persisting_outputs(),
      m.timeline_finalised(),
    ];
  }

  function progressSection(): HTMLElement {
    const section = screen.getByText(m.section_progress()).closest("section");
    if (!section) throw new Error("no progress section rendered");
    return section;
  }

  /** The step rows in the order they are painted. */
  function renderedLabels(): string[] {
    const known = new Set(stepLabels());
    return Array.from(progressSection().querySelectorAll("p"))
      .map((p) => p.textContent)
      .filter((text) => known.has(text));
  }

  /**
   * The timeline is an ordered list, so a step is a list item rather than
   * whatever two levels of `parentElement` happened to land on.
   */
  function stepRow(label: string): HTMLElement {
    const row = within(progressSection())
      .getAllByRole("listitem")
      .find((item) => item.textContent.startsWith(label));
    if (!row) throw new Error(`no timeline row for "${label}"`);
    return row;
  }

  /**
   * The step's marker carries its state as its own accessible name — the
   * tick, the spinner and the dot are decoration behind it — so the state can
   * be read the way a screen reader announces it rather than inferred from a
   * CSS class. Mapping the name back to the enum also pins that each state
   * really does say something different out loud.
   */
  function stepState(label: string): StepState {
    const name = within(stepRow(label))
      .getByRole("img")
      .getAttribute("aria-label");
    if (name === m.timeline_status_done()) return "done";
    if (name === m.timeline_status_active()) return "active";
    if (name === m.timeline_status_pending()) return "pending";
    throw new Error(`unknown timeline state "${name ?? ""}" on "${label}"`);
  }

  function stepStates(): StepState[] {
    return stepLabels().map(stepState);
  }

  function stepTimestamp(label: string): string | null {
    const paragraphs = stepRow(label).querySelectorAll("p");
    return paragraphs.length > 1 ? (paragraphs[1]?.textContent ?? null) : null;
  }

  function showRun(status: RunSummary["status"], lines: string[]) {
    state.logLines = lines;
    state.standards = [standard("rls19-road", "normative")];
    state.runs = [
      {
        id: "run-1",
        scenario_id: "default",
        standard_id: "rls19-road",
        version: "1",
        profile: "default",
        status,
        started_at: "2026-01-01T10:00:00Z",
        finished_at: "2026-01-01T10:00:05Z",
        log_path: "runs/run-1/run.log",
        artifacts: [],
      } satisfies RunSummary,
    ];
    render(
      <MemoryRouter>
        <RunPage />
      </MemoryRouter>,
    );
  }

  it("lists the seven pipeline steps in order whatever the log holds", () => {
    showRun("running", []);

    expect(renderedLabels()).toEqual(stepLabels());
  });

  it("marks only the first step active for an empty log", () => {
    showRun("running", []);

    expect(stepStates()).toEqual([
      "active",
      "pending",
      "pending",
      "pending",
      "pending",
      "pending",
      "pending",
    ]);
    expect(stepTimestamp(m.timeline_run_started())).toBeNull();
  });

  it("marks the step the run is on as the current one", () => {
    showRun("running", [LOG_RUN_STARTED, LOG_MODEL, LOG_SOURCES]);

    const current = within(progressSection())
      .getAllByRole("listitem")
      .filter((item) => item.getAttribute("aria-current") === "step");

    expect(current).toHaveLength(1);
    expect(current[0]?.textContent).toContain(m.timeline_building_receivers());
  });

  it("leaves no step current once the run has finished", () => {
    showRun("completed", [LOG_RUN_STARTED, LOG_COMPLETED]);

    expect(
      within(progressSection())
        .getAllByRole("listitem")
        .filter((item) => item.hasAttribute("aria-current")),
    ).toEqual([]);
  });

  it("marks the matched stages done and the next one active mid-run", () => {
    showRun("running", [LOG_RUN_STARTED, LOG_MODEL, LOG_SOURCES]);

    expect(stepStates()).toEqual([
      "done",
      "done",
      "done",
      "active",
      "pending",
      "pending",
      "pending",
    ]);
  });

  it("stamps a matched step with the first log line that matched it", () => {
    showRun("running", [LOG_RUN_STARTED, LOG_MODEL, LOG_SOURCES]);

    // The raw RFC3339 stamp, sliced from the line rather than formatted.
    expect(stepTimestamp(m.timeline_run_started())).toBe(
      "2026-01-01T10:00:00Z",
    );
    expect(stepTimestamp(m.timeline_extracting_sources())).toBe(
      "2026-01-01T10:00:01Z",
    );
    expect(stepTimestamp(m.timeline_building_receivers())).toBeNull();
  });

  it("marks every step done and none active for a completed run", () => {
    showRun("completed", [
      LOG_RUN_STARTED,
      LOG_MODEL,
      LOG_SOURCES,
      LOG_RECEIVERS,
      LOG_COMPUTE,
      LOG_OUTPUT_HASH,
      LOG_PERSISTED,
      LOG_COMPLETED,
    ]);

    expect(stepStates()).toEqual([
      "done",
      "done",
      "done",
      "done",
      "done",
      "done",
      "done",
    ]);
  });

  it("leaves the stage a failed run never reached pending, and none active", () => {
    // The log stops at the compute stage, so nothing was persisted — but the
    // closing "run failed" line still ticks the last step. A step later than
    // an unreached one can therefore read as done.
    showRun("failed", [
      LOG_RUN_STARTED,
      LOG_MODEL,
      LOG_SOURCES,
      LOG_RECEIVERS,
      LOG_COMPUTE,
      LOG_FAILED,
    ]);

    expect(stepStates()).toEqual([
      "done",
      "done",
      "done",
      "done",
      "done",
      "pending",
      "done",
    ]);
    expect(stepStates()).not.toContain("active");
  });
});

/**
 * Standard → version → profile → parameters is a cascade: each choice resets
 * everything below it, and the parameter values are seeded from the selected
 * profile's own defaults. The reset handlers and the render-phase seeding are
 * the subtlest part of the dialog, so they are pinned here before they move
 * into a hook.
 */
describe("RunPage standard cascade", () => {
  function profileWith(
    name: string,
    parameters: ParameterDefinition[],
  ): ProfileInfo {
    return {
      name,
      supported_source_types: ["point"],
      supported_indicators: ["Lden"],
      parameters,
    };
  }

  const standardA: StandardDescriptor = {
    id: "rls19-road",
    description: "rls19-road description",
    default_version: "2020",
    evidence_tier: "normative",
    versions: [
      {
        name: "2020",
        default_profile: "urban",
        profiles: [
          profileWith("urban", [
            {
              name: "grid_spacing",
              kind: "string",
              required: false,
              default_value: "10",
            },
          ]),
          profileWith("rural", [
            {
              name: "grid_spacing",
              kind: "string",
              required: false,
              default_value: "25",
            },
            // No default: the seeding has to fall back to the empty string.
            { name: "wind_correction", kind: "string", required: false },
          ]),
        ],
      },
      {
        name: "2019",
        default_profile: "legacy",
        profiles: [
          profileWith("legacy", [
            {
              name: "grid_spacing",
              kind: "string",
              required: false,
              default_value: "50",
            },
          ]),
        ],
      },
    ],
  };

  const standardB: StandardDescriptor = {
    id: "schall03",
    description: "schall03 description",
    default_version: "2014",
    evidence_tier: "normative",
    versions: [
      {
        name: "2014",
        default_profile: "standard",
        profiles: [
          profileWith("standard", [
            {
              name: "grid_spacing",
              kind: "string",
              required: false,
              default_value: "200",
            },
          ]),
        ],
      },
    ],
  };

  function versionTrigger(): HTMLElement {
    return screen.getByRole("combobox", { name: m.label_version() });
  }

  function profileTrigger(): HTMLElement {
    return screen.getByRole("combobox", { name: m.label_profile() });
  }

  // Addressed by id rather than by rendered text. The backend's name used to be
  // printed beside the label and this helper matched on it; it is no longer on
  // screen, and the label that replaced it is the parameter's own name in the
  // reader's language — which is what "labels a parameter" below asserts, and
  // not a thing every other case should have to restate to find its field.
  function parameter(name: string): HTMLElement {
    const field = document.getElementById(`param-${name}`);
    expect(field, `no control for ${name}`).not.toBeNull();
    return field as HTMLElement;
  }

  it("labels a parameter, and prints its backend name nowhere", () => {
    openRunDialog([standardA]);

    // `standardA` is not one of the three modules the catalogue names, so the
    // label is the humanised form — which is the point: whichever rule produced
    // it, `grid_spacing` itself does not reach the screen. It said the same
    // thing as the label in a spelling only the CLI reads, once per field.
    const field = parameter("grid_spacing");
    const row = field.closest("div");
    expect(row?.querySelector("label")?.textContent).toContain("Grid spacing");
    expect(
      within(screen.getByRole("dialog")).queryByText(/grid_spacing/),
    ).toBeNull();
  });

  it("groups the parameters under headings", () => {
    openRunDialog([standardA]);

    // `grid_spacing` groups by its prefix, and the legend says so.
    expect(screen.getByText(m.param_group_grid())).not.toBeNull();
  });

  it("seeds the parameters from the default profile when the dialog opens", () => {
    openRunDialog([standardA]);

    expect(versionTrigger()).toHaveTextContent("2020");
    expect(profileTrigger()).toHaveTextContent("urban");
    expect(parameter("grid_spacing")).toHaveValue("10");
  });

  it("resets version, profile and parameters when the standard changes", () => {
    openRunDialog([standardA, standardB]);

    selectOption(m.label_version(), "2019");
    expect(profileTrigger()).toHaveTextContent("legacy");
    expect(parameter("grid_spacing")).toHaveValue("50");

    selectStandard("schall03");

    expect(versionTrigger()).toHaveTextContent("2014");
    expect(profileTrigger()).toHaveTextContent("standard");
    expect(parameter("grid_spacing")).toHaveValue("200");
  });

  it("returns a re-selected standard to its own defaults, not the last choice", () => {
    openRunDialog([standardA, standardB]);

    selectOption(m.label_version(), "2019");
    selectStandard("schall03");
    selectStandard("rls19-road");

    expect(versionTrigger()).toHaveTextContent("2020");
    expect(profileTrigger()).toHaveTextContent("urban");
    expect(parameter("grid_spacing")).toHaveValue("10");
  });

  it("resets profile and parameters when the version changes", () => {
    openRunDialog([standardA]);

    selectOption(m.label_profile(), "rural");
    expect(parameter("grid_spacing")).toHaveValue("25");

    selectOption(m.label_version(), "2019");

    expect(profileTrigger()).toHaveTextContent("legacy");
    expect(parameter("grid_spacing")).toHaveValue("50");
  });

  it("reseeds the parameters from the profile's own default values", () => {
    openRunDialog([standardA]);

    selectOption(m.label_profile(), "rural");

    expect(parameter("grid_spacing")).toHaveValue("25");
    // A parameter the profile declares without a default seeds as empty
    // rather than being left out of the form.
    expect(parameter("wind_correction")).toHaveValue("");
  });

  it("drops the previous profile's fields rather than carrying them over", () => {
    openRunDialog([standardA]);

    // Queried by the control's id rather than by text: this is about whether
    // the field is mounted at all, not about what it is called.
    selectOption(m.label_profile(), "rural");
    expect(document.getElementById("param-wind_correction")).not.toBeNull();

    selectOption(m.label_profile(), "urban");

    expect(document.getElementById("param-wind_correction")).toBeNull();
    expect(parameter("grid_spacing")).toHaveValue("10");
  });

  /**
   * Every value a field held while `run` ran, in order — including the ones
   * that lived for a single commit. React writes a controlled input's value to
   * the `value` attribute as well as to the property, so each mutation record
   * carries what the field showed before that write.
   */
  function valuesShownDuring(field: HTMLElement, run: () => void): string[] {
    const observer = new MutationObserver(() => {
      /* records are drained by hand, not on the microtask */
    });
    observer.observe(field, {
      attributes: true,
      attributeFilter: ["value"],
      attributeOldValue: true,
    });
    run();
    const shown = observer.takeRecords().map((r) => r.oldValue ?? "");
    observer.disconnect();
    shown.push((field as HTMLInputElement).value);
    return shown;
  }

  it("shows the new profile's defaults in the same commit as the switch", () => {
    // The seeding is a render-phase `setParams` guarded by the profile key, so
    // the switch and the new values land in one commit and the field is never
    // painted empty. Deferring it to an effect would split that in two: the
    // `setParams({})` in the reset handler would commit first, showing "", and
    // only the following commit would carry the defaults. Both end in the same
    // final value, so it is the sequence that has to be asserted.
    openRunDialog([standardA]);

    fireEvent.change(parameter("grid_spacing"), { target: { value: "999" } });
    expect(parameter("grid_spacing")).toHaveValue("999");

    const shown = valuesShownDuring(parameter("grid_spacing"), () => {
      selectOption(m.label_profile(), "rural");
    });

    expect(shown).toEqual(["999", "25"]);
  });

  it("sends the reseeded parameters, not the edited ones, with the run", () => {
    openRunDialog([standardA]);

    fireEvent.change(parameter("grid_spacing"), { target: { value: "999" } });
    selectOption(m.label_profile(), "rural");
    fireEvent.click(startRunButton());

    expect(state.runSpecs).toHaveLength(1);
    expect(state.runSpecs[0]).toMatchObject({
      standardId: "rls19-road",
      version: "2020",
      profile: "rural",
      params: { grid_spacing: "25", wind_correction: "" },
    });
  });
});

describe("RunPage proposed sources", () => {
  /** A point source traced from imagery and not yet confirmed. */
  function proposedSource(
    id: string,
    properties: Record<string, unknown>,
  ): ModelFeature {
    return {
      id,
      kind: "source",
      sourceType: "point",
      geometry: { type: "Point", coordinates: [10.001, 51.001] },
      properties: { ...properties, review_status: "proposed" },
    };
  }

  function placeSources(...features: ModelFeature[]) {
    const store = useModelStore.getState();
    store.addFeature(sampleFeature);
    for (const feature of features) store.addFeature(feature);
    useModelStore.getState().markClean();
  }

  function answer(
    overrides: Partial<ReviewSourcesResponse>,
  ): () => Promise<ReviewSourcesResponse> {
    return () =>
      Promise.resolve({
        excluded_ids: [],
        left_out_ids: [],
        proposed_count: 0,
        left_out_proposed_count: 0,
        rejected_count: 0,
        metadata: {},
        ...overrides,
      });
  }

  it("starts an RLS-19 run over a proposed rail line it leaves out, without the opt-in", async () => {
    state.runsAgainstSavedModel = false;
    state.reviewAnswer = answer({ left_out_ids: ["traced-rail"] });
    placeSources(proposedSource("traced-rail", { railway: "rail" }));
    openRunDialog([standard("rls19-road", "normative")]);

    await waitFor(() => {
      expect(startRunButton()).toBeEnabled();
    });
    expect(screen.queryByLabelText(m.label_allow_unconfirmed())).toBeNull();

    // The question is the run's: its standard, every source, and the opt-in
    // set, so the answer is a count rather than the run's refusal.
    const asked = state.reviewRequests.at(-1);
    expect(asked).toMatchObject({
      standard_id: "rls19-road",
      allow_unconfirmed: true,
    });
    const sent = asked?.model as { features: { id: string }[] };
    expect(sent.features.map((feature) => feature.id)).toEqual([
      "s1",
      "traced-rail",
    ]);

    fireEvent.click(startRunButton());
    expect(state.runSpecs.at(-1)).not.toHaveProperty("allowUnconfirmed");
  });

  it("holds the run while the answer is out, counting every proposed source", () => {
    state.reviewAnswer = () => new Promise(() => undefined);
    placeSources(proposedSource("traced-rail", { railway: "rail" }));
    openRunDialog([standard("rls19-road", "normative")]);

    expect(startRunButton()).toBeDisabled();
    // Until the run has answered, the count is the model's, and the message
    // says so: it claims nothing about what the run computes.
    expect(
      screen.getByText(m.msg_proposed_sources_model({ count: 1 })),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(m.msg_proposed_sources_run({ count: 1 })),
    ).toBeNull();
  });

  it("names the proposed sources the run computes as the run's, not the model's", async () => {
    // Two proposed sources in the model; an RLS-19 run computes the road and
    // leaves the rail line out. The count shown is the run's, and the message
    // must not read as if the model held only that many.
    state.reviewAnswer = answer({
      proposed_count: 1,
      left_out_ids: ["traced-rail"],
      left_out_proposed_count: 1,
    });
    placeSources(
      proposedSource("traced-road", { highway: "service" }),
      proposedSource("traced-rail", { railway: "rail" }),
    );
    openRunDialog([standard("rls19-road", "normative")]);

    expect(
      await screen.findByText(m.msg_proposed_sources_run({ count: 1 })),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(m.msg_proposed_sources_model({ count: 1 })),
    ).toBeNull();
    expect(
      screen.queryByText(m.msg_proposed_sources_model({ count: 2 })),
    ).toBeNull();
    // The one it leaves out is named too, in a sentence of its own: the model
    // still holds it.
    expect(
      screen.getByText(m.msg_proposed_sources_left_out({ count: 1 })),
    ).toBeInTheDocument();
  });

  it("still holds an RLS-19 run over a proposed road until the user opts in", async () => {
    state.reviewAnswer = answer({ proposed_count: 1 });
    placeSources(proposedSource("traced-road", { highway: "service" }));
    openRunDialog([standard("rls19-road", "normative")]);

    await waitFor(() => {
      expect(state.reviewRequests.length).toBeGreaterThan(0);
    });
    expect(startRunButton()).toBeDisabled();
    expect(
      await screen.findByText(m.msg_proposed_sources_run({ count: 1 })),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByLabelText(m.label_allow_unconfirmed()));
    expect(startRunButton()).toBeEnabled();
  });

  it("starts a normative Schall 03 run over a proposed road it leaves out, and says it leaves it out", async () => {
    state.reviewAnswer = answer({
      left_out_ids: ["traced-road"],
      left_out_proposed_count: 1,
    });
    placeSources(proposedSource("traced-road", { highway: "service" }));
    openRunDialog([standard("schall03", "normative")]);

    await waitFor(() => {
      expect(startRunButton()).toBeEnabled();
    });
    expect(state.reviewRequests.at(-1)?.standard_id).toBe("schall03");
    // The run computes no proposed source, but the model still holds one:
    // the dialog names it as left out rather than say nothing.
    expect(
      await screen.findByText(m.msg_proposed_sources_left_out({ count: 1 })),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(m.msg_proposed_sources_run({ count: 1 })),
    ).toBeNull();
    expect(
      screen.queryByText(m.msg_proposed_sources_model({ count: 1 })),
    ).toBeNull();
    expect(screen.queryByLabelText(m.label_allow_unconfirmed())).toBeNull();
  });

  it("names no left-out source while the answer is out", () => {
    state.reviewAnswer = () => new Promise(() => undefined);
    placeSources(proposedSource("traced-road", { highway: "service" }));
    openRunDialog([standard("schall03", "normative")]);

    // Until the run has answered, nobody knows what it leaves out.
    expect(
      screen.getByText(m.msg_proposed_sources_model({ count: 1 })),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(m.msg_proposed_sources_left_out({ count: 1 })),
    ).toBeNull();
  });

  it("names no left-out source when none the run leaves out is proposed", async () => {
    // A rail line nobody traced from imagery, left out of an RLS-19 run.
    state.reviewAnswer = answer({ left_out_ids: ["rail"] });
    placeSources({
      id: "rail",
      kind: "source",
      sourceType: "point",
      geometry: { type: "Point", coordinates: [10.001, 51.001] },
      properties: { railway: "rail" },
    });
    openRunDialog([standard("rls19-road", "normative")]);

    await waitFor(() => {
      expect(state.reviewRequests.length).toBeGreaterThan(0);
    });
    await waitFor(() => {
      expect(startRunButton()).toBeEnabled();
    });
    expect(
      screen.queryByText(m.msg_proposed_sources_left_out({ count: 1 })),
    ).toBeNull();
  });

  it("shows the run's refusal of a source marked as both road and rail, and holds the run", async () => {
    const refusal =
      'sources: run.sources: source feature "tram-street" carries road data ("highway") and rail data ("railway")';
    state.reviewAnswer = () => Promise.reject(new SourceReviewRefusal(refusal));
    placeSources({
      id: "tram-street",
      kind: "source",
      sourceType: "point",
      geometry: { type: "Point", coordinates: [10.002, 51.002] },
      properties: { highway: "tertiary", railway: "tram" },
    });
    openRunDialog([standard("rls19-road", "normative")]);

    expect(
      await screen.findByTestId("source-review-refused"),
    ).toHaveTextContent(refusal);
    expect(startRunButton()).toBeDisabled();
  });

  it("does not hold a run on a failure that is not the run's refusal", async () => {
    state.reviewAnswer = () => Promise.reject(new TypeError("Failed to fetch"));
    openRunDialog([standard("rls19-road", "normative")]);

    await waitFor(() => {
      expect(state.reviewRequests.length).toBeGreaterThan(0);
    });
    expect(screen.queryByTestId("source-review-refused")).toBeNull();
    expect(startRunButton()).toBeEnabled();
  });

  it("previews the grid over the sources the run computes", async () => {
    state.reviewAnswer = answer({
      excluded_ids: ["gone"],
      left_out_ids: ["traced-rail"],
    });
    placeSources(proposedSource("traced-rail", { railway: "rail" }));
    openRunDialog([standard("rls19-road", "normative")]);

    // Every source while the answer is out, as before.
    expect(state.gridExtentLeftOut[0]).toBeNull();
    await waitFor(() => {
      expect([...(state.gridExtentLeftOut.at(-1) ?? [])].sort()).toEqual([
        "gone",
        "traced-rail",
      ]);
    });
  });

  it("keeps the gate and the grid preview while the grid resolution is typed", async () => {
    state.runsAgainstSavedModel = false;
    state.reviewAnswer = answer({ left_out_ids: ["traced-rail"] });
    placeSources(proposedSource("traced-rail", { railway: "rail" }));
    const rls19: StandardDescriptor = {
      ...standard("rls19-road", "normative"),
      versions: [
        {
          name: "1",
          default_profile: "default",
          profiles: [
            {
              name: "default",
              supported_source_types: ["point"],
              supported_indicators: ["LrDay"],
              parameters: [
                {
                  name: "grid_resolution_m",
                  kind: "float",
                  required: false,
                  default_value: "10",
                },
              ],
            },
          ],
        },
      ],
    };
    openRunDialog([rls19]);

    await waitFor(() => {
      expect(startRunButton()).toBeEnabled();
      expect(state.gridExtentLeftOut.at(-1)).not.toBeNull();
    });
    // Settled: the preview has projected, the review has answered.
    await new Promise((resolve) => setTimeout(resolve, 400));
    const projections = state.transformRequests.length;
    const reviews = state.reviewRequests.length;
    const extents = state.extentRequests.length;
    expect(extents).toBeGreaterThan(0);

    const field = document.getElementById("param-grid_resolution_m");
    expect(field).not.toBeNull();
    for (const value of ["1", "15", "150"]) {
      fireEvent.change(field as HTMLElement, { target: { value } });
      // Not for a render: neither the gate nor the opt-in flickers.
      expect(startRunButton()).toBeEnabled();
      expect(screen.queryByLabelText(m.label_allow_unconfirmed())).toBeNull();
      expect(state.gridExtentLeftOut.at(-1)).not.toBeNull();
    }

    await new Promise((resolve) => setTimeout(resolve, 400));
    expect(state.transformRequests).toHaveLength(projections);
    expect(state.reviewRequests).toHaveLength(reviews);
    expect(state.extentRequests).toHaveLength(extents);
    expect(startRunButton()).toBeEnabled();
  });
});
