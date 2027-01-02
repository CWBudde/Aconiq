// Every Worker that computes holds the terrain: the ones a pool adds, and the
// one that replaces a cancelled kernel, at the second try too. A Worker without it would compute its
// receivers over flat ground, and nothing in its answer would show it.

import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { KernelCall } from "./protocol";
import type { GridComputeRequest } from "./types";

interface Reply {
  data: unknown;
}

const workers: FakeWorker[] = [];
/** What the next Workers fail at. */
let failing: "start" | "loadTerrain" | null = null;

/** Answers every call at once, and records what it was asked. */
class FakeWorker {
  readonly calls: KernelCall[] = [];
  terminated = false;
  private listener: (event: Reply) => void = () => undefined;

  constructor() {
    workers.push(this);
    const data =
      failing === "start"
        ? { kind: "fatal", error: "no module" }
        : { kind: "ready", standards: "[]", defaultConfig: "{}" };
    queueMicrotask(() => {
      this.listener({ data });
    });
  }

  addEventListener(type: string, listener: (event: Reply) => void): void {
    if (type === "message") this.listener = listener;
  }

  postMessage(call: KernelCall): void {
    this.calls.push(call);
    const answer =
      call.method === failing
        ? { ok: false, error: "no room" }
        : { ok: true, value: call.method === "loadTerrain" ? "{}" : "[]" };
    queueMicrotask(() => {
      this.listener({ data: { kind: "result", id: call.id, ...answer } });
    });
  }

  terminate(): void {
    this.terminated = true;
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
  failing = null;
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

it("reaches the one that is tried after the replacement could not be loaded", async () => {
  const { cancelKernel, getKernel } = await import("./kernel");
  await (await getKernel()).loadTerrain(new Uint8Array([1, 2]), "EPSG:25832");

  failing = "start";
  cancelKernel();
  await expect(getKernel()).rejects.toThrow("no module");

  failing = null;
  await getKernel();
  expect(workers).toHaveLength(3);
  expect(workers[2]?.methods).toEqual(["loadTerrain"]);
  expect(workers[2]?.calls[0]).toMatchObject({ crs: "EPSG:25832" });
});

it("leaves no Worker running that did not take it", async () => {
  const { cancelKernel, getKernel } = await import("./kernel");
  await (await getKernel()).loadTerrain(new Uint8Array([1, 2]), "EPSG:25832");

  failing = "loadTerrain";
  cancelKernel();
  await expect(getKernel()).rejects.toThrow("no room");
  expect(workers[1]?.terminated).toBe(true);

  failing = null;
  await getKernel();
  expect(workers[2]?.methods).toEqual(["loadTerrain"]);
  expect(workers[2]?.terminated).toBe(false);
});
