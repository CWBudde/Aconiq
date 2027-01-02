// What the pages say when the compute kernel cannot be loaded, and that the next
// try asks for another one: the real hooks and backends, over a Worker that does
// not load. The dialogs of the map and the import page have a test beside each.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, Route, Routes, useNavigate } from "react-router";
import type { NavigateFunction } from "react-router";
import { browserBackend } from "@/api/browser-backend";
import { httpBackend } from "@/api/http-backend";
import { m } from "@/i18n/messages";
import { setLocale } from "@/i18n/runtime";
import { CRSNotice } from "@/map/crs-notice";
import { useDisplayModel } from "@/map/display-model";
import { clearModelCheck } from "@/model/model-check";
import { useModelStore } from "@/model/model-store";
import { cancelKernel, getKernel } from "@/wasm/kernel";
import { FakeKernelWorker } from "@/wasm/kernel-worker-testing";
import ProjectPage from "./project";
import RunPage from "./run";

const api = vi.hoisted(() => ({ server: false }));
vi.mock("@/api/backend", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/api/backend")>()),
  get backend() {
    return api.server ? httpBackend : browserBackend;
  },
}));
vi.mock("@/wasm/validation-kernel", () => ({
  validateWithKernel: () =>
    Promise.resolve({
      report: { valid: true, errors: [], warnings: [], checked_at: "" },
    }),
  rls19SourceExtentWithKernel: () => Promise.resolve({ extent: null }),
}));

const SENTENCE = {
  en: "The calculation kernel could not be loaded. Try again, or reload the page.",
  de: "Der Rechenkern konnte nicht geladen werden. Versuchen Sie es noch einmal, oder laden Sie die Seite neu.",
};
const DEVELOPERS = "Failed to load x. Run `just wasm-build` to generate it.";
const METRIC = "EPSG:25832";
const RLS19 = {
  id: "rls19-road",
  description: "RLS-19",
  evidence_tier: "normative",
  default_version: "2019",
  versions: [
    {
      name: "2019",
      default_profile: "default",
      profiles: [
        {
          name: "default",
          supported_source_types: ["point"],
          supported_indicators: ["LrDay"],
          parameters: [],
        },
      ],
    },
  ],
};

let navigate: NavigateFunction;
function Navigator() {
  navigate = useNavigate();
  return null;
}
/** The map's notice, over the model as the map gets it. */
const Notice = () => <CRSNotice model={useDisplayModel()} />;

