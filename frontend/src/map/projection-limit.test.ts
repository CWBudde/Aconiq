// How long a projection of a drag or a drawn shape is waited for: the real
// stores, queue and backends, and a `fetch` that a test holds back. What the
// pages then show is `pages/map-projection-limit.test.tsx`'s.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ServerTimeout, isServerUnreachable } from "@/api/api-error";
import { browserBackend } from "@/api/browser-backend";
import { httpBackend } from "@/api/http-backend";
import { useDrawnShape } from "@/model/drawn-shape";
import { useModelStore } from "@/model/model-store";
import type { LoadedModel } from "@/model/model-store";
import {
  useReshapeFailures,
  useReshapesOnTheirWay,
} from "@/model/reshapes-on-their-way";
import type { ModelFeature, Position } from "@/model/types";
import { cancelKernel, getKernel } from "@/wasm/kernel";
import { FakeKernelWorker } from "@/wasm/kernel-worker-testing";
import { acceptDrawn } from "./drawn-shape";
import { holdFetch, type HeldRequest } from "./held-fetch-testing";
import { storedGeometry } from "./reshape-queue";
import { drawPoint, grab, projected } from "./reshape-testing";

const api = vi.hoisted(() => ({ server: true }));
vi.mock("@/api/backend", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/api/backend")>()),
  get backend() {
    return api.server ? httpBackend : browserBackend;
  },
}));

const LIMIT = 30_000;
const METRIC = "EPSG:25832";
const SAVED: Position = [500, 500];
const source = (id: string): ModelFeature => ({
  id,
  kind: "source",
  sourceType: "point",
  geometry: { type: "Point", coordinates: SAVED },
});
const model = (): LoadedModel => ({
  features: [source("A"), source("B")],
  receivers: [
    { id: "R", heightM: 4, geometry: { type: "Point", coordinates: SAVED } },
  ],
  calcArea: null,
  crs: METRIC,
});
const RING: Position[] = [
  [10, 51],
  [11, 51],
  [11, 52],
  [10, 51],
];
const drawArea = () => {
  acceptDrawn("calc-area", {
    type: "Feature",
    properties: {},
    geometry: { type: "Polygon", coordinates: [RING] },
  });
};

const store = () => useModelStore.getState();
const placeOf = (id: string) => storedGeometry(id, id === "R")?.coordinates;
const at = (place: Position) => place.map(projected);
const waiting = () => useReshapesOnTheirWay.getState().any;
const failures = () => useReshapeFailures.getState().failures;
const lost = () => failures().map(({ id }) => id);
const drawn = () => useDrawnShape.getState();
const pass = (ms: number) => vi.advanceTimersByTimeAsync(ms);

let asked: HeldRequest[];
const answer = async (i: number) => {
  asked[i]?.answer();
  await pass(0);
};
/** A drag of a feature that no later one holds. */
const drag = async (id: string, to: Position) => {
  grab(id)(to);
  await pass(0);
};

