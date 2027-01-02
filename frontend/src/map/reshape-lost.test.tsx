// What the header says of a drag the model did not take, on the pages without
// the map: the real queue, store, save hook and shell. Held back are the
// projections, which a test answers or fails.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import { m } from "@/i18n/messages";
import { setLocale } from "@/i18n/runtime";
import { useModelStore } from "@/model/model-store";
import type { LoadedModel } from "@/model/model-store";
import type { ModelFeature } from "@/model/types";
import { resetProjectSyncStore } from "@/model/use-project-sync";
import { AppShell } from "@/ui/app-shell";
import type { TransformRequest } from "@/wasm/types";
import { ReshapeFailureNotice } from "./reshape-failure-notice";
import { grab, held, holdProjection } from "./reshape-testing";

const api = vi.hoisted(() => ({
  server: true,
  refuse: false,
  saves: 0,
}));

vi.mock("@/api/backend", () => ({
  backend: {
    get capabilities() {
      return {
        kind: api.server ? "http" : "browser",
        runsAgainstSavedModel: api.server,
        projectionLimitMs: null,
      };
    },
    transformCoordinates: (req: TransformRequest) => holdProjection(req),
  },
  isRunCancelled: () => false,
  isKernelLoadFailure: () => false,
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
vi.mock("@/ui/theme-toggle", () => ({ ThemeToggle: () => null }));
vi.mock("@/ui/language-toggle", () => ({ LanguageToggle: () => null }));

const LOST = "A change on the map was not applied.";

const source = (id: string): ModelFeature => ({
  id,
  kind: "source",
  sourceType: "point",
  geometry: { type: "Point", coordinates: [500, 500] },
});
const model = (): LoadedModel => ({
  features: [source("A"), source("B")],
  receivers: [],
  calcArea: null,
  crs: "EPSG:25832",
});
const store = () => useModelStore.getState();

/** Each answer arrives on its own, and everything after it has run. */
const settle = () =>
  act(async () => {
    await new Promise((resolve) => setTimeout(resolve));
  });
const change = async (edit: () => void) => {
  act(edit);
  await settle();
};
const loseDrag = async (id: string) => {
  await change(() => {
    grab(id)([1, 1]);
  });
  held.at(-1)?.fail();
  await settle();
};
const ctrlS = async () => {
  fireEvent.keyDown(window, { key: "s", ctrlKey: true });
  await settle();
};

const header = () => within(screen.getByRole("banner"));
const sentence = () => header().queryByText(LOST);
const toMap = () =>
  header().queryByRole("link", { name: m.action_go_to_map() });
const savedShown = () => header().queryByText(m.status_saved_to_project());
const saveButton = () =>
  header().queryByRole("button", { name: m.action_save_to_project() });
/** Follows a link of the rail. */
const go = (name: string) => {
  fireEvent.click(
    within(screen.getByRole("navigation")).getByRole("link", { name }),
  );
};

function open(path: string) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <AppShell>
        <Routes>
          <Route path="/model" element={<ReshapeFailureNotice />} />
          <Route path="*" element={null} />
        </Routes>
      </AppShell>
    </MemoryRouter>,
  );
}

beforeEach(async () => {
  held.length = 0;
  Object.assign(api, { server: true, refuse: false, saves: 0 });
  localStorage.clear();
  store().reset();
  store().hydrateModel(model());
  resetProjectSyncStore();
  await settle();
});

describe.each([
  ["in server mode", true],
  ["in browser mode", false],
])("the header %s", (_, server) => {
  beforeEach(() => {
    api.server = server;
  });

  it.each(["/", "/import", "/run", "/results/r1", "/export", "/settings"])(
    "says on %s that a drag was lost, and leads to the map",
    async (path) => {
      open(path);
      await settle();
      expect(sentence()).toBeNull();
      expect(toMap()).toBeNull();

      await loseDrag("A");
      expect(sentence()).toBeVisible();
      expect(toMap()).toHaveAttribute("href", "/model");
    },
  );

  it("leaves it to the map's own notice on the map page", async () => {
    open("/model");
    await loseDrag("A");
    expect(screen.getByText(/to source A was not applied/i)).toBeVisible();
    expect(sentence()).toBeNull();
    expect(toMap()).toBeNull();
  });
});

it("says it in German, word for word", async () => {
  void setLocale("de", { reload: false });
  try {
    open("/run");
    await loseDrag("A");
    expect(
      header().getByText("Eine Änderung auf der Karte wurde nicht übernommen."),
    ).toBeVisible();
    expect(header().getByRole("link", { name: "Zur Karte" })).toBeVisible();
    cleanup();
  } finally {
    void setLocale("en", { reload: false });
  }
});

it("is one sentence for two lost drags", async () => {
  open("/run");
  await loseDrag("A");
  await loseDrag("B");
  expect(header().getAllByText(LOST)).toHaveLength(1);
});

describe("beside the save state", () => {
  it("does not say that the model is saved", async () => {
    open("/run");
    await settle();
    expect(savedShown()).not.toBeNull();
    await loseDrag("A");
    expect(savedShown()).toBeNull();

    // The map has its own notice, and the header its save state there.
    go(m.nav_model());
    expect(savedShown()).not.toBeNull();
  });

  it("does not say so either when the drag is lost after Ctrl+S", async () => {
    open("/run");
    await change(() => {
      grab("A")([1, 1]);
    });
    await ctrlS();
    expect(header().getByText(m.status_saving())).toBeVisible();
    held[0]?.fail();
    await settle();
    expect(api.saves).toBe(0);
    expect(savedShown()).toBeNull();
    expect(sentence()).toBeVisible();
  });

  it("keeps the save button, and says it still after the save", async () => {
    open("/run");
    await loseDrag("A");
    await change(() => {
      store().addFeature(source("C"));
    });
    expect(sentence()).toBeVisible();
    expect(saveButton()).toBeEnabled();

    fireEvent.click(saveButton() as HTMLElement);
    await settle();
    expect(api.saves).toBe(1);
    expect(store().dirty).toBe(false);
    expect(saveButton()).toBeNull();
    expect(savedShown()).toBeNull();
    expect(sentence()).toBeVisible();
  });

  it("keeps a failed save and its retry", async () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    api.refuse = true;
    open("/run");
    await loseDrag("A");
    await change(() => {
      store().addFeature(source("C"));
    });
    await ctrlS();
    expect(header().getByText(m.msg_save_failed())).toBeVisible();
    expect(sentence()).toBeVisible();
    await ctrlS();
    logged.mockRestore();
    expect(api.saves).toBe(2);
  });
});

