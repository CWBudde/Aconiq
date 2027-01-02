// A kernel that could not be loaded is named as such, so that the map can say it
// in plain words. Its message, and every other failure, stay as they were. And it
// is not the answer to the next call, whatever it was loaded for.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { isKernelLoadFailure, isRunCancelled } from "@/api/backend";
import { cancelKernel, getKernel } from "./kernel";
import { WorkerLostErrorName } from "./kernel-client";
import { FakeKernelWorker } from "./kernel-worker-testing";

const transform = {
  source_crs: "EPSG:4326",
  target_crs: "EPSG:25832",
  coordinates: [9.7, 52.3],
};
const failureOf = (work: Promise<unknown>): Promise<Error> =>
  work.then(
    () => {
      throw new Error("it did not fail");
    },
    (error: unknown) => error as Error,
  );

beforeEach(() => {
  vi.stubGlobal("Worker", FakeKernelWorker);
  FakeKernelWorker.loads = true;
});
afterEach(async () => {
  // Leaves no kernel to the next test.
  await getKernel().catch(() => undefined);
  FakeKernelWorker.latest?.emit("error", {});
  vi.unstubAllGlobals();
});

it.each<[string, () => void, string]>([
  [
    "its script cannot be fetched",
    () => {
      FakeKernelWorker.loads = false;
    },
    "the Aconiq kernel worker stopped unexpectedly",
  ],
  [
    "its script cannot load the module",
    () => {
      FakeKernelWorker.loads = { kind: "fatal", error: "Failed to load x" };
    },
    "Failed to load x",
  ],
  [
    "the browser refuses a Worker",
    () => {
      vi.stubGlobal("Worker", function refusing() {
        throw new Error("refused");
      });
    },
    "refused",
  ],
])("says that it could not be loaded when %s", async (_, arrange, message) => {
  arrange();
  const error = await failureOf(getKernel());
  expect(isKernelLoadFailure(error)).toBe(true);
  expect(isRunCancelled(error)).toBe(false);
  expect(error.message).toBe(message);
});

it("does not say so of one that died later", async () => {
  const kernel = await getKernel();
  const answer = failureOf(kernel.transform(transform));
  FakeKernelWorker.latest?.emit("error", { message: "out of memory" });
  const error = await answer;
  expect(isKernelLoadFailure(error)).toBe(false);
  expect(error).toMatchObject({
    name: WorkerLostErrorName,
    message: "out of memory",
  });
});

it("does not say so of one that a cancelled run took", async () => {
  const kernel = await getKernel();
  const answer = failureOf(kernel.transform(transform));
  cancelKernel();
  const error = await answer;
  expect(isKernelLoadFailure(error)).toBe(false);
  expect(isRunCancelled(error)).toBe(true);
  expect(error.message).toBe("the Aconiq kernel run was cancelled");
});

describe("the kernel that replaces a cancelled one", () => {
  it("is tried again after it could not be loaded", async () => {
    await getKernel();
    FakeKernelWorker.loads = false;
    cancelKernel();
    expect(isKernelLoadFailure(await failureOf(getKernel()))).toBe(true);

    FakeKernelWorker.loads = true;
    await expect(getKernel()).resolves.toBeDefined();
  });

  it("is no unhandled rejection when it fails and nobody asked for it", async () => {
    const unhandled = vi.fn();
    process.on("unhandledRejection", unhandled);
    await getKernel();
    FakeKernelWorker.loads = false;
    cancelKernel();
    await new Promise((resolve) => setTimeout(resolve, 20));
    process.off("unhandledRejection", unhandled);
    expect(unhandled).not.toHaveBeenCalled();
  });

  it("stays when the one before it fails late", async () => {
    await getKernel();
    FakeKernelWorker.loads = null;
    cancelKernel();
    const late = FakeKernelWorker.latest;
    cancelKernel();
    const newer = FakeKernelWorker.latest;
    expect(newer).not.toBe(late);
    newer?.load();
    const kernel = await getKernel();

    late?.emit("error", {});
    await new Promise((resolve) => setTimeout(resolve));
    expect(await getKernel()).toBe(kernel);
    expect(FakeKernelWorker.latest).toBe(newer);
  });
});
