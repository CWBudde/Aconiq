import { m } from "@/i18n/messages";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  render,
  screen,
  fireEvent,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createMemoryRouter, RouterProvider } from "react-router";
import ImportPage from "./import";
import { clearModelCheck, useSettledCheck } from "@/model/model-check";
import { settleModelCheck } from "@/model/model-check-testing";
import { useModelStore } from "@/model/model-store";
import type { ModelFeature } from "@/model/types";

// The real validator, held back where a test has to look at the wait.
const kernel = vi.hoisted(() => ({
  gate: Promise.resolve(),
  down: false,
  asked: 0,
}));

vi.mock("@/wasm/validation-kernel", async () => {
  const node = await import("@/wasm/validation-kernel-node");
  return {
    validateWithKernel: async (
      ...args: Parameters<typeof node.validateWithKernel>
    ) => {
      kernel.asked += 1;
      await kernel.gate;
      if (kernel.down) throw new Error("no kernel");
      return node.validateWithKernel(...args);
    },
  };
});

const validGeoJSON = JSON.stringify({
  type: "FeatureCollection",
  features: [
    {
      type: "Feature",
      properties: { kind: "source", source_type: "point" },
      geometry: { type: "Point", coordinates: [10, 51] },
    },
    {
      type: "Feature",
      properties: { kind: "building", height_m: 10 },
      geometry: {
        type: "Polygon",
        coordinates: [
          [
            [0, 0],
            [1, 0],
            [1, 1],
            [0, 1],
            [0, 0],
          ],
        ],
      },
    },
  ],
});

/** What `aconiq import` writes: features, receivers and the calculation area. */
const projectGeoJSON = JSON.stringify({
  type: "FeatureCollection",
  features: [
    {
      type: "Feature",
      properties: { id: "src-1", kind: "source", source_type: "point" },
      geometry: { type: "Point", coordinates: [10, 51] },
    },
    {
      type: "Feature",
      properties: { id: "rcv-1", kind: "receiver", height_m: 4 },
      geometry: { type: "Point", coordinates: [10.001, 51.001] },
    },
    {
      type: "Feature",
      properties: { id: "area-1", kind: "calc-area" },
      geometry: {
        type: "Polygon",
        coordinates: [
          [
            [0, 0],
            [2, 0],
            [2, 2],
            [0, 0],
          ],
        ],
      },
    },
  ],
});

/** Something to import with nothing for the validator to check. */
const areaOnlyGeoJSON = JSON.stringify({
  type: "FeatureCollection",
  features: [
    {
      type: "Feature",
      properties: { id: "area-1", kind: "calc-area" },
      geometry: {
        type: "Polygon",
        coordinates: [
          [
            [0, 0],
            [2, 0],
            [2, 2],
            [0, 0],
          ],
        ],
      },
    },
  ],
});

/**
 * One id used twice, once as a feature and once as a receiver — the cross-kind
 * collision the validator reports and `planMerge` resolves by landing
 * the feature and skipping the receiver.
 */
const collidingKindsGeoJSON = JSON.stringify({
  type: "FeatureCollection",
  features: [
    {
      type: "Feature",
      properties: { id: "dup", kind: "source", source_type: "point" },
      geometry: { type: "Point", coordinates: [10, 51] },
    },
    {
      type: "Feature",
      properties: { id: "dup", kind: "receiver", height_m: 4 },
      geometry: { type: "Point", coordinates: [10.002, 51.002] },
    },
  ],
});

/** Already in the workspace when a test wants the import to have a choice. */
const existing: ModelFeature = {
  id: "placed-1",
  kind: "source",
  sourceType: "point",
  geometry: { type: "Point", coordinates: [9, 50] },
};

/** One source of an unknown type: an error the report can name an id for. */
const invalidGeoJSON = JSON.stringify({
  type: "FeatureCollection",
  features: [
    {
      type: "Feature",
      properties: { id: "broken-1", kind: "source", source_type: "volume" },
      geometry: { type: "Point", coordinates: [10, 51] },
    },
  ],
});

