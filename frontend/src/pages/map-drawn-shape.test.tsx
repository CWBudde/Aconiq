// What becomes of a newly drawn shape when the map is left: the real page, shell,
// router and stores, mounted twice as in the app. Stand-ins are the canvas and
// terra-draw, which a test lets finish a shape, and the projections, which it
// holds back, answers or fails.

import { StrictMode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { MemoryRouter, Route, Routes, useNavigate } from "react-router";
import type { NavigateFunction } from "react-router";
import type { Map } from "maplibre-gl";
import { m } from "@/i18n/messages";
import { setLocale } from "@/i18n/runtime";
import { clearModelCheck } from "@/model/model-check";
import { useModelStore } from "@/model/model-store";
import type { LoadedModel } from "@/model/model-store";
import type { Geometry, ModelFeature, Position } from "@/model/types";
import { resetProjectSyncStore } from "@/model/use-project-sync";
import { grab, held, holdProjection, projected } from "@/map/reshape-testing";
import { AppShell } from "@/ui/app-shell";
import type { TransformRequest } from "@/wasm/types";
import MapPage from "./map";

const api = vi.hoisted(() => ({ server: true, refuse: false, saves: 0 }));
const terra = vi.hoisted(() => ({
  geometry: null as unknown,
  finish: null as ((id: string) => void) | null,
}));
const stubMap = vi.hoisted(
  () => ({ on: vi.fn(), off: vi.fn() }) as unknown as Map,
);

vi.mock("@/api/backend", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/api/backend")>()),
  backend: {
    get capabilities() {
      return {
        kind: api.server ? "http" : "browser",
        runsAgainstSavedModel: api.server,
        canReprojectForDisplay: true,
        projectionLimitMs: null,
      };
    },
    // Only the way into the model is held back. The way onto the map is its
    // inverse, and answered at once.
    transformCoordinates: (req: TransformRequest) =>
      req.target_crs === "EPSG:4326"
        ? Promise.resolve({
            ...req,
            applied: true,
            coordinates: req.coordinates.map((value) => value / 1000),
          })
        : holdProjection(req),
  },
}));
vi.mock("@/api/hooks", () => ({
  useProjectStatus: () => ({ data: { name: "Demo" } }),
  useSaveModel: () => ({
    mutateAsync: () => {
      api.saves += 1;
      return api.refuse
        ? Promise.reject(new Error("refused"))
        : Promise.resolve({ featureCount: 0, warnings: [], hash: null });
    },
  }),
  useIsSavingModel: () => false,
}));
vi.mock(
  "@/wasm/validation-kernel",
  () => import("@/wasm/validation-kernel-node"),
);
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

const METRIC = "EPSG:25832";
const DRAWN = "A newly drawn shape was not applied.";
const DRAGGED = "A change on the map was not applied.";

const source: ModelFeature = {
  id: "A",
  kind: "source",
  sourceType: "point",
  geometry: { type: "Point", coordinates: [500, 500] },
};
const model = (crs: string): LoadedModel => ({
  features: [source],
  receivers: [],
  calcArea: null,
  crs,
});
const POINT: Geometry = { type: "Point", coordinates: [10, 51] };
const LATER_POINT: Geometry = { type: "Point", coordinates: [11, 52] };
const RING: Position[] = [
  [10, 51],
  [11, 51],
  [11, 52],
  [10, 51],
];
const AREA: Geometry = { type: "Polygon", coordinates: [RING] };
const inMetres = (position: number[]) => position.map(projected);

const store = () => useModelStore.getState();
/** What was added to the model of {@link model}. */
const added = () => store().features.slice(1);

/** Each answer arrives on its own, and everything after it has run. */
const settle = () =>
  act(async () => {
    await new Promise((resolve) => setTimeout(resolve));
  });
const change = async (edit: () => void) => {
  act(edit);
  await settle();
};

let navigate: NavigateFunction;
function Navigator() {
  navigate = useNavigate();
  return null;
}
/** Goes to a page as the browser's buttons do, also from under a dialog. */
const go = async (to: string) => {
  await change(() => void navigate(to));
};
const goBack = async () => {
  await change(() => void navigate(-1));
  expect(screen.getByText("another page")).toBeInTheDocument();
};

/** The app, on the map with the run page before it. */
async function open(crs = METRIC) {
  store().hydrateModel(model(crs));
  render(
    <StrictMode>
      <MemoryRouter initialEntries={["/run", "/model"]} initialIndex={1}>
        <Navigator />
        <AppShell>
          <Routes>
            <Route path="/model" element={<MapPage />} />
            <Route path="*" element={<h2>another page</h2>} />
          </Routes>
        </AppShell>
      </MemoryRouter>
    </StrictMode>,
  );
  await settle();
}

