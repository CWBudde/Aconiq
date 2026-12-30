/**
 * When the workspace is checked, and which answer counts.
 *
 * The kernel is a queue of promises here, so each test decides when an answer
 * arrives. What the Go code finds is `modelcheck`'s and `modelgeojson`'s to
 * test; `use-model-validation.test.ts` asks the real one.
 */

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ValidateModelResponse } from "@/wasm/types";
import {
  checkModel,
  clearModelCheck,
  MODEL_CHECK_DEBOUNCE_MS,
  requestModelCheck,
  retryModelCheck,
  useSettledCheck,
  type CheckedModel,
} from "./model-check";
import type { GeoJSONFeatureCollection } from "./types";

interface Asked {
  model: GeoJSONFeatureCollection;
  crs: string;
  answer: (response: ValidateModelResponse) => Promise<void>;
  fail: () => Promise<void>;
}

const kernel = vi.hoisted(() => ({ asked: [] as unknown[] }));
const asked = kernel.asked as Asked[];

vi.mock("@/wasm/validation-kernel", () => ({
  validateWithKernel: (model: GeoJSONFeatureCollection, crs: string) =>
    new Promise<ValidateModelResponse>((resolve, reject) => {
      const settle = async (act: () => void) => {
        act();
        await vi.advanceTimersByTimeAsync(0);
      };
      asked.push({
        model,
        crs,
        answer: (response) =>
          settle(() => {
            resolve(response);
          }),
        fail: () =>
          settle(() => {
            reject(new Error("no kernel"));
          }),
      });
    }),
}));

function report(...codes: string[]): ValidateModelResponse {
  return {
    report: {
      valid: codes.length === 0,
      errors: codes.map((code) => ({ level: "error", code, message: code })),
      warnings: [],
      checked_at: "2026-01-01T00:00:00Z",
    },
  };
}

function model(id: string): CheckedModel {
  return {
    features: [
      {
        id,
        kind: "source",
        sourceType: "point",
        geometry: { type: "Point", coordinates: [10, 51] },
      },
    ],
    receivers: [],
    calcArea: null,
    crs: "EPSG:4326",
  };
}

const askedIds = () => asked.map((a) => a.model.features[0]?.id);

function settledCodes(): string[] | null {
  const outcome = useSettledCheck.getState().settled?.outcome;
  return outcome?.status === "checked"
    ? outcome.report.errors.map((e) => e.code)
    : null;
}

async function sitStill(): Promise<void> {
  await vi.advanceTimersByTimeAsync(MODEL_CHECK_DEBOUNCE_MS);
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.spyOn(console, "error").mockImplementation(() => undefined);
});