/**
 * The same model in EPSG:25832, declared the way `aconiq import` declares it.
 * The coordinates are metric eastings and northings, so reading this file as
 * EPSG:4326 is not a mislabelling that comes out in the wash — `transform`
 * refuses 549829 as a longitude.
 */
const projectedGeoJSON = JSON.stringify({
  type: "FeatureCollection",
  crs: { type: "name", properties: { name: "EPSG:25832" } },
  features: [
    {
      type: "Feature",
      properties: { id: "src-25832", kind: "source", source_type: "point" },
      geometry: { type: "Point", coordinates: [549829.86, 5803100.34] },
    },
  ],
});

function makeFile(content: string, name = "model.geojson"): File {
  return new File([content], name, { type: "application/json" });
}

function getFileInput(): HTMLInputElement {
  const input = document.querySelector<HTMLInputElement>('input[type="file"]');
  if (!input) {
    throw new Error("file input not found");
  }
  return input;
}

/** Waits for the preview and for the answer about what it shows. */
async function previewChecked(): Promise<void> {
  await screen.findByText("Import Preview");
  await waitFor(() => {
    expect(screen.queryByText(m.status_model_checking())).toBeNull();
  });
}

function renderImportPage() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
      },
      mutations: {
        retry: false,
      },
    },
  });
  const router = createMemoryRouter(
    [
      { path: "/import", element: <ImportPage /> },
      { path: "/model", element: <div>Map page</div> },
    ],
    { initialEntries: ["/import"] },
  );
  return render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useModelStore.getState().reset();
  clearModelCheck();
  kernel.gate = Promise.resolve();
  kernel.down = false;
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("ImportPage", () => {
  it("renders the upload step initially", () => {
    renderImportPage();
    expect(screen.getByText("Import GeoJSON")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /choose file/i }),
    ).toBeInTheDocument();
  });

  it("shows preview after a valid file is selected", async () => {
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(validGeoJSON)] } });
    await waitFor(() => {
      expect(screen.getByText("Import Preview")).toBeInTheDocument();
    });
    expect(screen.getByText(/2 features normalized/i)).toBeInTheDocument();
  });

  it("shows an error for invalid JSON", async () => {
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile("not json")] } });
    await waitFor(() => {
      expect(screen.getByText(/failed to parse/i)).toBeInTheDocument();
    });
  });

  it("shows an error for a non-FeatureCollection JSON", async () => {
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, {
      target: { files: [makeFile('{"type":"Feature"}')] },
    });
    await waitFor(() => {
      expect(
        screen.getByText(/must be a GeoJSON FeatureCollection/i),
      ).toBeInTheDocument();
    });
  });

  /**
   * Imports into an empty workspace, where there is one button and no dialog.
   */
  function confirmImport() {
    fireEvent.click(screen.getByRole("button", { name: /import/i }));
  }

  /** Imports into a workspace that already holds something, by replacing it. */
  function replaceWorkspace() {
    fireEvent.click(
      screen.getByRole("button", { name: m.action_import_replace() }),
    );
    fireEvent.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: /import/i,
      }),
    );
  }

  /** Puts one feature in the workspace, so the import has something to lose. */
  function seedWorkspace(feature: ModelFeature = existing) {
    act(() => {
      useModelStore.getState().addFeature(feature);
    });
  }

  it("refuses an empty file above the validator", async () => {
    // The validator answers an empty model with `model.empty`. The page's
    // refusal names the file and the validator's names the model, so the
    // refusal has to happen above it.
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, {
      target: {
        files: [makeFile('{"type":"FeatureCollection","features":[]}')],
      },
    });

    await waitFor(() => {
      expect(screen.getByText(m.msg_import_nothing())).toBeInTheDocument();
    });
    expect(screen.queryByText(m.msg_validation_model_empty())).toBeNull();
    // Still on the upload step, where another file can be chosen.
    expect(screen.getByText("Import GeoJSON")).toBeInTheDocument();
  });

  it("refuses a file whose every feature was skipped", async () => {
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, {
      target: {
        files: [
          makeFile(
            JSON.stringify({
              type: "FeatureCollection",
              features: [
                {
                  type: "Feature",
                  properties: { kind: "terrain" },
                  geometry: { type: "Point", coordinates: [10, 51] },
                },
              ],
            }),
          ),
        ],
      },
    });

    await waitFor(() => {
      expect(screen.getByText(m.msg_import_nothing())).toBeInTheDocument();
    });
  });

  it("previews a file that holds only a calculation area", async () => {
    // Something to import, and nothing in it a run could compute.
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(areaOnlyGeoJSON)] } });

    await previewChecked();
    expect(screen.getByText(m.label_calc_area())).toBeInTheDocument();
    expect(screen.queryByText(m.msg_validation_model_empty())).toBeNull();
  });

  it("asks before replacing the workspace, and replaces nothing until then", async () => {
    seedWorkspace();
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(validGeoJSON)] } });
    await previewChecked();

    fireEvent.click(
      screen.getByRole("button", { name: m.action_import_replace() }),
    );

    // `loadModel` replaces the model outright and resets the command stack
    // rather than extending it, so no undo covers it.
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
    expect(useModelStore.getState().features).toEqual([existing]);
  });

  it("replaces everything the workspace held once confirmed", async () => {
    seedWorkspace();
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(validGeoJSON)] } });
    await previewChecked();

    replaceWorkspace();

    expect(useModelStore.getState().features).toHaveLength(2);
    expect(
      useModelStore.getState().features.some((f) => f.id === existing.id),
    ).toBe(false);
  });

  it("offers one button and no dialog when the workspace is empty", async () => {
    // Nothing to lose is nothing to choose between: Add and Replace would do
    // the same thing, so the reader is asked neither question.
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(validGeoJSON)] } });
    await previewChecked();

    expect(
      screen.queryByRole("button", { name: m.action_import_add() }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: m.action_import_replace() }),
    ).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: /import/i }));

    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(useModelStore.getState().features).toHaveLength(2);
  });

  it("adds to the workspace without asking, keeping what is there", async () => {
    seedWorkspace();
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(validGeoJSON)] } });
    await previewChecked();

    fireEvent.click(
      screen.getByRole("button", { name: m.action_import_add() }),
    );

    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(useModelStore.getState().features).toHaveLength(3);
    expect(useModelStore.getState().features[0]).toEqual(existing);
  });

  it("is one undo, however many features the add brought", async () => {
    seedWorkspace();
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(validGeoJSON)] } });
    await previewChecked();
    fireEvent.click(
      screen.getByRole("button", { name: m.action_import_add() }),
    );

    act(() => {
      useModelStore.getState().undo();
    });

    expect(useModelStore.getState().features).toEqual([existing]);
  });

  it("says what the add will skip before the reader commits to it", async () => {
    // The dialog must not be where the user first learns what will happen —
    // and Add has no dialog at all.
    seedWorkspace({ ...existing, id: "src-1" });
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(projectGeoJSON)] } });
    await previewChecked();

    expect(
      screen.getByText(m.msg_import_skips_existing({ count: 1 })),
    ).toBeInTheDocument();
  });

  it("reports what actually landed, not what the file held", async () => {
    seedWorkspace({ ...existing, id: "src-1" });
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(projectGeoJSON)] } });
    await previewChecked();
    fireEvent.click(
      screen.getByRole("button", { name: m.action_import_add() }),
    );

    // Two of the three arrived — the receiver and the calculation area.
    // `src-1` was already there.
    expect(
      screen.getByText(`2 ${m.msg_import_complete_description()}`),
    ).toBeInTheDocument();
  });

  it("counts the calculation area as one of the objects it imports", async () => {
    // A file holding nothing else still changes the model, so a button reading
    // "Import 0 objects" was offering to do nothing — and the done step then
    // reported nothing either.
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(areaOnlyGeoJSON)] } });
    await previewChecked();

    fireEvent.click(
      screen.getByRole("button", {
        name: m.action_import_features({ count: 1 }),
      }),
    );

    expect(
      screen.getByText(`1 ${m.msg_import_complete_description()}`),
    ).toBeInTheDocument();
    expect(useModelStore.getState().calcArea).not.toBeNull();
  });

  it("does not report a duplicate the add itself resolved", async () => {
    // The file names one id twice, once as a feature and once as a receiver,
    // which the validator reports as `feature.id.duplicate`. The
    // merge lands the feature and skips the receiver, so the model it produced
    // holds no duplicate — filtering the *pre-merge* report by the landed ids
    // kept the finding, because the id it names is exactly the one that landed.
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, {
      target: { files: [makeFile(collidingKindsGeoJSON)] },
    });
    await previewChecked();
    expect(
      screen.getByText(m.msg_validation_feature_id_duplicate()),
    ).toBeInTheDocument();

    fireEvent.click(
      screen.getByRole("button", {
        name: m.action_import_features({ count: 2 }),
      }),
    );
    await settleModelCheck();

    expect(
      screen.queryByText(m.msg_validation_feature_id_duplicate()),
    ).toBeNull();
  });

  it("loads features into the model store on confirm", async () => {
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(validGeoJSON)] } });
    await previewChecked();
    confirmImport();
    expect(useModelStore.getState().features).toHaveLength(2);
  });

  it("moves focus to the done step's action, not to the body", async () => {
    // Confirming removes the Import button the dialog was opened from, so
    // Radix restores focus to an element that no longer exists and it falls to
    // `<body>`. Nothing in the axe baseline covers a lost focus target.
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(validGeoJSON)] } });
    await previewChecked();
    confirmImport();

    await waitFor(() => {
      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: m.action_go_to_map() }),
      );
    });
  });

  it("shows done step after confirm", async () => {
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(validGeoJSON)] } });
    await previewChecked();
    confirmImport();
    expect(screen.getByText("Import Complete")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /go to map/i }),
    ).toBeInTheDocument();
  });

  it("keeps the receivers and the calculation area an import brings", async () => {
    // The wizard used to normalize with a feature-only reader, which reported
    // both kinds as an unknown kind, and to load with a feature-only load,
    // which cleared the receivers the store held. "Import, then Save to project"
    // therefore wrote a model without the receivers `aconiq import` had put
    // there.
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(projectGeoJSON)] } });
    await previewChecked();
    confirmImport();

    const state = useModelStore.getState();
    expect(state.features.map((f) => f.id)).toEqual(["src-1"]);
    expect(state.receivers.map((r) => r.id)).toEqual(["rcv-1"]);
    expect(state.calcArea).not.toBeNull();
  });

  it("counts the receivers and the calculation area in the preview", async () => {
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(projectGeoJSON)] } });
    await previewChecked();

    const receivers = screen.getByText(m.label_receivers());
    expect(receivers.nextElementSibling).toHaveTextContent("1");
    expect(screen.getByText(m.label_calc_area())).toBeInTheDocument();
    // Nothing was skipped: both kinds are part of the schema the wizard reads.
    expect(screen.queryByText(/features skipped/i)).toBeNull();
  });

  it("names the feature in a preview error without linking it", async () => {
    // Nothing to link to: the features are not in the store until the reader
    // chooses Add or Replace.
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(invalidGeoJSON)] } });
    await previewChecked();

    expect(screen.getByText("broken-1")).toBeInTheDocument();
    expect(
      screen.queryByRole("link", {
        name: m.action_show_feature_on_map({ id: "broken-1" }),
      }),
    ).toBeNull();
  });

  it("links a surviving error to the feature it names", async () => {
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(invalidGeoJSON)] } });
    await previewChecked();
    confirmImport();
    await settleModelCheck();

    expect(
      screen.getByRole("link", {
        name: m.action_show_feature_on_map({ id: "broken-1" }),
      }),
    ).toHaveAttribute("href", "/model?select=broken-1");
  });

  it("does not link a finding whose feature the import skipped", async () => {
    // Add keeps what the workspace already holds, so the imported copy never
    // landed and the link would select the feature the reader already has.
    seedWorkspace({ ...existing, id: "broken-1" });
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(invalidGeoJSON)] } });
    await previewChecked();
    fireEvent.click(
      screen.getByRole("button", { name: m.action_import_add() }),
    );
    await settleModelCheck();
    // The finding is still in the workspace, but not from this import.
    expect(useSettledCheck.getState().settled?.outcome).toMatchObject({
      status: "checked",
    });

    expect(
      screen.queryByRole("link", {
        name: m.action_show_feature_on_map({ id: "broken-1" }),
      }),
    ).toBeNull();
  });

  it("holds the import until the preview's answer is in", async () => {
    let open: () => void = () => undefined;
    kernel.gate = new Promise((resolve) => {
      open = resolve;
    });
    renderImportPage();
    fireEvent.change(getFileInput(), {
      target: { files: [makeFile(invalidGeoJSON)] },
    });
    await screen.findByText("Import Preview");

    const button = () =>
      screen.getByRole("button", {
        name: m.action_import_features({ count: 1 }),
      });
    expect(button()).toBeDisabled();
    expect(screen.getByText(m.status_model_checking())).toBeInTheDocument();

    open();
    await previewChecked();
    expect(button()).toBeEnabled();
    expect(
      screen.getByText(m.msg_validation_source_type_invalid()),
    ).toBeInTheDocument();
  });

  it("does not show the findings of a file the reader has replaced", async () => {
    let open: () => void = () => undefined;
    kernel.gate = new Promise((resolve) => {
      open = resolve;
    });
    renderImportPage();
    fireEvent.change(getFileInput(), {
      target: { files: [makeFile(invalidGeoJSON)] },
    });
    await screen.findByText("Import Preview");
    fireEvent.click(screen.getByRole("button", { name: /back/i }));
    fireEvent.change(getFileInput(), {
      target: { files: [makeFile(areaOnlyGeoJSON)] },
    });
    await screen.findByText(m.label_calc_area());

    await act(async () => {
      open();
      await settleModelCheck();
    });
    expect(screen.queryByText("broken-1")).toBeNull();
  });

  it("imports without a kernel, and says that nothing was checked", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    kernel.down = true;
    renderImportPage();
    fireEvent.change(getFileInput(), {
      target: { files: [makeFile(validGeoJSON)] },
    });
    await previewChecked();
    expect(screen.getByText(m.msg_model_unchecked())).toBeInTheDocument();

    fireEvent.click(
      screen.getByRole("button", {
        name: m.action_import_features({ count: 2 }),
      }),
    );
    expect(
      await screen.findByText(m.msg_model_unchecked()),
    ).toBeInTheDocument();

    // And the check can be tried again from here.
    kernel.down = false;
    fireEvent.click(screen.getByRole("button", { name: m.action_retry() }));
    await waitFor(() => {
      expect(screen.queryByText(m.msg_model_unchecked())).toBeNull();
    });
  });

  const onlyFor = (action: string) => m.msg_import_only_for_action({ action });

  it("says before an Add that the workspace's CRS cannot hold the file", async () => {
    // An Add keeps the workspace's CRS, so metres land in a model in degrees.
    // Replace takes the file's own and has nothing to report.
    seedWorkspace();
    renderImportPage();
    fireEvent.change(getFileInput(), {
      target: { files: [makeFile(projectedGeoJSON)] },
    });
    await previewChecked();
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent(onlyFor(m.action_import_add()));
    expect(alert).toHaveTextContent("EPSG:4326");

    fireEvent.click(
      screen.getByRole("button", { name: m.action_import_add() }),
    );
    await settleModelCheck();
    // It names no feature, and is still this import's to report.
    expect(screen.getByText(/EPSG:4326/)).toBeInTheDocument();
  });

  it("says before a Replace that a file without a CRS is read in degrees", async () => {
    act(() => {
      useModelStore.getState().loadModel({
        features: [
          {
            ...existing,
            geometry: { type: "Point", coordinates: [550000, 5800000] },
          },
        ],
        receivers: [],
        calcArea: null,
        crs: "EPSG:25832",
      });
    });
    const metres = JSON.parse(projectedGeoJSON) as Record<string, unknown>;
    delete metres["crs"];
    renderImportPage();
    fireEvent.change(getFileInput(), {
      target: { files: [makeFile(JSON.stringify(metres))] },
    });
    await previewChecked();
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent(onlyFor(m.action_import_replace()));
    expect(alert).toHaveTextContent("EPSG:4326");

    replaceWorkspace();
    await settleModelCheck();
    expect(useModelStore.getState().crs).toBe("EPSG:4326");
    expect(screen.getByText(/EPSG:4326/)).toBeInTheDocument();
  });

  it("asks once where the workspace is empty", async () => {
    renderImportPage();
    kernel.asked = 0;
    fireEvent.change(getFileInput(), {
      target: { files: [makeFile(validGeoJSON)] },
    });
    await previewChecked();
    expect(kernel.asked).toBe(1);
  });

  describe("against what the workspace holds", () => {
    const ring = (size: number): [number, number][] => [
      [10, 51],
      [10 + size, 51],
      [10 + size, 51 + size],
      [10, 51 + size],
      [10, 51],
    ];
    const house = (size: number): ModelFeature => ({
      id: "house",
      kind: "building",
      heightM: 9,
      geometry: { type: "Polygon", coordinates: [ring(size)] },
    });
    const facadeReceiver = (buildingRef: string) => ({
      type: "Feature",
      properties: {
        id: "at-house",
        kind: "receiver",
        height_m: 4,
        // The first edge of the canonical ring of house(0.001).
        facade: {
          building_ref: buildingRef,
          part: 0,
          ring: 0,
          edge: 0,
          from: [10, 51.001],
          to: [10, 51],
        },
      },
      geometry: { type: "Point", coordinates: [10, 51.0005] },
    });
    /** A source of an unknown type: one error, in the file or the workspace. */
    const broken = (id: string) => ({
      type: "Feature",
      properties: { id, kind: "source", source_type: "volume" },
      geometry: { type: "Point", coordinates: [10, 51] },
    });

    async function previewInto(
      workspace: ModelFeature[],
      ...file: unknown[]
    ): Promise<void> {
      act(() => {
        useModelStore.getState().loadModel({
          features: workspace,
          receivers: [],
          calcArea: null,
        });
      });
      renderImportPage();
      fireEvent.change(getFileInput(), {
        target: {
          files: [
            makeFile(
              JSON.stringify({ type: "FeatureCollection", features: file }),
            ),
          ],
        },
      });
      await previewChecked();
    }
    const unresolved = m.msg_validation_receiver_facade_unresolved({
      buildingRef: "house",
    });
    const warningsOnly = (action: string) =>
      `${onlyFor(action)} ${m.msg_validation_warning_count({ count: 1 })}`;

    it("resolves a facade receiver's building in the workspace on Add", async () => {
      await previewInto([house(0.001)], facadeReceiver("house"));

      // Only a Replace loses the building it names.
      expect(screen.queryByText(unresolved)).toBeNull();
      expect(
        screen.queryByText(warningsOnly(m.action_import_add())),
      ).toBeNull();
      expect(
        screen.getByText(warningsOnly(m.action_import_replace())),
      ).toBeInTheDocument();
    });

    it("finds a receiver off the building the workspace keeps under its id", async () => {
      // The file's own house fits its receiver. An Add skips that house for
      // the workspace's, which has another shape.
      const own = {
        type: "Feature",
        properties: { id: "house", kind: "building", height_m: 9 },
        geometry: { type: "Polygon", coordinates: [ring(0.001)] },
      };
      await previewInto([house(0.002)], own, facadeReceiver("house"));

      expect(
        screen.getByText(warningsOnly(m.action_import_add())),
      ).toBeInTheDocument();
      expect(
        screen.queryByText(warningsOnly(m.action_import_replace())),
      ).toBeNull();
    });

    it("does not blame the import for what was wrong before it", async () => {
      const old: ModelFeature = {
        id: "old",
        kind: "source",
        properties: { source_type: "volume" },
        // Metres in a workspace in degrees: an error of the whole model.
        geometry: { type: "Point", coordinates: [550000, 5800000] },
      };
      await previewInto([old], broken("new"));

      const alerts = screen.getAllByRole("alert");
      expect(alerts).toHaveLength(1);
      expect(alerts[0]).toHaveTextContent("new");
      expect(alerts[0]).not.toHaveTextContent("old");
      expect(alerts[0]).not.toHaveTextContent("EPSG:4326");

      fireEvent.click(
        screen.getByRole("button", { name: m.action_import_add() }),
      );
      await settleModelCheck();
      expect(screen.getByRole("link", { name: /new/ })).toBeInTheDocument();
      expect(screen.queryByRole("link", { name: /old/ })).toBeNull();
      expect(screen.queryByText(/EPSG:4326/)).toBeNull();
    });

    it("lists a finding both actions leave once", async () => {
      await previewInto([house(0.001)], broken("new"));

      expect(screen.getAllByRole("alert")).toHaveLength(1);
      expect(screen.queryByText(new RegExp(onlyFor("")))).toBeNull();
    });
  });

  it("reports what is wrong with the area it landed, without a link", async () => {
    const file = JSON.parse(projectGeoJSON) as {
      features: { properties: { kind: string }; geometry: unknown }[];
    };
    for (const f of file.features) {
      if (f.properties.kind !== "calc-area") continue;
      f.geometry = {
        type: "Polygon",
        coordinates: [
          [
            [0, 0],
            [2, 0],
            [2, 2],
          ],
        ],
      };
    }
    const importIt = async () => {
      fireEvent.change(getFileInput(), {
        target: { files: [makeFile(JSON.stringify(file))] },
      });
      await previewChecked();
      confirmImport();
      await settleModelCheck();
    };
    renderImportPage();
    await importIt();

    expect(
      screen.getByText(
        m.msg_validation_geometry_coordinates_invalid({ geometry: "Polygon" }),
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("goes back to upload step from preview", async () => {
    renderImportPage();
    const input = getFileInput();
    fireEvent.change(input, { target: { files: [makeFile(validGeoJSON)] } });
    await previewChecked();
    fireEvent.click(screen.getByRole("button", { name: /back/i }));
    expect(screen.getByText("Import GeoJSON")).toBeInTheDocument();
  });

  /**
   * Radix' tabs activate on pointer-down plus focus, not on a synthetic click,
   * so the switch goes through `user-event` the way `ui/components/tabs.test`
   * does.
   */
  async function openTab(name: string): Promise<void> {
    await userEvent.setup().click(screen.getByRole("tab", { name }));
  }

  it("keeps the bounding box across a tab switch", async () => {
    // Radix unmounts the inactive panel, so a box held inside `OsmImport`
    // would be discarded the moment the reader glanced at the file tab — and
    // "Use current location" would have to be answered again. The page holds
    // it, as it did before the split.
    renderImportPage();
    await openTab(m.action_import_from_osm());
    fireEvent.change(screen.getByLabelText(m.label_south()), {
      target: { value: "52.49" },
    });

    await openTab(m.action_import_from_file());
    await openTab(m.action_import_from_osm());

    expect(screen.getByLabelText<HTMLInputElement>(m.label_south()).value).toBe(
      "52.49",
    );
  });

  it("keeps an edit made while the location request is still pending", async () => {
    // Only the geolocation button is disabled while the browser asks, so the
    // endpoint stays editable. A success callback that spread the `query` it
    // closed over would put the pre-request endpoint back and send the fetch
    // somewhere the reader did not choose.
    let succeed: ((pos: GeolocationPosition) => void) | null = null;
    // jsdom implements no Geolocation API at all, so this defines the one call
    // the panel makes rather than spying on an existing one.
    Object.defineProperty(navigator, "geolocation", {
      configurable: true,
      value: {
        getCurrentPosition: (onSuccess: (pos: GeolocationPosition) => void) => {
          succeed = onSuccess;
        },
      },
    });

    renderImportPage();
    await openTab(m.action_import_from_osm());
    fireEvent.click(
      screen.getByRole("button", { name: m.action_use_current_location() }),
    );

    fireEvent.change(
      screen.getByLabelText(m.label_overpass_endpoint_optional()),
      { target: { value: "https://overpass.example/api" } },
    );

    act(() => {
      succeed?.({
        coords: { latitude: 52.5, longitude: 13.4 },
      } as GeolocationPosition);
    });

    expect(
      screen.getByLabelText<HTMLInputElement>(
        m.label_overpass_endpoint_optional(),
      ).value,
    ).toBe("https://overpass.example/api");
    expect(screen.getByLabelText<HTMLInputElement>(m.label_south()).value).toBe(
      "52.495000",
    );
  });
  /**
   * A projected file used to land in the workspace labelled EPSG:4326, because
   * the normalizer dropped the collection's `crs` member and the page called
   * `loadModel` without one. The run path then handed metric eastings to
   * `transform` as longitudes, which refuses them — where browser mode had
   * computed them directly before.
   */
  it("keeps the CRS a replaced file declares", async () => {
    seedWorkspace();
    renderImportPage();
    fireEvent.change(getFileInput(), {
      target: { files: [makeFile(projectedGeoJSON)] },
    });
    await previewChecked();

    replaceWorkspace();

    expect(useModelStore.getState().crs).toBe("EPSG:25832");
  });

  it("keeps the CRS a file declares when it is the first thing imported", async () => {
    renderImportPage();
    fireEvent.change(getFileInput(), {
      target: { files: [makeFile(projectedGeoJSON)] },
    });
    await previewChecked();

    confirmImport();

    expect(useModelStore.getState().crs).toBe("EPSG:25832");
  });

  it("falls back to the default for a file that declares no CRS", async () => {
    renderImportPage();
    fireEvent.change(getFileInput(), {
      target: { files: [makeFile(validGeoJSON)] },
    });
    await previewChecked();

    confirmImport();

    expect(useModelStore.getState().crs).toBe("EPSG:4326");
  });

  /**
   * An Add into a workspace that already holds something keeps the workspace's
   * CRS — `planMerge`'s rule, and the only safe one: the incoming coordinates
   * are not reprojected on the way in, so adopting their CRS would relabel
   * everything already there.
   */
  it("leaves a non-empty workspace's CRS alone on Add", async () => {
    act(() => {
      useModelStore.getState().setCRS("EPSG:4326");
    });
    seedWorkspace();
    renderImportPage();
    fireEvent.change(getFileInput(), {
      target: { files: [makeFile(projectedGeoJSON)] },
    });
    await previewChecked();

    fireEvent.click(
      screen.getByRole("button", { name: m.action_import_add() }),
    );

    expect(useModelStore.getState().crs).toBe("EPSG:4326");
  });
});
