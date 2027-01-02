// A save while a finished drag is on its way into the model: the real queue, the
// real store, the real save hook and the header over them. Held back are the
// projections and the answers to the saves, which a test gives in its own order.

import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import type { ModelSaveRequest } from "@/api/client";
import { m } from "@/i18n/messages";
import { useModelStore } from "@/model/model-store";
import type { LoadedModel } from "@/model/model-store";
import {
  useReshapeFailures,
  useReshapesOnTheirWay,
} from "@/model/reshapes-on-their-way";
import type { ModelFeature, ModelReceiver, Position } from "@/model/types";
import {
  projectSyncStore,
  resetProjectSyncStore,
  useProjectSync,
} from "@/model/use-project-sync";
import { SaveStatus } from "@/ui/save-status";
import type { TransformRequest } from "@/wasm/types";
import { storedGeometry } from "./reshape-queue";
import { grab, held, holdProjection, projected } from "./reshape-testing";

const saves = vi.hoisted(() => ({
  hold: false,
  requests: [] as unknown[],
  answers: [] as (() => void)[],
}));

vi.mock("@/api/backend", () => ({
  backend: {
    capabilities: { runsAgainstSavedModel: true, projectionLimitMs: null },
    transformCoordinates: (req: TransformRequest) => holdProjection(req),
  },
}));
vi.mock("@/api/hooks", () => ({
  useProjectStatus: () => ({ data: { name: "Demo" } }),
  useSaveModel: () => ({
    mutateAsync: (req: unknown) => {
      saves.requests.push(req);
      const saved = { featureCount: 0, warnings: [], hash: null };
      if (!saves.hold) return Promise.resolve(saved);
      return new Promise((resolve) => {
        saves.answers.push(() => {
          resolve(saved);
        });
      });
    },
  }),
  useIsSavingModel: () => false,
}));

const METRIC = "EPSG:25832";
const source = (id: string): ModelFeature => ({
  id,
  kind: "source",
  sourceType: "point",
  geometry: { type: "Point", coordinates: [500, 500] },
});
const receiver: ModelReceiver = {
  id: "R",
  heightM: 4,
  geometry: { type: "Point", coordinates: [500, 500] },
};
/** The model the project holds, in metres. */
const model = (): LoadedModel => ({
  features: [source("A"), source("B")],
  receivers: [receiver],
  calcArea: null,
  crs: METRIC,
});
const store = () => useModelStore.getState();

/** Each answer arrives on its own, and everything after it has run. */
const settle = () =>
  act(async () => {
    await new Promise((resolve) => setTimeout(resolve));
  });
const answer = async (i: number) => {
  held[i]?.answer();
  await settle();
};
const fail = async (i: number) => {
  held[i]?.fail();
  await settle();
};
const change = async (edit: () => void) => {
  act(edit);
  await settle();
};
const drag = (to: (at: Position) => void, at: Position) =>
  change(() => {
    to(at);
  });

const ctrlS = async () => {
  fireEvent.keyDown(window, { key: "s", ctrlKey: true });
  await settle();
};
const button = () => screen.queryByRole("button");
/** Ctrl+S, which waits for what is on its way. */
const ctrlSWaits = async () => {
  await ctrlS();
  expect(button()).toHaveTextContent(m.status_saving());
  expect(saves.requests).toEqual([]);
};
const savedShown = () => screen.queryByText(m.status_saved_to_project());

const SAVED: Position = [500, 500];
const at = ([x, y]: Position): Position => [projected(x), projected(y)];
/** Where the `i`th save had each point. */
function sent(i: number): Record<string, unknown> {
  const { model: body } = saves.requests[i] as ModelSaveRequest;
  return Object.fromEntries<unknown>(
    body.features.map((f) => [String(f.id), f.geometry.coordinates]),
  );
}

beforeEach(async () => {
  held.length = 0;
  saves.hold = false;
  saves.requests = [];
  saves.answers = [];
  localStorage.clear();
  store().reset();
  store().hydrateModel(model());
  useReshapeFailures.setState({ failures: [] });
  resetProjectSyncStore();
  render(<SaveStatus />);
  await settle();
});

describe("the header", () => {
  it("does not say that the model is saved while a drag is on its way", async () => {
    expect(savedShown()).not.toBeNull();
    await drag(grab("A"), [1, 1]);
    expect(store().dirty).toBe(false);
    expect(savedShown()).toBeNull();
    expect(button()).toHaveTextContent(m.action_save_to_project());

    await answer(0);
    expect(savedShown()).toBeNull();
  });

  it.each<[string, () => Promise<void>]>([
    [
      "is taken back",
      () =>
        change(() => {
          store().undo();
        }),
    ],
    ["fails", () => fail(0)],
  ])("says so again when the drag %s", async (_, end) => {
    await drag(grab("A"), [1, 1]);
    await end();
    expect(savedShown()).not.toBeNull();
  });
});

