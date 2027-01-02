// The validation Worker's lifetime: one for the tab, apart from the compute
// kernel's, and replaced after it died.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { KernelCall, WorkerMessage } from "./protocol";

type Listener = (event: { data?: WorkerMessage; message?: string }) => void;

class FakeWorker {
  readonly sent: KernelCall[] = [];
  readonly transferred: Transferable[][] = [];
  terminated = false;
  private readonly listeners = new Map<string, Listener[]>();

  postMessage(call: KernelCall, transfer: Transferable[]): void {
    this.sent.push(call);
    this.transferred.push(transfer);
  }
  addEventListener(type: string, listener: Listener): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }
  terminate(): void {
    this.terminated = true;
  }
  emit(data: WorkerMessage): void {
    for (const l of this.listeners.get("message") ?? []) l({ data });
  }
  die(): void {
    for (const l of this.listeners.get("error") ?? []) l({ message: "died" });
  }
  ready(): void {
    this.emit({ kind: "ready", standards: "[]", defaultConfig: "{}" });
  }
  reply(value: unknown): void {
    const id = this.sent.at(-1)?.id ?? -1;
    this.emit({ kind: "result", id, ok: true, value: JSON.stringify(value) });
  }
}

const spawned = vi.hoisted(() => ({
  validation: [] as unknown[],
  compute: [] as unknown[],
}));
const validationWorkers = spawned.validation as FakeWorker[];
const computeWorkers = spawned.compute as FakeWorker[];

vi.mock("./spawn-worker", () => {
  const into = (list: unknown[]) => () => {
    const worker = new FakeWorker();
    list.push(worker);
    return worker;
  };
  return {
    spawnValidationWorker: into(spawned.validation),
    spawnKernelWorker: into(spawned.compute),
  };
});

const model = { type: "FeatureCollection" as const, features: [] };
const answer = { unreadable: "x" };

beforeEach(() => {
  vi.resetModules();
  vi.stubGlobal("Worker", FakeWorker);
  validationWorkers.length = 0;
  computeWorkers.length = 0;
});

afterEach(() => {
  vi.unstubAllGlobals();
});

const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