const go = (to: string) => {
  act(() => void navigate(to));
};
function open(path: string) {
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <MemoryRouter initialEntries={[path]}>
        <Navigator />
        <Routes>
          <Route path="/" element={<ProjectPage />} />
          <Route path="/model" element={<Notice />} />
          <Route path="/run" element={<RunPage />} />
          <Route path="*" element={null} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
const openDialog = () => {
  fireEvent.click(screen.getByRole("button", { name: m.action_new_run() }));
};
const dialog = () => within(screen.getByRole("dialog"));
const startButton = () =>
  dialog().getByRole("button", { name: m.action_start_run() });

const breakKernel = () => {
  FakeKernelWorker.loads = { kind: "fatal", error: DEVELOPERS };
};
const repairKernel = () => {
  FakeKernelWorker.loads = {
    kind: "ready",
    standards: JSON.stringify([RLS19]),
    defaultConfig: "{}",
  };
};
/** Nothing of what is for developers is on the page. */
const expectSentence = async (sentence: string) => {
  expect(await screen.findByText(sentence, { exact: false })).toBeVisible();
  expect(document.body).not.toHaveTextContent("wasm-build");
};

beforeEach(() => {
  api.server = false;
  vi.stubGlobal("Worker", FakeKernelWorker);
  breakKernel();
  clearModelCheck();
  useModelStore.getState().reset();
  useModelStore.getState().hydrateModel({
    features: [
      {
        id: "A",
        kind: "source",
        sourceType: "point",
        geometry: { type: "Point", coordinates: [500, 500] },
      },
    ],
    receivers: [],
    calcArea: null,
    crs: METRIC,
  });
});
afterEach(async () => {
  cleanup();
  void setLocale("en", { reload: false });
  // Leaves no kernel to the next test.
  repairKernel();
  cancelKernel();
  await getKernel();
  FakeKernelWorker.latest?.emit("error", {});
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe.each(["en", "de"] as const)("in %s", (locale) => {
  beforeEach(() => void setLocale(locale, { reload: false }));

  it("the project page says it, and asks again on the next visit", async () => {
    open("/");
    await expectSentence(SENTENCE[locale]);
    repairKernel();
    go("/settings");
    go("/");
    expect(await screen.findByText("wasm-browser")).toBeVisible();
    expect(screen.queryByText(SENTENCE[locale])).toBeNull();
  });

  it("the map says it, and asks again on the next visit", async () => {
    open("/model");
    await expectSentence(
      m.msg_map_crs_failed({ crs: METRIC, reason: SENTENCE[locale] }),
    );
    repairKernel();
    go("/settings");
    go("/model");
    await waitFor(() => {
      expect(FakeKernelWorker.asked).toEqual(["transform"]);
    });
  });

  it("the run dialog says it for the standards, and asks again when it is opened again", async () => {
    open("/run");
    openDialog();
    await expectSentence(SENTENCE[locale]);
    expect(dialog().queryByText(m.msg_api_error_standards())).toBeNull();
    repairKernel();
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    openDialog();
    expect(
      await dialog().findByRole("button", { name: m.action_start_run() }),
    ).toBeVisible();
  });

  it("the run dialog says it for a run, and Start asks again", async () => {
    repairKernel();
    open("/run");
    openDialog();
    await waitFor(() => {
      expect(startButton()).toBeEnabled();
    });
    FakeKernelWorker.latest?.emit("error", {});
    breakKernel();
    fireEvent.click(startButton());
    await expectSentence(SENTENCE[locale]);

    repairKernel();
    const broken = FakeKernelWorker.latest;
    fireEvent.click(startButton());
    await waitFor(() => {
      expect(screen.queryByText(SENTENCE[locale])).toBeNull();
    });
    expect(FakeKernelWorker.latest).not.toBe(broken);
  });

  it("any other failure in browser mode keeps its text", async () => {
    const other = new Error("something else");
    repairKernel();
    vi.spyOn(browserBackend, "getHealth").mockRejectedValue(other);
    vi.spyOn(browserBackend, "transformCoordinates").mockRejectedValue(other);
    vi.spyOn(browserBackend, "startRun").mockRejectedValue(other);
    open("/");
    expect(await screen.findByText("something else")).toBeVisible();
    go("/model");
    expect(
      await screen.findByText(
        m.msg_map_crs_failed({ crs: METRIC, reason: "something else" }),
      ),
    ).toBeVisible();
    go("/run");
    openDialog();
    await waitFor(() => {
      expect(startButton()).toBeEnabled();
    });
    fireEvent.click(startButton());
    expect(await dialog().findByText("something else")).toBeVisible();
    cleanup();

    vi.spyOn(browserBackend, "getStandards").mockRejectedValue(other);
    open("/run");
    openDialog();
    expect(
      await dialog().findByText(m.msg_api_error_standards()),
    ).toBeVisible();
  });

  it("server mode asks after the API server, and keeps its text", async () => {
    api.server = true;
    vi.stubGlobal("fetch", () =>
      Promise.reject(new TypeError("Failed to fetch")),
    );
    open("/");
    expect((await screen.findAllByText("Failed to fetch"))[0]).toBeVisible();
    go("/run");
    openDialog();
    expect(
      await dialog().findByText(
        {
          en: "Could not load standards. Is the API server running?",
          de: "Die Normen konnten nicht geladen werden. Läuft der API-Server?",
        }[locale],
      ),
    ).toBeVisible();
  });
});