const tool = (name: string) => screen.getByRole("button", { name });
async function finish(geometry = POINT, name = m.tool_draw_point()) {
  fireEvent.click(tool(name));
  terra.geometry = geometry;
  await change(() => terra.finish?.("drawn"));
}
const finishArea = () => finish(AREA, m.tool_draw_calc_area());
const answer = async () => {
  held.at(-1)?.answer();
  await settle();
};
const fail = async (reason?: string) => {
  held.at(-1)?.fail(reason);
  await settle();
};
const loseDrag = async () => {
  await change(() => {
    grab("A")([1, 1]);
  });
  await fail();
};

const details = () =>
  screen.queryByRole("dialog", { name: m.dialog_title_new_feature() });
const inDetails = (name: string) =>
  change(() => {
    fireEvent.click(
      within(details() as HTMLElement).getByRole("button", { name }),
    );
  });
const save = () => inDetails(m.action_add_feature());
const cancel = () => inDetails(m.action_cancel());

const notice = () =>
  screen.queryByRole("status", { name: m.label_draw_projection() });
const reason = (why: string) =>
  m.msg_draw_projection_failed({ crs: METRIC, reason: why });
const closeNotice = () =>
  change(() => {
    fireEvent.click(
      within(notice() as HTMLElement).getByRole("button", {
        name: m.action_close(),
      }),
    );
  });

const header = () => within(screen.getByRole("banner"));
const says = (sentence: string) => header().queryByText(sentence);
const toMap = () =>
  header().queryAllByRole("link", { name: m.action_go_to_map() });
const savedShown = () => says(m.status_saved_to_project());

/** Whether closing the tab asks first. */
const warns = () =>
  !window.dispatchEvent(new Event("beforeunload", { cancelable: true }));

beforeEach(async () => {
  held.length = 0;
  Object.assign(api, { server: true, refuse: false, saves: 0 });
  localStorage.clear();
  store().reset();
  clearModelCheck();
  resetProjectSyncStore();
  await settle();
});

describe("a shape whose projection is out when the map is left", () => {
  it("is asked for its details once it is answered on the map again", async () => {
    await open();
    await finish();
    await goBack();
    await go("/model");
    expect(details()).toBeNull();
    expect(
      screen.getByText(m.msg_draw_projecting({ crs: METRIC })),
    ).toBeVisible();
    expect(tool(m.tool_draw_point())).toHaveAttribute("aria-disabled", "true");

    await answer();
    expect(details()).toBeVisible();
    await cancel();
    expect(tool(m.tool_draw_point())).not.toHaveAttribute("aria-disabled");
  });

  it("is asked for its details on the next visit if it was answered meanwhile", async () => {
    await open();
    await finish();
    await goBack();
    await answer();
    expect(details()).toBeNull();
    await go("/model");
    expect(details()).toBeVisible();
    expect(held).toHaveLength(1);
  });
});

describe.each([
  ["in metres", METRIC, inMetres([10, 51])],
  ["in WGS 84", "EPSG:4326", [10, 51]],
])("a shape that waits for its details, in a model %s,", (_, crs, at) => {
  async function openDetails() {
    await open(crs);
    await finish();
    if (crs === METRIC) await answer();
  }

  it("is asked for them again after the browser's back button", async () => {
    await openDetails();
    expect(details()).toBeVisible();
    await goBack();
    expect(details()).toBeNull();
    await go("/model");
    expect(details()).toBeVisible();
  });

  it("is in the model once, in the model's CRS, when it is saved after that", async () => {
    await openDetails();
    await goBack();
    await go("/model");
    await save();
    expect(added()).toHaveLength(1);
    expect(added()[0]?.geometry).toEqual({ type: "Point", coordinates: at });
    expect(details()).toBeNull();

    await goBack();
    await go("/model");
    expect(details()).toBeNull();
    expect(added()).toHaveLength(1);
    act(() => {
      store().undo();
    });
    expect(store().features).toEqual([source]);
  });

  it("is dropped by a cancel, and does not come back", async () => {
    await openDetails();
    await goBack();
    await go("/model");
    await cancel();
    expect(details()).toBeNull();
    await goBack();
    await go("/model");
    expect(details()).toBeNull();
    expect(added()).toEqual([]);
  });

  it("is warned of before the tab is closed, until it is saved or cancelled", async () => {
    await open(crs);
    expect(warns()).toBe(false);
    await finish();
    expect(warns()).toBe(true);
    if (crs === METRIC) await answer();
    expect(warns()).toBe(true);
    await goBack();
    expect(warns()).toBe(true);
    await go("/model");
    await cancel();
    expect(warns()).toBe(false);

    await finish();
    if (crs === METRIC) await answer();
    await save();
    expect(added()).toHaveLength(1);
    expect(warns()).toBe(false);
  });
});