afterEach(async () => {
  clearModelCheck();
  // Nothing may stay in flight: the module is shared by the whole file.
  for (const a of asked) await a.answer(report());
  asked.length = 0;
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("checkModel", () => {
  it("sends what a save sends, the calculation area included, in its CRS", async () => {
    const pending = checkModel({
      ...model("s1"),
      receivers: [
        {
          id: "r1",
          heightM: 4,
          geometry: { type: "Point", coordinates: [10, 51] },
        },
      ],
      calcArea: { geometry: { type: "Polygon", coordinates: [[[0, 0]]] } },
      crs: "EPSG:25832",
    });

    expect(asked[0]?.crs).toBe("EPSG:25832");
    expect(asked[0]?.model.features.map((f) => f.properties["kind"])).toEqual([
      "source",
      "receiver",
      "calc-area",
    ]);

    await asked[0]?.answer({
      report: {
        valid: false,
        errors: [
          {
            level: "error",
            code: "geometry.point.invalid",
            feature_id: "r1",
            params: { geometry: "Point", reason: "x" },
            message: "x",
          },
          { level: "error", code: "crs.no_coordinates", message: "none" },
        ],
        warnings: [],
        checked_at: "2026-01-01T00:00:00Z",
      },
    });
    expect(await pending).toEqual({
      status: "checked",
      report: {
        valid: false,
        errors: [
          {
            level: "error",
            code: "geometry.point.invalid",
            featureId: "r1",
            params: { geometry: "Point", reason: "x" },
            message: "x",
          },
          {
            level: "error",
            code: "crs.no_coordinates",
            featureId: "",
            message: "none",
          },
        ],
        warnings: [],
        checkedAt: "2026-01-01T00:00:00Z",
      },
    });
  });

  it("tells a model the Go code cannot read from a kernel without an answer", async () => {
    const unreadable = checkModel(model("a"));
    await asked[0]?.answer({ unreadable: "feature[0]: invalid height_m" });
    expect(await unreadable).toEqual({
      status: "unreadable",
      reason: "feature[0]: invalid height_m",
    });

    const failed = checkModel(model("b"));
    await asked[1]?.fail();
    expect(await failed).toEqual({ status: "failed" });
  });
});

describe("the workspace's check", () => {
  it("starts the first one at once and shares it among its callers", () => {
    const a = model("a");
    requestModelCheck(a);
    requestModelCheck({ ...a });

    expect(askedIds()).toEqual(["a"]);
  });

  it("waits for a changed model to sit still, and checks only the newest", async () => {
    requestModelCheck(model("a"));
    await asked[0]?.answer(report());

    requestModelCheck(model("b"));
    await vi.advanceTimersByTimeAsync(MODEL_CHECK_DEBOUNCE_MS - 1);
    requestModelCheck(model("c"));
    await vi.advanceTimersByTimeAsync(MODEL_CHECK_DEBOUNCE_MS - 1);
    expect(askedIds()).toEqual(["a"]);

    await vi.advanceTimersByTimeAsync(1);
    expect(askedIds()).toEqual(["a", "c"]);
  });

  it("has one in flight, and then takes the newest that waited", async () => {
    requestModelCheck(model("a"));
    requestModelCheck(model("b"));
    await sitStill();
    requestModelCheck(model("c"));
    await sitStill();
    expect(askedIds()).toEqual(["a"]);

    await asked[0]?.answer(report("old"));
    expect(askedIds()).toEqual(["a", "c"]);
  });

  it("keeps the model an answer is about, so a late one is not the newest's", async () => {
    const a = model("a");
    const b = model("b");
    requestModelCheck(a);
    requestModelCheck(b);
    await sitStill();

    await asked[0]?.answer(report("old"));
    expect(useSettledCheck.getState().settled?.model.features).toBe(a.features);
    expect(settledCodes()).toEqual(["old"]);

    await asked[1]?.answer(report("new"));
    expect(useSettledCheck.getState().settled?.model.features).toBe(b.features);
    expect(settledCodes()).toEqual(["new"]);
  });

  it("keeps older findings when a check of a superseded model fails", async () => {
    requestModelCheck(model("a"));
    await asked[0]?.answer(report("kept"));
    requestModelCheck(model("b"));
    await sitStill();
    requestModelCheck(model("c"));

    await asked[1]?.fail();
    expect(settledCodes()).toEqual(["kept"]);

    await sitStill();
    await asked[2]?.fail();
    expect(useSettledCheck.getState().settled?.outcome).toEqual({
      status: "failed",
    });
  });

  it("does not ask again about a model an undo brought back", async () => {
    const a = model("a");
    requestModelCheck(a);
    await asked[0]?.answer(report());
    requestModelCheck(model("b"));
    requestModelCheck(a);
    await sitStill();

    expect(askedIds()).toEqual(["a"]);
  });

  it("keeps the answer about a model an undo brought back from a check in flight", async () => {
    const a = model("a");
    requestModelCheck(a);
    await asked[0]?.answer(report("a"));
    requestModelCheck(model("b"));
    await sitStill();
    requestModelCheck(a);

    await asked[1]?.answer(report("b"));
    await sitStill();
    expect(settledCodes()).toEqual(["a"]);
    expect(askedIds()).toEqual(["a", "b"]);
  });

  it("drops the answer about a workspace that was emptied meanwhile", async () => {
    requestModelCheck(model("a"));
    clearModelCheck();
    requestModelCheck(model("b"));

    await asked[0]?.answer(report("gone"));
    expect(useSettledCheck.getState().settled).toBeNull();
    expect(askedIds()).toEqual(["a", "b"]);

    await asked[1]?.answer(report("new"));
    expect(settledCodes()).toEqual(["new"]);
  });

  it("asks again on a retry, with nothing settled until the answer", async () => {
    requestModelCheck(model("a"));
    await asked[0]?.fail();

    retryModelCheck();
    expect(useSettledCheck.getState().settled).toBeNull();
    expect(askedIds()).toEqual(["a", "a"]);

    await asked[1]?.answer(report());
    expect(settledCodes()).toEqual([]);
  });

  it("asks again by itself once the model changes after a failure", async () => {
    requestModelCheck(model("a"));
    await asked[0]?.fail();
    requestModelCheck(model("b"));
    await sitStill();

    expect(askedIds()).toEqual(["a", "b"]);
  });
});