describe("goes without a click, and the saved state returns,", () => {
  it.each<[string, () => void]>([
    [
      "when the shape is changed",
      () => {
        store().updateFeatureGeometry("A", {
          type: "Point",
          coordinates: [7, 7],
        });
        store().markClean();
      },
    ],
    [
      "when the feature is deleted",
      () => {
        store().removeFeature("A");
        store().markClean();
      },
    ],
    [
      "when another model takes the place of this one",
      () => {
        store().hydrateModel(model());
      },
    ],
    [
      "when another CRS does",
      () => {
        store().setCRS("EPSG:25833");
        store().markClean();
      },
    ],
  ])("%s", async (_, end) => {
    open("/run");
    await loseDrag("A");
    expect(sentence()).not.toBeNull();
    await change(end);
    expect(sentence()).toBeNull();
    expect(toMap()).toBeNull();
    expect(savedShown()).not.toBeNull();
  });

  it("when the notice on the map is closed, and not before", async () => {
    open("/run");
    await loseDrag("A");
    fireEvent.click(toMap() as HTMLElement);
    expect(sentence()).toBeNull();
    go(m.nav_run());
    expect(sentence()).not.toBeNull();

    go(m.nav_model());
    fireEvent.click(screen.getByRole("button", { name: m.action_close() }));
    go(m.nav_run());
    expect(sentence()).toBeNull();
  });

  it("but only with the last of them", async () => {
    open("/run");
    await loseDrag("A");
    await loseDrag("B");
    await change(() => {
      store().removeFeature("A");
    });
    expect(sentence()).not.toBeNull();
    await change(() => {
      store().removeFeature("B");
    });
    expect(sentence()).toBeNull();
  });
});

describe("the announcement", () => {
  let observer: MutationObserver | undefined;
  afterEach(() => observer?.disconnect());

  it("is made by a region that was there before, and not again on the next page", async () => {
    open("/run");
    const regions = header().getAllByRole("status");
    await loseDrag("A");
    const region = regions.find((status) => status.textContent === LOST);
    expect(region).toBeDefined();

    const changes: MutationRecord[] = [];
    observer = new MutationObserver((records) => changes.push(...records));
    observer.observe(region as HTMLElement, {
      childList: true,
      characterData: true,
      subtree: true,
    });
    go(m.nav_results());
    await settle();
    expect(header().getByRole("heading")).toHaveTextContent(m.nav_results());
    expect(sentence()).toBeVisible();
    expect(region).toBeInTheDocument();
    expect(changes).toEqual([]);
  });
});