describe("a calculation area", () => {
  it("is written on whatever page its projection answers, as one undo step", async () => {
    await open();
    await finishArea();
    expect(warns()).toBe(true);
    await goBack();
    await answer();
    expect(store().calcArea?.geometry.coordinates).toEqual([
      RING.map(inMetres),
    ]);
    expect(warns()).toBe(false);

    await go("/model");
    expect(details()).toBeNull();
    act(() => {
      store().undo();
    });
    expect(store().calcArea).toBeNull();
    expect(store().canUndo).toBe(false);
  });
});

it.each([
  ["a shape", finish, () => details() !== null],
  ["a calculation area", finishArea, () => store().calcArea !== null],
])(
  "%s lands after the dialog for typed coordinates was closed meanwhile",
  async (_, drawIt, landed) => {
    await open();
    await drawIt();
    await change(() => {
      fireEvent.click(tool(m.action_enter_coordinates()));
    });
    await change(() => {
      fireEvent.click(tool(m.action_cancel()));
    });
    expect(warns()).toBe(true);
    await answer();
    expect(landed()).toBe(true);
  },
);

it("leaves no dialog for typed coordinates behind when it took its place and is dropped", async () => {
  await open();
  await finish();
  await change(() => {
    fireEvent.click(tool(m.action_enter_coordinates()));
  });
  await answer();
  expect(details()).toBeVisible();
  await change(() => {
    store().setCRS("EPSG:25833");
  });
  expect(screen.queryByRole("dialog")).toBeNull();
});

describe("the notice of a shape whose projection failed", () => {
  it("is there on the next visit, whether it failed on the map or elsewhere", async () => {
    await open();
    await finish();
    await fail("zone");
    expect(warns()).toBe(false);
    await goBack();
    await go("/model");
    expect(notice()).toHaveTextContent(reason("zone"));
    await closeNotice();

    await finish();
    await goBack();
    await fail("gone");
    expect(warns()).toBe(false);
    await go("/model");
    expect(notice()).toHaveTextContent(reason("gone"));
    await closeNotice();
    expect(notice()).toBeNull();
    await goBack();
    await go("/model");
    expect(notice()).toBeNull();
  });

  it("stays while the next shape is drawn, projected and saved", async () => {
    await open();
    await finish();
    await fail("zone");
    await finish(LATER_POINT);
    expect(notice()).toHaveTextContent(reason("zone"));
    expect(notice()).toHaveTextContent(m.msg_draw_projecting({ crs: METRIC }));
    await answer();
    await save();
    expect(notice()).toHaveTextContent(reason("zone"));
    expect(notice()).not.toHaveTextContent(
      m.msg_draw_projecting({ crs: METRIC }),
    );
    expect(added()).toHaveLength(1);
  });

  it("is one for several shapes, and names the newest reason", async () => {
    await open();
    await finish();
    await fail("first");
    await finish(LATER_POINT);
    await fail("second");
    expect(
      screen.getAllByRole("status", { name: m.label_draw_projection() }),
    ).toHaveLength(1);
    expect(notice()).toHaveTextContent(reason("second"));
    expect(notice()).not.toHaveTextContent("first");
    await closeNotice();
    expect(notice()).toBeNull();
  });
});

describe.each([
  ["in server mode", true],
  ["in browser mode", false],
])("the header of the other pages, %s,", (_, server) => {
  beforeEach(() => {
    api.server = server;
  });

  it("says that a drawn shape was lost until the map's notice is closed", async () => {
    await open();
    await finish();
    await go("/run");
    expect(says(DRAWN)).toBeNull();
    await fail();
    expect(says(DRAWN)).toBeVisible();
    expect(says(DRAGGED)).toBeNull();
    expect(toMap()).toHaveLength(1);
    expect(toMap()[0]).toHaveAttribute("href", "/model");
    await go("/settings");
    expect(says(DRAWN)).toBeVisible();

    await change(() => {
      fireEvent.click(toMap()[0] as HTMLElement);
    });
    expect(says(DRAWN)).toBeNull();
    expect(toMap()).toEqual([]);
    await closeNotice();
    await go("/run");
    expect(says(DRAWN)).toBeNull();
    expect(toMap()).toEqual([]);
  });

  it("says it beside a lost drag, with one link for both", async () => {
    await open();
    await finish();
    await fail();
    await go("/run");
    await loseDrag();
    expect(says(DRAWN)).toBeVisible();
    expect(says(DRAGGED)).toBeVisible();
    expect(toMap()).toHaveLength(1);

    await go("/model");
    await closeNotice();
    await go("/run");
    expect(says(DRAWN)).toBeNull();
    expect(says(DRAGGED)).toBeVisible();
    expect(toMap()).toHaveLength(1);
  });
});