describe("validateWithKernel", () => {
  it("asks one Worker of its own, with the CRS beside the model", async () => {
    const { validateWithKernel } = await import("./validation-kernel");

    for (let call = 0; call < 2; call += 1) {
      const pending = validateWithKernel(model, "EPSG:25832");
      if (call === 0) validationWorkers[0]?.ready();
      await flush();
      validationWorkers[0]?.reply(answer);
      expect(await pending).toEqual(answer);
    }

    expect(validationWorkers).toHaveLength(1);
    expect(computeWorkers).toHaveLength(0);
    expect(validationWorkers[0]?.sent[0]).toMatchObject({
      method: "validateModel",
      crs: "EPSG:25832",
      json: JSON.stringify(model),
    });
  });

  it("asks the same Worker which CRS a terrain names, and gives it the bytes", async () => {
    const { terrainCRSWithKernel, validateWithKernel } =
      await import("./validation-kernel");
    const checked = validateWithKernel(model, "EPSG:25832");
    validationWorkers[0]?.ready();
    await flush();
    validationWorkers[0]?.reply(answer);
    await checked;

    const data = new Uint8Array([1, 2, 3]);
    const pending = terrainCRSWithKernel(data);
    await flush();
    const crs = { named: "EPSG:3044", choices: ["EPSG:25832"] };
    validationWorkers[0]?.reply(crs);
    expect(await pending).toEqual(crs);

    // Not the compute kernel, which answers nothing while a run computes.
    expect(validationWorkers).toHaveLength(1);
    expect(computeWorkers).toHaveLength(0);
    expect(validationWorkers[0]?.sent[1]).toMatchObject({
      method: "terrainCRS",
      payload: data.buffer,
    });
    expect(validationWorkers[0]?.transferred[1]).toEqual([data.buffer]);
  });

  it("asks the same Worker for the extent of a previewed grid", async () => {
    const { rls19SourceExtentWithKernel } = await import("./validation-kernel");
    const req = { crs: "EPSG:25832", model };
    const pending = rls19SourceExtentWithKernel(req);
    validationWorkers[0]?.ready();
    await flush();
    const extent = { min_x: 0, min_y: -1.75, max_x: 100, max_y: -1.75 };
    validationWorkers[0]?.reply({ extent });
    expect(await pending).toEqual({ extent });

    expect(computeWorkers).toHaveLength(0);
    expect(validationWorkers[0]?.sent[0]).toMatchObject({
      method: "rls19SourceExtent",
      json: JSON.stringify(req),
    });
  });

  it("goes on when a run is cancelled", async () => {
    const { validateWithKernel } = await import("./validation-kernel");
    const { cancelKernel, getKernel } = await import("./kernel");
    const run = getKernel();
    computeWorkers[0]?.ready();
    await run;
    const pending = validateWithKernel(model, "EPSG:4326");
    validationWorkers[0]?.ready();
    await flush();

    cancelKernel();

    expect(computeWorkers[0]?.terminated).toBe(true);
    expect(validationWorkers[0]?.terminated).toBe(false);
    validationWorkers[0]?.reply(answer);
    expect(await pending).toEqual(answer);
  });

  it("starts another Worker after one that did not load", async () => {
    const { validateWithKernel } = await import("./validation-kernel");
    const failed = validateWithKernel(model, "EPSG:4326");
    validationWorkers[0]?.emit({ kind: "fatal", error: "404" });
    await expect(failed).rejects.toThrow("404");

    const retried = validateWithKernel(model, "EPSG:4326");
    expect(validationWorkers).toHaveLength(2);
    validationWorkers[1]?.ready();
    await flush();
    validationWorkers[1]?.reply(answer);
    expect(await retried).toEqual(answer);
  });

  it("asks another Worker when the one an earlier question started does not load", async () => {
    // The run dialog's preview asks first, and then the user retries the check.
    const { rls19SourceExtentWithKernel, validateWithKernel } =
      await import("./validation-kernel");
    const preview = rls19SourceExtentWithKernel({ crs: "EPSG:25832", model });
    const retried = validateWithKernel(model, "EPSG:4326");
    expect(validationWorkers).toHaveLength(1);
    validationWorkers[0]?.emit({ kind: "fatal", error: "404" });
    await expect(preview).rejects.toThrow("404");

    await flush();
    expect(validationWorkers).toHaveLength(2);
    validationWorkers[1]?.ready();
    await flush();
    validationWorkers[1]?.reply(answer);
    expect(await retried).toEqual(answer);
  });

  it("gives up when one that was started after the question does not load either", async () => {
    const { validateWithKernel } = await import("./validation-kernel");
    const checks = [1, 2, 3].map(() => validateWithKernel(model, "EPSG:4326"));
    const settled = Promise.allSettled(checks);
    for (let i = 0; i < 2; i += 1) {
      expect(validationWorkers).toHaveLength(i + 1);
      validationWorkers[i]?.emit({ kind: "fatal", error: "404" });
      await flush();
    }
    expect((await settled).map(({ status }) => status)).toEqual([
      "rejected",
      "rejected",
      "rejected",
    ]);
    expect(validationWorkers).toHaveLength(2);
  });

  it("starts another Worker after one that died", async () => {
    const { validateWithKernel } = await import("./validation-kernel");
    const failed = validateWithKernel(model, "EPSG:4326");
    validationWorkers[0]?.ready();
    await flush();
    validationWorkers[0]?.die();
    await expect(failed).rejects.toThrow("died");
    await flush();
    expect(validationWorkers[0]?.terminated).toBe(true);

    void validateWithKernel(model, "EPSG:4326").catch(() => undefined);
    expect(validationWorkers).toHaveLength(2);
  });

  it("starts another Worker after one that died between checks", async () => {
    const { validateWithKernel } = await import("./validation-kernel");
    const first = validateWithKernel(model, "EPSG:4326");
    validationWorkers[0]?.ready();
    await flush();
    validationWorkers[0]?.reply(answer);
    await first;
    validationWorkers[0]?.die();

    const next = validateWithKernel(model, "EPSG:4326");
    expect(validationWorkers).toHaveLength(2);
    // And the dead one takes nothing with it when it is heard of again.
    validationWorkers[0]?.die();
    validationWorkers[1]?.ready();
    await flush();
    validationWorkers[1]?.reply(answer);
    expect(await next).toEqual(answer);

    const third = validateWithKernel(model, "EPSG:4326");
    expect(validationWorkers).toHaveLength(2);
    await flush();
    validationWorkers[1]?.reply(answer);
    await third;
  });

  it("rejects where there is no Worker", async () => {
    vi.stubGlobal("Worker", undefined);
    const { validateWithKernel } = await import("./validation-kernel");

    await expect(validateWithKernel(model, "EPSG:4326")).rejects.toThrow(
      "Web Worker",
    );
  });
});