it("a drag is on its way until the model holds it", async () => {
  const landed: unknown[] = [];
  const stop = useReshapesOnTheirWay.subscribe(({ any }) => {
    if (!any) landed.push(store().features[0]?.geometry.coordinates);
  });
  await drag(grab("A"), [1, 1]);
  await answer(0);
  stop();
  expect(landed).toEqual([at([1, 1])]);
});

it("a drag that could not be written holds nothing up", async () => {
  await drag(grab("A"), [1, 1]);
  const rejected = vi.fn();
  process.once("unhandledRejection", rejected);
  const stop = useModelStore.subscribe(() => {
    throw new Error("a listener of the store failed");
  });
  held[0]?.answer();
  await new Promise((resolve) => setTimeout(resolve, 20));
  stop();
  expect(rejected).toHaveBeenCalled();
  expect(useReshapesOnTheirWay.getState().any).toBe(false);
});

it("one that could not be written does not strand those answered before it", async () => {
  await drag(grab("A"), [1, 1]);
  await drag(grab("B"), [2, 2]);
  await drag(grab("R"), [3, 3]);
  await answer(1);
  await answer(2);
  const rejected = vi.fn();
  process.once("unhandledRejection", rejected);
  const stop = useModelStore.subscribe(() => {
    stop();
    throw new Error("a listener of the store failed");
  });
  held[0]?.answer();
  await new Promise((resolve) => setTimeout(resolve, 20));
  expect(rejected).toHaveBeenCalled();
  expect(useReshapesOnTheirWay.getState().any).toBe(false);
  expect(storedGeometry("B", false)?.coordinates).toEqual(at([2, 2]));
  expect(storedGeometry("R", true)?.coordinates).toEqual(at([3, 3]));
});

describe("a save while a drag is on its way", () => {
  it.each<[string, () => Promise<void>]>([
    ["Ctrl+S", ctrlS],
    [
      "the button",
      async () => {
        fireEvent.click(button() as HTMLElement);
        await settle();
      },
    ],
  ])("by %s sends the new shape, once it has landed", async (_, save) => {
    await drag(grab("A"), [1, 1]);
    await drag(grab("R"), [2, 2]);
    await save();
    expect(button()).toHaveTextContent(m.status_saving());
    expect(button()).toBeDisabled();
    // A second one is the first one.
    await ctrlS();

    await answer(1);
    expect(saves.requests).toEqual([]);
    expect(button()).toHaveTextContent(m.status_saving());

    await answer(0);
    expect(saves.requests).toHaveLength(1);
    expect(sent(0)).toEqual({ A: at([1, 1]), B: SAVED, R: at([2, 2]) });
    expect(store().dirty).toBe(false);
    expect(savedShown()).not.toBeNull();
  });

  it("is one save for every surface", async () => {
    let other: (() => Promise<void>) | undefined;
    render(
      <Probe
        onSave={(save) => {
          other = save;
        }}
      />,
    );
    await drag(grab("A"), [1, 1]);
    await ctrlS();
    await act(async () => {
      await other?.();
    });
    await answer(0);
    expect(saves.requests).toHaveLength(1);
  });

  it("waits for a drag that ends during the wait, too", async () => {
    const a = grab("A");
    await drag(a, [1, 1]);
    await ctrlS();
    await drag(a, [3, 3]);
    await answer(0);
    expect(saves.requests).toEqual([]);
    await answer(1);
    expect(saves.requests).toHaveLength(1);
    expect(sent(0)["A"]).toEqual(at([3, 3]));
  });

  it("leaves a drag that ends during the request unsaved", async () => {
    saves.hold = true;
    await drag(grab("A"), [1, 1]);
    await ctrlS();
    await answer(0);
    expect(saves.requests).toHaveLength(1);

    await drag(grab("B"), [2, 2]);
    saves.answers[0]?.();
    await settle();
    expect(savedShown()).toBeNull();
    expect(button()).toHaveTextContent(m.action_save_to_project());

    await answer(1);
    expect(store().dirty).toBe(true);
    await ctrlS();
    expect(saves.requests).toHaveLength(2);
    expect(sent(1)).toEqual({ A: at([1, 1]), B: at([2, 2]), R: SAVED });
  });
});

