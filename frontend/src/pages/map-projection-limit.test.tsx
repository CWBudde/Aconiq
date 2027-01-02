// What the pages show of a drag and a drawn shape that the server never answers:
// the real pages, shell, hooks, stores and HTTP backend. Stand-ins are the
// canvas and terra-draw, which a test lets finish a shape, and the server, which
// holds back every projection into the model. When such a one is given up is
// `map/projection-limit.test.ts`'s.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, Route, Routes, useNavigate } from "react-router";
import type { NavigateFunction } from "react-router";
import type { Map } from "maplibre-gl";
import { m } from "@/i18n/messages";
import { setLocale } from "@/i18n/runtime";
import { holdFetch, type HeldRequest } from "@/map/held-fetch-testing";
import { grab } from "@/map/reshape-testing";
import { clearModelCheck } from "@/model/model-check";
import { useModelStore } from "@/model/model-store";
import { resetProjectSyncStore } from "@/model/use-project-sync";
import { AppShell } from "@/ui/app-shell";
import type { TransformRequest } from "@/wasm/types";
import MapPage from "./map";
import RunPage from "./run";

const terra = vi.hoisted(() => ({
  geometry: null as unknown,
  finish: null as ((id: string) => void) | null,
}));
const stubMap = vi.hoisted(
  () => ({ on: vi.fn(), off: vi.fn() }) as unknown as Map,
);

vi.mock("@/wasm/validation-kernel", () => ({
  validateWithKernel: () =>
    Promise.resolve({
      report: { valid: true, errors: [], warnings: [], checked_at: "" },
    }),
  rls19SourceExtentWithKernel: () => Promise.resolve({ extent: null }),
}));
vi.mock("@/map/map-view", async () => {
  const { MapContext } = await import("@/map/use-map");
  return {
    MapView: ({ children }: { children?: React.ReactNode }) => (
      <MapContext value={stubMap}>{children}</MapContext>
    ),
  };
});
vi.mock("@/map/model-layers", () => ({ ModelLayers: () => null }));
vi.mock("@/map/result-layers", () => ({ ResultLayers: () => null }));
vi.mock("@/map/layer-control", () => ({ LayerControl: () => null }));
vi.mock("@/map/coordinate-display", () => ({ CoordinateDisplay: () => null }));
vi.mock("@/map/feature-focus", () => ({ FeatureFocus: () => null }));
vi.mock("@/ui/theme-toggle", () => ({ ThemeToggle: () => null }));
vi.mock("@/ui/language-toggle", () => ({ LanguageToggle: () => null }));
vi.mock("terra-draw-maplibre-gl-adapter", () => ({
  TerraDrawMapLibreGLAdapter: vi.fn(),
}));
vi.mock("terra-draw", () => {
  const mode = vi.fn();
  return {
    TerraDraw: class {
      start = vi.fn();
      stop = vi.fn();
      setMode = vi.fn();
      removeFeatures = vi.fn();
      getSnapshot = () => [
        {
          id: "drawn",
          type: "Feature",
          properties: {},
          geometry: terra.geometry,
        },
      ];
      on = (event: string, handler: (id: string) => void) => {
        if (event === "finish") terra.finish = handler;
      };
    },
    TerraDrawPointMode: mode,
    TerraDrawLineStringMode: mode,
    TerraDrawPolygonMode: mode,
    TerraDrawSelectMode: mode,
    TerraDrawRenderMode: mode,
  };
});

const LIMIT = 30_000;
const METRIC = "EPSG:25832";
const SENTENCE = {
  en: "The server did not answer in time.",
  de: "Der Server hat nicht rechtzeitig geantwortet.",
};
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
const ANSWERS: Record<string, unknown> = {
  "GET /project/status": {
    name: "Demo",
    crs: METRIC,
    scenario_count: 1,
    run_count: 0,
  },
  "GET /runs": [],
  "GET /standards": [RLS19],
  "POST /sources/review": {
    excluded_ids: [],
    left_out_ids: [],
    proposed_count: 0,
    left_out_proposed_count: 0,
    rejected_count: 0,
    metadata: {},
  },
  "POST /model": { feature_count: 1, warnings: [], hash: "h" },
  "POST /runs/estimate": { available: false, standard_id: "", reason: "" },
};

/** The projections into the model, which are never answered by themselves. */
let asked: HeldRequest[];
let calls: string[];
const hold = holdFetch((request) => asked.push(request));
function serve(url: string, init: RequestInit = {}): Promise<Response> {
  const call = `${init.method ?? "GET"} ${url.replace(/^.*\/api\/v1/, "")}`;
  calls.push(call);
  if (call === "GET /events") return new Promise(() => undefined);
  if (call !== "POST /transform") {
    return Promise.resolve(Response.json(ANSWERS[call] ?? {}));
  }
  const req = JSON.parse(init.body as string) as TransformRequest;
  if (req.target_crs === METRIC && req.source_crs !== METRIC) {
    return hold(url, init);
  }
  // Onto the map, and into the CRS of a run.
  const scale = req.target_crs === "auto" ? 1 : 1000;
  return Promise.resolve(
    Response.json({
      source_crs: req.source_crs,
      target_crs: req.target_crs === "auto" ? METRIC : req.target_crs,
      applied: true,
      coordinates: req.coordinates.map((value) => value / scale),
    }),
  );
}

const store = () => useModelStore.getState();
const pass = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
/** Long enough for every debounce, and nothing beside the limit. */
const SETTLED = 2000;