beforeEach(async () => {
  vi.useFakeTimers();
  api.server = true;
  asked = [];
  vi.stubGlobal(
    "fetch",
    holdFetch((request) => asked.push(request)),
  );
  store().reset();
  store().hydrateModel(model());
  useReshapeFailures.setState({ failures: [] });
  await pass(0);
  // So that every timer there is belongs to a projection.
  expect(vi.getTimerCount()).toBe(0);
});
afterEach(() => {
  store().reset();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("a drag the server never answers", () => {
  it("is on its way until the limit, and is lost at it", async () => {
    await drag("A", [1, 1]);
    await pass(LIMIT - 1);
    expect(waiting()).toBe(true);
    expect(lost()).toEqual([]);

    await pass(1);
    expect(waiting()).toBe(false);
    expect(lost()).toEqual(["A"]);
    expect(placeOf("A")).toEqual(SAVED);
    expect(failures()[0]?.error).toBeInstanceOf(ServerTimeout);
    expect(isServerUnreachable(failures()[0]?.error)).toBe(false);
    expect(useReshapesOnTheirWay.getState().losses).toBeGreaterThan(0);
  });

  it("lets the drags behind it land, in their order", async () => {
    await drag("A", [1, 1]);
    await drag("B", [2, 2]);
    await drag("R", [3, 3]);
    await answer(2);
    await answer(1);
    expect(placeOf("B")).toEqual(SAVED);

    await pass(LIMIT);
    expect(lost()).toEqual(["A"]);
    expect(placeOf("B")).toEqual(at([2, 2]));
    expect(placeOf("R")).toEqual(at([3, 3]));
    expect(waiting()).toBe(false);
    store().undo();
    expect(placeOf("R")).toEqual(SAVED);
    expect(placeOf("B")).toEqual(at([2, 2]));
  });

  it("has a limit of its own, from when it ended", async () => {
    await drag("A", [1, 1]);
    await pass(10_000);
    await drag("B", [2, 2]);
    await pass(LIMIT - 10_000);
    expect(lost()).toEqual(["A"]);
    expect(waiting()).toBe(true);
    await pass(10_000 - 1);
    expect(lost()).toEqual(["A"]);
    await pass(1);
    expect(lost()).toEqual(["B", "A"]);
    expect(waiting()).toBe(false);
  });

  it("is not lost when a later one of its feature, which holds it, lands", async () => {
    const to = grab("A");
    to([1, 1]);
    await pass(10_000);
    to([3, 3]);
    await pass(LIMIT - 10_000);
    expect(lost()).toEqual([]);
    expect(waiting()).toBe(true);
    await answer(1);
    expect(placeOf("A")).toEqual(at([3, 3]));
    expect(lost()).toEqual([]);
    expect(waiting()).toBe(false);
  });

  it("is one loss with a later one of its feature that is not answered either", async () => {
    const to = grab("A");
    to([1, 1]);
    await pass(10_000);
    to([3, 3]);
    await pass(LIMIT);
    expect(lost()).toEqual(["A"]);
    expect(placeOf("A")).toEqual(SAVED);
  });

  it("is lost too when only the head of the answer came", async () => {
    await drag("A", [1, 1]);
    asked[0]?.stall();
    await pass(LIMIT - 1);
    expect(waiting()).toBe(true);
    await pass(1);
    expect(failures()[0]?.error).toBeInstanceOf(ServerTimeout);
  });

  it("is lost for the same reason when that was the head of a refusal", async () => {
    await drag("A", [1, 1]);
    asked[0]?.stall(500);
    await pass(LIMIT);
    expect(failures()[0]?.error).toBeInstanceOf(ServerTimeout);
  });
});

describe("a drawn shape the server never answers", () => {
  it.each([
    ["a shape", drawPoint],
    ["a calculation area", drawArea],
  ])(
    "is on its way until the limit, and is lost at it: %s",
    async (_, draw) => {
      draw();
      await pass(LIMIT - 1);
      expect(drawn()).toEqual({ shape: { geometry: null }, failure: null });
      await pass(1);
      expect(drawn().shape).toBeNull();
      expect(drawn().failure).toBeInstanceOf(ServerTimeout);
      expect(isServerUnreachable(drawn().failure)).toBe(false);
      expect(store().calcArea).toBeNull();
    },
  );

  it("is lost too when only the head of the answer came", async () => {
    drawPoint();
    await pass(0);
    asked[0]?.stall();
    await pass(LIMIT);
    expect(drawn().failure).toBeInstanceOf(ServerTimeout);
  });
});

/** What may come of a request that was given up. */
const LATE: [string, (request: HeldRequest | undefined) => void][] = [
  ["the answer", (request) => request?.answer()],
  ["a failure", (request) => request?.fail()],
];

describe.each(LATE)("%s after the limit", (_, comes) => {
  const late = async () => {
    comes(asked[0]);
    await pass(0);
  };

  it("changes nothing for a drag", async () => {
    await drag("A", [1, 1]);
    await pass(LIMIT);
    const before = failures();
    await late();
    expect(placeOf("A")).toEqual(SAVED);
    expect(failures()).toBe(before);
    expect(store().canUndo).toBe(false);
  });

  it("changes nothing once another drag has taken its place", async () => {
    await drag("A", [1, 1]);
    await pass(LIMIT);
    await drag("A", [2, 2]);
    await late();
    expect(waiting()).toBe(true);
    expect(placeOf("A")).toEqual(SAVED);
    await answer(1);
    expect(placeOf("A")).toEqual(at([2, 2]));
    await late();
    expect(placeOf("A")).toEqual(at([2, 2]));
    expect(lost()).toEqual([]);
  });

  it.each([
    ["a shape", drawPoint],
    ["a calculation area", drawArea],
  ])("changes nothing for %s", async (__, draw) => {
    draw();
    await pass(LIMIT);
    const before = drawn();
    await late();
    expect(drawn()).toBe(before);
    expect(store().calcArea).toBeNull();
  });

  it("changes nothing once another shape has taken its place", async () => {
    drawPoint();
    await pass(LIMIT);
    const { failure } = drawn();
    drawPoint();
    await late();
    expect(drawn()).toEqual({ shape: { geometry: null }, failure });
    await answer(1);
    const landed = drawn();
    expect(landed.shape?.geometry?.coordinates).toEqual(at([10, 51]));
    await late();
    expect(drawn()).toBe(landed);
  });
});

it("gives the request up at the limit, and no other", async () => {
  await drag("A", [1, 1]);
  await pass(10_000);
  await drag("B", [2, 2]);
  await pass(LIMIT - 10_000);
  expect(asked.map(({ signal }) => signal?.aborted)).toEqual([true, false]);
});

it("lays no limit on any other request", async () => {
  let settled = false;
  const settle = () => {
    settled = true;
  };
  const ask = { source_crs: METRIC, target_crs: "auto", coordinates: [1, 1] };
  void httpBackend.transformCoordinates(ask).then(settle, settle);
  void httpBackend.getHealth().then(settle, settle);
  await pass(10 * LIMIT);
  expect(settled).toBe(false);
  expect(vi.getTimerCount()).toBe(0);
});

describe("no timer is left", () => {
  it.each([
    ["an answer", () => asked[0]?.answer()],
    ["a failure", () => asked[0]?.fail()],
    [
      "a change of model",
      () => {
        store().loadModel(model());
      },
    ],
    [
      "a change of CRS",
      () => {
        store().setCRS("EPSG:25833");
      },
    ],
  ])("after %s", async (_, end) => {
    for (const begin of [
      () => {
        grab("A")([1, 1]);
      },
      drawPoint,
      drawArea,
    ]) {
      asked = [];
      store().hydrateModel(model());
      begin();
      await pass(0);
      expect(vi.getTimerCount()).toBe(1);
      end();
      await pass(0);
      expect(vi.getTimerCount()).toBe(0);
    }
  });

  it.each([
    [
      "is taken back",
      () => {
        store().undo();
      },
    ],
    [
      "loses its feature",
      () => {
        store().removeFeature("A");
      },
    ],
    [
      "loses the shape it was made over",
      () => {
        store().updateFeatureGeometry("A", {
          type: "Point",
          coordinates: [7, 7],
        });
      },
    ],
  ])("after a drag that %s, and its request is given up", async (_, drop) => {
    await drag("A", [1, 1]);
    drop();
    await pass(0);
    expect(vi.getTimerCount()).toBe(0);
    expect(asked[0]?.signal?.aborted).toBe(true);
    await pass(LIMIT);
    expect(lost()).toEqual([]);
  });
});

describe("in browser mode", () => {
  beforeEach(() => {
    api.server = false;
    vi.stubGlobal("Worker", FakeKernelWorker);
    FakeKernelWorker.loads = true;
  });
  afterEach(async () => {
    // Leaves no kernel to the next test.
    cancelKernel();
    await getKernel();
    FakeKernelWorker.latest?.emit("error", {});
  });

  it("there is no limit, because the kernel may be computing a run", async () => {
    await drag("A", [1, 1]);
    drawPoint();
    await pass(0);
    expect(FakeKernelWorker.asked).toEqual(["transform", "transform"]);
    expect(vi.getTimerCount()).toBe(0);
    await pass(20 * LIMIT);
    expect(waiting()).toBe(true);
    expect(lost()).toEqual([]);
    expect(drawn()).toEqual({ shape: { geometry: null }, failure: null });
  });
});