describe("a drag lost during the wait", () => {
  const lost = () => useReshapeFailures.getState().failures.map(({ id }) => id);

  it.each([
    { failing: 0, id: "A", first: true },
    { failing: 0, id: "A", first: false },
    { failing: 1, id: "B", first: true },
    { failing: 1, id: "B", first: false },
  ])(
    "saves nothing when drag $failing of two fails (answered first: $first)",
    async ({ failing, id, first }) => {
      const landing = 1 - failing;
      const earlier = new Error("an earlier save");
      projectSyncStore.setState({ error: earlier });
      await drag(grab("A"), [1, 1]);
      await drag(grab("B"), [2, 2]);
      await ctrlSWaits();

      if (!first) await answer(landing);
      await fail(failing);
      // At once, whatever is still on its way.
      expect(projectSyncStore.getState().inFlight).toBe(false);
      if (first) await answer(landing);
      expect(lost()).toEqual([id]);
      expect(saves.requests).toEqual([]);
      expect(projectSyncStore.getState().error).toBe(earlier);

      // The next one goes without it.
      await ctrlS();
      expect(saves.requests).toHaveLength(1);
      expect(sent(0)).toEqual({
        A: id === "A" ? SAVED : at([1, 1]),
        B: id === "B" ? SAVED : at([2, 2]),
        R: SAVED,
      });
    },
  );

  it("is no failed save", async () => {
    await drag(grab("A"), [1, 1]);
    await ctrlSWaits();
    await fail(0);
    expect(projectSyncStore.getState().error).toBeNull();
    expect(savedShown()).not.toBeNull();
  });

  it("does not hold up the next save, which is asked for later", async () => {
    await drag(grab("A"), [1, 1]);
    await fail(0);
    await drag(grab("B"), [2, 2]);
    await ctrlS();
    await answer(1);
    expect(saves.requests).toHaveLength(1);
    expect(sent(0)).toEqual({ A: SAVED, B: at([2, 2]), R: SAVED });
  });

  it("is none when a later drag that contains it lands", async () => {
    const a = grab("A");
    await drag(a, [1, 1]);
    await drag(a, [3, 3]);
    await ctrlSWaits();
    await fail(0);
    await answer(1);
    expect(lost()).toEqual([]);
    expect(saves.requests).toHaveLength(1);
    expect(sent(0)["A"]).toEqual(at([3, 3]));
  });
});

describe("a drag taken back during the wait", () => {
  it("sends nothing when nothing is left to save, and frees the save", async () => {
    await drag(grab("A"), [1, 1]);
    await ctrlSWaits();
    await change(() => {
      store().undo();
    });
    expect(saves.requests).toEqual([]);
    expect(projectSyncStore.getState().inFlight).toBe(false);
    expect(savedShown()).not.toBeNull();

    // The answer that never came did not hold the next one.
    await drag(grab("B"), [2, 2]);
    await ctrlS();
    await answer(1);
    expect(sent(0)).toEqual({ A: SAVED, B: at([2, 2]), R: SAVED });
  });

  it.each<[string, () => void, string[]]>([
    [
      "an undo",
      () => {
        store().undo();
      },
      ["A", "B", "C", "R"],
    ],
    [
      "a redo",
      () => {
        store().redo();
      },
      ["A", "B", "C", "D", "E", "R"],
    ],
  ])("by %s sends the model as it is then", async (_, move, ids) => {
    for (const id of ["C", "D", "E"]) store().addFeature(source(id));
    store().undo();
    await drag(grab("A"), [1, 1]);
    await ctrlSWaits();
    await change(move);
    expect(saves.requests).toHaveLength(1);
    expect(Object.keys(sent(0)).sort()).toEqual(ids);
    expect(sent(0)["A"]).toEqual(SAVED);
  });
});

describe("another model put in place during the wait", () => {
  it.each<[string, () => void]>([
    [
      "an import or a restored draft",
      () => {
        store().loadModel(model());
      },
    ],
    [
      "the project's own",
      () => {
        store().hydrateModel(model());
        // Edited at once: it is the other model that must not be saved.
        store().addFeature(source("C"));
      },
    ],
    [
      // The drag may still land in it: the store's geometry is the same object.
      "one that shares its features with the old one",
      () => {
        const { features, receivers, calcArea, crs } = store();
        store().loadModel({ features, receivers, calcArea, crs });
      },
    ],
    [
      "the same in another CRS",
      () => {
        store().addFeature(source("C"));
        store().setCRS("EPSG:25833");
      },
    ],
    [
      "the same in another CRS and back",
      () => {
        store().addFeature(source("C"));
        store().setCRS("EPSG:25833");
        store().setCRS(METRIC);
      },
    ],
  ])("is not saved: %s", async (_, replace) => {
    await drag(grab("A"), [1, 1]);
    await ctrlSWaits();
    await change(replace);
    await answer(0);
    expect(saves.requests).toEqual([]);
    expect(store().dirty).toBe(true);
    expect(button()).toHaveTextContent(m.action_save_to_project());
    expect(projectSyncStore.getState().error).toBeNull();

    await ctrlS();
    expect(saves.requests).toHaveLength(1);
  });
});

it("sends what was added to the model during the wait, as after any other edit", async () => {
  await drag(grab("A"), [1, 1]);
  await ctrlSWaits();
  await change(() => {
    store().mergeModel({ ...model(), features: [source("C")] });
  });
  await answer(0);
  expect(saves.requests).toHaveLength(1);
  expect(sent(0)).toEqual({ A: at([1, 1]), B: SAVED, C: SAVED, R: SAVED });
});

/** A second surface over the same model, as the run dialog is. */
function Probe({ onSave }: { onSave: (save: () => Promise<void>) => void }) {
  onSave(useProjectSync().save);
  return null;
}
