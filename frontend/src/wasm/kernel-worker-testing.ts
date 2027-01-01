// A Worker for the tests of what becomes of a kernel, and not of what it
// computes. jsdom has none; put it there with `vi.stubGlobal("Worker", ...)`.

import type { KernelWorkerEvent, KernelWorkerPort } from "./kernel-client";
import type { KernelCall, WorkerMessage } from "./protocol";

/** Loads or does not, as {@link loads} says, and answers no call. */
export class FakeKernelWorker implements KernelWorkerPort {
  /** False: its script cannot be fetched. Or what the script says instead. */
  static loads: boolean | WorkerMessage = true;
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
      else if (loads === true)
        this.emit("message", {
          data: { kind: "ready", standards: "[]", defaultConfig: "{}" },
        });
      else this.emit("message", { data: loads });
    });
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
