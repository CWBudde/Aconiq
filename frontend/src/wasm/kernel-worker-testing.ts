// A Worker for the tests of what becomes of a kernel, and not of what it
// computes. jsdom has none; put it there with `vi.stubGlobal("Worker", ...)`.

import { KernelLoadErrorName, namedError } from "./kernel-client";
import type { KernelWorkerEvent, KernelWorkerPort } from "./kernel-client";
import type { KernelCall, WorkerMessage } from "./protocol";

/** What a Worker says whose kernel is there. */
const READY: WorkerMessage = {
  kind: "ready",
  standards: "[]",
  defaultConfig: "{}",
};

/** The error of a kernel that could not be loaded, as `getKernel()` has it. */
export const kernelNotLoaded = () =>
  namedError(
    KernelLoadErrorName,
    "Failed to load x. Run `just wasm-build` to generate the WASM kernel.",
  );

/** Loads or does not, as {@link loads} says, and answers no call. */
export class FakeKernelWorker implements KernelWorkerPort {
  /**
   * False: its script cannot be fetched. Or what the script says instead. Null:
   * nothing, until the test calls {@link load} or {@link emit}.
   */
  static loads: boolean | WorkerMessage | null = true;
  /** The methods asked since the latest of them was made, in order. */
  static readonly asked: string[] = [];
  static latest: FakeKernelWorker | null = null;

  private readonly listeners = new Map<
    string,
    (event: KernelWorkerEvent) => void
  >();

  constructor() {
    FakeKernelWorker.latest = this;
    FakeKernelWorker.asked.length = 0;
    const { loads } = FakeKernelWorker;
    queueMicrotask(() => {
      if (loads === false) this.emit("error", {});
      else if (loads === true) this.load();
      else if (loads !== null) this.emit("message", { data: loads });
    });
  }

  load(): void {
    this.emit("message", { data: READY });
  }

  emit(type: string, event: KernelWorkerEvent): void {
    this.listeners.get(type)?.(event);
  }

  addEventListener(
    type: string,
    listener: (event: KernelWorkerEvent) => void,
  ): void {
    this.listeners.set(type, listener);
  }

  postMessage({ method }: KernelCall): void {
    FakeKernelWorker.asked.push(method);
  }

  terminate(): void {
    this.listeners.clear();
  }
}