let navigate: NavigateFunction;
function Navigator() {
  navigate = useNavigate();
  return null;
}
const go = async (to: string) => {
  act(() => void navigate(to));
  await pass(0);
};
async function open(path: string) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[path]}>
        <Navigator />
        <AppShell>
          <Routes>
            <Route path="/model" element={<MapPage />} />
            <Route path="/run" element={<RunPage />} />
            <Route path="*" element={null} />
          </Routes>
        </AppShell>
      </MemoryRouter>
    </QueryClientProvider>,
  );
  await pass(SETTLED);
}

const button = (name: string) => screen.getByRole("button", { name });
const drag = async () => {
  act(() => {
    grab("A")([1, 1]);
  });
  await pass(0);
};
const draw = async () => {
  fireEvent.click(button(m.tool_draw_point()));
  terra.geometry = { type: "Point", coordinates: [10, 51] };
  act(() => terra.finish?.("drawn"));
  await pass(0);
};
const header = () => within(screen.getByRole("banner"));
const paused = () =>
  button(m.tool_draw_point()).getAttribute("aria-disabled") === "true";

beforeEach(async () => {
  vi.useFakeTimers();
  asked = [];
  calls = [];
  vi.stubGlobal("fetch", serve);
  localStorage.clear();
  clearModelCheck();
  resetProjectSyncStore();
  store().reset();
  store().hydrateModel({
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
  await pass(0);
});
afterEach(() => {
  cleanup();
  store().reset();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  void setLocale("en", { reload: false });
});

describe.each(["en", "de"] as const)("the map, in %s,", (locale) => {
  beforeEach(() => void setLocale(locale, { reload: false }));

  it("says at the limit why a drag was lost", async () => {
    await open("/model");
    await drag();
    await pass(LIMIT - 1);
    expect(screen.queryByText(SENTENCE[locale], { exact: false })).toBeNull();
    await pass(1);
    expect(
      screen.getByText(
        locale === "en"
          ? `The change to Source A was not applied: ${SENTENCE.en}`
          : `Die Änderung an Schallquelle A wurde nicht übernommen: ${SENTENCE.de}`,
      ),
    ).toBeVisible();
  });

  it("says at the limit why a drawn shape was lost, and frees the draw tools", async () => {
    await open("/model");
    await draw();
    await pass(LIMIT - 1);
    expect(paused()).toBe(true);
    await pass(1);
    expect(paused()).toBe(false);
    expect(
      screen.getByText(
        locale === "en"
          ? `The drawn shape could not be projected into ${METRIC} and was discarded: ${SENTENCE.en}`
          : `Die gezeichnete Geometrie konnte nicht nach ${METRIC} umgerechnet werden und wurde verworfen: ${SENTENCE.de}`,
      ),
    ).toBeVisible();
  });
});

it("frees the draw tools also after the map was left and opened again", async () => {
  await open("/model");
  await draw();
  await go("/run");
  await pass(LIMIT - 1000);
  await go("/model");
  expect(paused()).toBe(true);
  await pass(1000);
  expect(paused()).toBe(false);
  await draw();
  expect(asked).toHaveLength(2);
});

it("the header of another page says that both were lost", async () => {
  await open("/model");
  await drag();
  await draw();
  await go("/run");
  await pass(LIMIT - 1);
  expect(header().queryByText(m.msg_reshape_lost())).toBeNull();
  expect(header().queryByText(m.msg_drawn_shape_lost())).toBeNull();
  await pass(1);
  expect(header().getByText(m.msg_reshape_lost())).toBeVisible();
  expect(header().getByText(m.msg_drawn_shape_lost())).toBeVisible();
});

describe("a save that waits for a drag", () => {
  const ctrlS = async () => {
    fireEvent.keyDown(window, { key: "s", ctrlKey: true });
    await pass(0);
  };
  const saves = () => calls.filter((call) => call === "POST /model").length;

  it("ends at the limit, and the next one is sent", async () => {
    await open("/run");
    act(() => {
      store().addFeature({
        id: "B",
        kind: "source",
        sourceType: "point",
        geometry: { type: "Point", coordinates: [600, 600] },
      });
    });
    await drag();
    await ctrlS();
    await pass(LIMIT - 1);
    expect(header().getByText(m.status_saving())).toBeVisible();
    expect(saves()).toBe(0);
    await pass(1);
    expect(header().queryByText(m.status_saving())).toBeNull();
    expect(saves()).toBe(0);

    await ctrlS();
    expect(saves()).toBe(1);
    expect(store().dirty).toBe(false);
  });

  it("is sent at once when a later drag holds the lost one", async () => {
    await open("/run");
    const to = grab("A");
    act(() => {
      to([1, 1]);
    });
    await pass(1000);
    act(() => {
      to([3, 3]);
    });
    await ctrlS();
    asked[1]?.answer();
    await pass(LIMIT - 1001);
    expect(saves()).toBe(0);
    await pass(1);
    expect(saves()).toBe(1);
    expect(store().features[0]?.geometry.coordinates).toEqual([3000, 3000]);
  });
});

it("the run dialog lets a run start at the limit, and says that a drag was lost", async () => {
  await open("/run");
  await drag();
  fireEvent.click(button(m.action_new_run()));
  await pass(LIMIT - 1);
  const dialog = within(screen.getByRole("dialog"));
  const start = () =>
    dialog.getByRole("button", { name: m.action_start_run() });
  expect(dialog.getByText(m.status_reshape_on_its_way())).toBeVisible();
  expect(start()).toBeDisabled();
  await pass(1);
  expect(dialog.queryByText(m.status_reshape_on_its_way())).toBeNull();
  expect(dialog.getByText(m.msg_reshape_lost())).toBeVisible();
  expect(start()).toBeEnabled();
});
