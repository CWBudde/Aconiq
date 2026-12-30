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

/** Gives a connection up, unless a newer one has taken its place. */
function release(connection: Promise<KernelClient>): void {
  if (connecting === connection) connecting = null;
}

/**
 * The findings of `model`, whose coordinates are in `crs`.
 *
 * It rejects only when the kernel gave no answer: it did not load, or it died.
 * The Worker is then given up, so the next call starts a fresh one, and so is
 * one that dies while nobody is asking.
 */
export async function validateWithKernel(
  model: GeoJSONFeatureCollection,
  crs: string,
): Promise<ValidateModelResponse> {
  const connection = (connecting ??= connect());
  let client: KernelClient | undefined;
  try {
    client = await connection;
    client.onLost(() => {
      release(connection);
    });
    return await client.validateModel(model, crs);
  } catch (cause) {
    release(connection);
    client?.cancel();
    throw cause;
  }
}
