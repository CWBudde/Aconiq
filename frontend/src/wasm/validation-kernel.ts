// The kernel validation asks, in a Worker of its own. The import form asks it
// too, for the CRS a terrain file names, and the run dialog for the extent of the
// grid it previews: answers they need while a run computes.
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
import type {
  SourceExtentRequest,
  SourceExtentResponse,
  TerrainCRS,
  ValidateModelResponse,
} from "./types";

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
 * Puts one question to the kernel.
 *
 * It rejects only when the kernel gave no answer: it did not load, or it died.
 * The Worker is then given up, so the next call starts a fresh one, and so is
 * one that dies while nobody is asking.
 *
 * One that was started for an earlier question and did not load is no answer to
 * this one: what kept it from loading may have passed since, and a user who asks
 * for another try is owed one. So this one is put once more, to a later Worker.
 */
async function ask<T>(
  question: (client: KernelClient) => Promise<T>,
  again = true,
): Promise<T> {
  const joined = connecting !== null;
  const connection = (connecting ??= connect());
  let client: KernelClient | undefined;
  try {
    client = await connection;
    client.onLost(() => {
      release(connection);
    });
    return await question(client);
  } catch (cause) {
    release(connection);
    if (client === undefined && joined && again) return ask(question, false);
    client?.cancel();
    throw cause;
  }
}

/** The findings of `model`, whose coordinates are in `crs`. */
export function validateWithKernel(
  model: GeoJSONFeatureCollection,
  crs: string,
): Promise<ValidateModelResponse> {
  return ask((client) => client.validateModel(model, crs));
}

/** Which CRS a terrain file names. The bytes are transferred to the Worker. */
export function terrainCRSWithKernel(data: Uint8Array): Promise<TerrainCRS> {
  return ask((client) => client.terrainCRS(data));
}

/** The extent an automatic RLS-19 grid is laid around, for its preview. */
export function rls19SourceExtentWithKernel(
  req: SourceExtentRequest,
): Promise<SourceExtentResponse> {
  return ask((client) => client.rls19SourceExtent(req));
}