it("is said in German, word for word", async () => {
  void setLocale("de", { reload: false });
  try {
    await open();
    await finish();
    await fail();
    await go("/run");
    expect(
      says("Eine neu gezeichnete Form wurde nicht übernommen."),
    ).toBeVisible();
    expect(header().getByRole("link", { name: "Zur Karte" })).toBeVisible();
    cleanup();
  } finally {
    void setLocale("en", { reload: false });
  }
});

describe("the save state", () => {
  it("does not say that the model is saved beside a lost shape", async () => {
    await open();
    await finish();
    await go("/run");
    expect(savedShown()).not.toBeNull();
    await fail();
    expect(savedShown()).toBeNull();
    await go("/model");
    await closeNotice();
    await go("/run");
    expect(savedShown()).not.toBeNull();
  });

  it("keeps its button and a failed save beside it", async () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    api.refuse = true;
    await open();
    await finish();
    await fail();
    await go("/run");
    await change(() => {
      store().addFeature({ ...source, id: "B" });
    });
    await change(() => {
      fireEvent.click(tool(m.action_save_to_project()));
    });
    logged.mockRestore();
    expect(api.saves).toBe(1);
    expect(says(DRAWN)).toBeVisible();
    expect(says(m.msg_save_failed())).toBeVisible();
    expect(tool(m.action_save_to_project())).toBeEnabled();
  });

  it.each([
    ["is being projected", false],
    ["waits for its details", true],
  ])("lets a save go ahead while a shape %s", async (_, answered) => {
    await open();
    await finish();
    await go("/run");
    if (answered) await answer();
    expect(savedShown()).not.toBeNull();
    await change(() => {
      store().addFeature({ ...source, id: "B" });
    });
    await change(() => {
      fireEvent.click(tool(m.action_save_to_project()));
    });
    expect(api.saves).toBe(1);
    expect(store().dirty).toBe(false);
  });
});

describe.each<[string, () => void]>([
  [
    "another model",
    () => {
      store().hydrateModel(model(METRIC));
    },
  ],
  [
    "another CRS",
    () => {
      store().setCRS("EPSG:25833");
    },
  ],
])("%s", (_, replace) => {
  it("drops a shape that is being projected", async () => {
    await open();
    await finish();
    await change(replace);
    expect(notice()).toBeNull();
    expect(warns()).toBe(false);
    expect(tool(m.tool_draw_point())).not.toHaveAttribute("aria-disabled");
    await answer();
    expect(details()).toBeNull();
    expect(added()).toEqual([]);
  });

  it.each([
    ["a shape", finish],
    ["a calculation area", finishArea],
  ])("drops %s while the map is left", async (__, drawIt) => {
    await open();
    await drawIt();
    await goBack();
    await change(replace);
    expect(warns()).toBe(false);
    await answer();
    await go("/model");
    expect(details()).toBeNull();
    expect(store().calcArea).toBeNull();
  });

  it("drops a failure that is still to come", async () => {
    await open();
    await finish();
    await goBack();
    await change(replace);
    await fail();
    expect(says(DRAWN)).toBeNull();
  });

  it("drops a shape that waits for its details", async () => {
    await open();
    await finish();
    await answer();
    expect(details()).toBeVisible();
    await change(replace);
    expect(details()).toBeNull();
    expect(warns()).toBe(false);
    await goBack();
    await go("/model");
    expect(details()).toBeNull();
  });

  it("removes the notice of a failure", async () => {
    await open();
    await finish();
    await fail();
    expect(notice()).not.toBeNull();
    await change(replace);
    expect(notice()).toBeNull();
    await goBack();
    expect(says(DRAWN)).toBeNull();
  });
});

it("is not offered in another CRS after Ctrl+Z has taken back the import that set it", async () => {
  await open();
  // Into an empty workspace, which takes over the CRS of what is merged.
  await change(() => {
    store().reset();
    store().mergeModel(model(METRIC));
  });
  await finish();
  await answer();
  expect(details()).toBeVisible();
  await change(() => {
    fireEvent.keyDown(details() as HTMLElement, { key: "z", ctrlKey: true });
  });
  expect(store().crs).toBe("EPSG:4326");
  expect(details()).toBeNull();
});
