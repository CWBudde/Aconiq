// The kernel validation asks, in a Worker of its own.
//
// It is the module `kernel.ts` runs, and a second instance of it on purpose.
// A run occupies the compute kernel's only thread until it ends, so findings
// asked of that one would arrive after the run; and cancelling a run
// terminates its Worker, which would take the check in flight with it. The
// price is a second Go heap for as long as the tab is open.
//
// Both modes use it. In HTTP mode it is the only kernel, because every other
// answer comes from `aconiq serve`.

import type { GeoJSONFeatureCollection } from "@/model/types";
import { connectKernel, type KernelClient } from "./kernel-client";
import { spawnValidationWorker } from "./spawn-worker";
import type { ValidateModelResponse } from "./types";

let connecting: Promise<KernelClient> | null = null;

/** async, so that an environment without `Worker` rejects rather than throws. */
async function connect(): Promise<KernelClient> {
  if (typeof Worker === "undefined") {
    throw new Error("validation needs a Web Worker, and there is none here");
  }
  return connectKernel(spawnValidationWorker());
}

/**
 * The findings of `model`, whose coordinates are in `crs`.
 *
 * It rejects only when the kernel gave no answer: it did not load, or it died.
 * The Worker is then given up, so the next call starts a fresh one.
 */
export async function validateWithKernel(
  model: GeoJSONFeatureCollection,
  crs: string,
): Promise<ValidateModelResponse> {
  const current = (connecting ??= connect());
  try {
    return await (await current).validateModel(model, crs);
  } catch (cause) {
    if (connecting === current) connecting = null;
    void current.then(
      (client) => {
        client.cancel();
      },
      () => undefined,
    );
    throw cause;
  }
}
