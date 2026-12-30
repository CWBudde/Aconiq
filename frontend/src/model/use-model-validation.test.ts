/**
 * What the workspace's findings read as, from the real Go validator: the
 * module on disk stands in for the Worker, and everything between it and the
 * hook is the app's own.
 */

import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { getNodeKernel } from "@/wasm/kernel-node";
import { clearModelCheck } from "./model-check";
import { settleModelCheckWith } from "./model-check-testing";
import { useModelStore } from "./model-store";
import type { ModelFeature, ModelReceiver } from "./types";
import { useModelValidation } from "./use-model-validation";

vi.mock(
  "@/wasm/validation-kernel",
  () => import("@/wasm/validation-kernel-node"),
);

const source: ModelFeature = {
  id: "src-1",
  kind: "source",
  sourceType: "line",
  geometry: {
    type: "LineString",
    coordinates: [
      [10, 51],
      [10.01, 51],
    ],
  },
};

const badReceiver: ModelReceiver = {
  id: "rcv-1",
  heightM: -1,
  geometry: { type: "Point", coordinates: [10, 51] },
};

beforeAll(async () => {
  await getNodeKernel();
});

beforeEach(() => {
  useModelStore.getState().reset();
  clearModelCheck();
});

function load(features: ModelFeature[], receivers: ModelReceiver[] = []): void {
  act(() => {
    useModelStore.getState().loadModel({ features, receivers, calcArea: null });
  });
}

describe("useModelValidation", () => {
  it("reports an empty model as empty, not as one error", () => {
    const { result } = renderHook(() => useModelValidation());

    expect(result.current).toMatchObject({
      state: "empty",
      errorCount: 0,
      report: null,
    });
  });

  it("is checking, and never valid, until the answer is in", async () => {
    load([source]);
    const { result } = renderHook(() => useModelValidation());

    expect(result.current.state).toBe("checking");
    expect(result.current.report).toBeNull();
    await waitFor(() => {
      expect(result.current.state).toBe("valid");
    });
  });

  it("sees a defect that only a receiver carries", async () => {
    load([source], [badReceiver]);
    const { result } = renderHook(() => useModelValidation());

    await waitFor(() => {
      expect(result.current.state).toBe("issues");
    });
    expect(result.current.report?.errors).toMatchObject([
      { code: "receiver.height.invalid", featureId: "rcv-1" },
    ]);
  });

  it("keeps the findings from before an edit, as being checked", async () => {
    load([{ ...source, properties: { surface_type: "asphalt" } }]);
    const { result } = renderHook(() => useModelValidation());
    await waitFor(() => {
      expect(result.current.state).toBe("issues");
    });
    const before = result.current.report;

    act(() => {
      useModelStore.getState().updateFeature(source);
    });
    expect(result.current.state).toBe("checking");
    expect(result.current.report).toBe(before);
    expect(result.current.errorCount).toBe(1);

    await waitFor(() => {
      expect(result.current.state).toBe("valid");
    });
    expect(result.current.errorCount).toBe(0);
  });

  it("checks the coordinates against the store's CRS", async () => {
    load([source]);
    act(() => {
      useModelStore.getState().setCRS("EPSG:25832");
    });
    const { result } = renderHook(() => useModelValidation());

    await waitFor(() => {
      expect(result.current.state).toBe("issues");
    });
    expect(result.current.report?.warnings.map((w) => w.code)).toEqual([
      "crs.possible_mismatch",
    ]);
  });

  it("does not call a model valid that could not be checked", () => {
    load([source]);
    const { result } = renderHook(() => useModelValidation());

    settleModelCheckWith({ status: "failed" });
    expect(result.current).toMatchObject({
      state: "unchecked",
      report: null,
      unreadable: null,
    });

    settleModelCheckWith({ status: "unreadable", reason: "feature[0]: …" });
    expect(result.current).toMatchObject({
      state: "unchecked",
      report: null,
      unreadable: "feature[0]: …",
    });
  });

  it("hands every caller the same report", async () => {
    load([source], [badReceiver]);
    const first = renderHook(() => useModelValidation());
    const second = renderHook(() => useModelValidation());

    await waitFor(() => {
      expect(first.result.current.state).toBe("issues");
    });
    expect(second.result.current.report).toBe(first.result.current.report);
  });
});
