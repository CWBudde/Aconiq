// Every Worker that computes holds the terrain: the ones a pool adds, and the
// one that replaces a cancelled kernel. A Worker without it would compute its
// receivers over flat ground, and nothing in its answer would show it.

import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { KernelCall } from "./protocol";
import type { GridComputeRequest } from "./types";

interface Reply {
  data: unknown;
}

const workers: FakeWorker[] = [];

/** Answers every call at once, and records what it was asked. */
class FakeWorker {
  readonly calls: KernelCall[] = [];
  private listener: (event: Reply) => void = () => undefined;

  constructor() {
    workers.push(this);
    queueMicrotask(() => {
      this.listener({
        data: { kind: "ready", standards: "[]", defaultConfig: "{}" },
      });
    });
  }

  addEventListener(type: string, listener: (event: Reply) => void): void {
    if (type === "message") this.listener = listener;
  }

  postMessage(call: KernelCall): void {
    this.calls.push(call);
    const value = call.method === "loadTerrain" ? "{}" : "[]";
    queueMicrotask(() => {
      this.listener({ data: { kind: "result", id: call.id, ok: true, value } });
    });
  }

  terminate(): void {
    this.listener = () => undefined;
  }

  get methods(): string[] {
    return this.calls.map((call) => call.method);
  }
}

vi.mock("./spawn-worker", () => ({
  spawnKernelWorker: () => new FakeWorker(),
}));

beforeEach(() => {
  vi.resetModules();
  workers.length = 0;
  vi.stubGlobal("Worker", FakeWorker);
  vi.spyOn(navigator, "hardwareConcurrency", "get").mockReturnValue(4);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it("reaches every Worker of a pool before its share of the run", async () => {
  const { getKernel } = await import("./kernel");
  const kernel = await getKernel();
  await kernel.loadTerrain(new Uint8Array([1, 2]), "EPSG:25832");

  const request = {
    grid: {
      origin_x: 0,
      origin_y: 0,
      resolution_m: 1,
      width: 100,
      height: 100,
      height_m: 4,
    },
    sources: [],
    barriers: [],
  } satisfies GridComputeRequest;
  // The fakes compute nothing, so putting their shares together fails.
  await kernel.rls19RoadGrid(request).catch(() => undefined);

  expect(workers).toHaveLength(3);
  for (const worker of workers) {
    expect(worker.methods).toEqual(["loadTerrain", "rls19RoadGrid"]);
    expect(worker.calls[0]).toMatchObject({ crs: "EPSG:25832" });
  }
});

it("reaches the kernel that replaces a cancelled one, until it is cleared", async () => {
  const { cancelKernel, getKernel } = await import("./kernel");
  await (await getKernel()).loadTerrain(new Uint8Array([1, 2]), "EPSG:25832");

  cancelKernel();
  const next = await getKernel();
  expect(workers[1]?.methods).toEqual(["loadTerrain"]);

  await next.clearTerrain();
  cancelKernel();
  await getKernel();
  expect(workers[2]?.methods).toEqual([]);
});
