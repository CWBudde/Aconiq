// The main-thread half of the worker RPC: an `AconiqKernel` backed by
// `postMessage`.
//
// It is deliberately separate from `kernel.ts`, which owns the singleton and
// the terrain it replays, and from `spawn-worker.ts`, which owns the one
// `new Worker(...)` expression. What is left here is the part worth testing on
// its own: correlating replies with calls, turning Go's strings back into
// Errors, and making sure a worker that dies takes every pending promise with
// it instead of leaving them hanging.
//
// That last one is why this file exists at all. A `Map` of pending promises is
// a leak waiting to happen: every path out of the map — a reply, a worker
// error, a cancellation — has to settle its entry, and the one that does not
// is a run that never finishes and never fails.

import type { RunEstimate } from "@/model/run-estimate";
import type { GeoJSONFeatureCollection } from "@/model/types";
import type { StandardDescriptor } from "@/standards/descriptor";
import type { AconiqKernel, EstimateOptions, ValidationKernel } from "./kernel";
import { reviveKernelError } from "./kernel-error";
import { mergeChunks, type ChunkOutput, type Shard } from "./kernel-pool";
import type {
  KernelCall,
  KernelProgressListener,
  WorkerMessage,
} from "./protocol";
import {
  requestReceiverCount,
  type AnyComputeRequest,
  type ContourRequest,
  type ContourResult,
  type FacadeElevationRequest,
  type FacadeElevationResponse,
  type FacadeReceiversRequest,
  type FacadeReceiversResponse,
  type PlaceWindowRequest,
  type PlaceWindowResponse,
  type SplitRoadRequest,
  type SplitRoadResponse,
  type PhotoTransform,
  type Rectification,
  type CustomReceiversRequest,
  type CustomReceiversResponse,
  type ReviewSourcesRequest,
  type ReviewSourcesResponse,
  type RoadScene,
  type RoadSceneRequest,
  type FootprintMaskRequest,
  type FootprintMaskResponse,
  type GridComputeRequest,
  type PropagationConfig,
  type ReceiverGround,
  type ReceiverIndicators,
  type ReceiverOutput,
  type SourceExtentRequest,
  type SourceExtentResponse,
  type TerrainCRS,
  type TerrainInfo,
  type TransformRequest,
  type TransformResponse,
  type ValidateModelResponse,
} from "./types";

/**
 * The slice of `Worker` this client uses.
 *
 * Narrow on purpose: a test drives the client with a handful of lines rather
 * than a `Worker` polyfill, and jsdom has no `Worker` to polyfill from. A real
 * `Worker` satisfies it structurally, so `kernel.ts` passes one straight in.
 */
export interface KernelWorkerPort {
  /**
   * `transfer` is required rather than optional so that a real `Worker`'s
   * overload set matches this one signature. Pass `[]` when nothing moves.
   */
  postMessage(message: KernelCall, transfer: Transferable[]): void;
  addEventListener(
    type: "message" | "error" | "messageerror",
    listener: (event: KernelWorkerEvent) => void,
  ): void;
  terminate(): void;
}

/**
 * The two event shapes the client reads, in one type.
 *
 * `MessageEvent` carries `data` and `ErrorEvent` carries `message`; the client
 * registers a separate listener per event name, so each handler already knows
 * which of the two it has.
 */
export interface KernelWorkerEvent {
  readonly data?: WorkerMessage;
  readonly message?: string;
}

/** `Error.name` when {@link KernelClient.cancel} tore the worker down. */
export const CancelledErrorName = "KernelCancelled";

/** `Error.name` when the worker died on its own. */
export const WorkerLostErrorName = "KernelWorkerLost";

/** `Error.name` when the kernel's worker did not start, or not with a kernel. */
export const KernelLoadErrorName = "KernelNotLoaded";

interface PendingCall {
  resolve: (value: string | null) => void;
  reject: (cause: Error) => void;
  onProgress?: KernelProgressListener;
}

export function namedError(name: string, message: string): Error {
  const error = new Error(message);
  error.name = name;
  return error;
}

/**
 * The buffer to put on the wire for a view, without copying when we do not
 * have to.
 *
 * `postMessage` transfers whole `ArrayBuffer`s, not views, so a `Uint8Array`
 * that is a window onto a larger buffer has to be copied first — otherwise the
 * transfer would move bytes the caller still owns.
 */
function bufferOf(view: Uint8Array): ArrayBuffer {
  const { buffer, byteOffset, byteLength } = view;
  if (
    buffer instanceof ArrayBuffer &&
    byteOffset === 0 &&
    byteLength === buffer.byteLength
  ) {
    return buffer;
  }
  return view.slice().buffer;
}

/**
 * An `AconiqKernel` whose every method is a round trip to a worker.
 *
 * Constructed by {@link connectKernel}, which does not hand it back until the
 * worker's handshake has arrived — so by the time a caller holds one, the WASM
 * module is instantiated and `standards()` and `defaultConfig()` are already
 * answerable from the handshake.
 */
export class KernelClient implements AconiqKernel, ValidationKernel {
  private readonly pending = new Map<number, PendingCall>();
  private nextID = 1;
  /**
   * Set once the client is unusable, and the reason. Every later call rejects
   * with it rather than posting into a worker that is gone.
   */
  private failure: Error | null = null;
  /**
   * Set by {@link cancel}, so {@link fail} can tell a cancellation from a
   * worker that died on its own. Only the latter needs {@link onLost}:
   * `kernel.ts` already replaces the singleton when it cancels.
   */
  private cancelling = false;
  /** Notified when the worker is lost for a reason nobody asked for. */
  private lostListener: ((cause: Error) => void) | null = null;
  private standardsCache: StandardDescriptor[] = [];
  private defaultConfigCache: PropagationConfig | null = null;
  private readonly handshake: Promise<void>;
  private settleHandshake: {
    resolve: () => void;
    reject: (cause: Error) => void;
  } | null = null;

  constructor(private readonly port: KernelWorkerPort) {
    this.handshake = new Promise<void>((resolve, reject) => {
      this.settleHandshake = { resolve, reject };
    });

    port.addEventListener("message", (event) => {
      if (event.data !== undefined) this.receive(event.data);
    });
    // Both are the worker dying rather than a call failing, so they settle
    // everything at once. Without them a worker script that fails to load
    // leaves `getKernel()` pending forever — the one failure a user cannot
    // tell apart from a slow computation.
    port.addEventListener("error", (event) => {
      this.fail(
        namedError(
          WorkerLostErrorName,
          event.message ?? "the Aconiq kernel worker stopped unexpectedly",
        ),
      );
    });
    port.addEventListener("messageerror", () => {
      this.fail(
        namedError(
          WorkerLostErrorName,
          "the Aconiq kernel worker sent a message this browser could not read",
        ),
      );
    });
  }

  /** Resolves when the worker has handshaked; rejects if it never will. */
  ready(): Promise<void> {
    return this.handshake;
  }

  /**
   * Stop the worker and settle everything outstanding as cancelled.
   *
   * Terminating is the only way to interrupt a WASM call: the module has one
   * stack and no cancellation point, so a run in flight ends when its thread
   * does. `kernel.ts` spawns a replacement.
   */
  cancel(): void {
    this.cancelling = true;
    this.fail(
      namedError(CancelledErrorName, "the Aconiq kernel run was cancelled"),
    );
  }

  /**
   * Register the one listener told when this worker dies unprompted.
   *
   * A client that has failed is unusable for good — every later call rejects
   * with the stored reason — so whoever is holding it has to let it go.
   * Without this the `error` and `messageerror` events settled the calls in
   * flight and nothing else, and the singleton in `kernel.ts` went on handing
   * out the dead client: one unexpected worker exit and browser mode stayed
   * broken until the page was reloaded.
   *
   * Not fired for {@link cancel}, which the caller already knows about.
   */
  onLost(listener: (cause: Error) => void): void {
    this.lostListener = listener;
    if (this.failure !== null && !this.cancelling) listener(this.failure);
  }

  private fail(cause: Error): void {
    // First one wins: a cancellation followed by the `error` event that
    // terminating may raise should still read as a cancellation.
    this.failure ??= cause;
    const reason = this.failure;

    const settle = this.settleHandshake;
    this.settleHandshake = null;
    settle?.reject(reason);

    for (const call of this.pending.values()) call.reject(reason);
    this.pending.clear();

    this.port.terminate();

    if (!this.cancelling) this.lostListener?.(reason);
  }

  private receive(message: WorkerMessage): void {
    switch (message.kind) {
      case "ready": {
        this.standardsCache = JSON.parse(
          message.standards,
        ) as StandardDescriptor[];
        this.defaultConfigCache = JSON.parse(
          message.defaultConfig,
        ) as PropagationConfig;
        const settle = this.settleHandshake;
        this.settleHandshake = null;
        settle?.resolve();
        return;
      }
      case "fatal":
        this.fail(reviveKernelError(message.error));
        return;
      case "progress": {
        // Deliberately does not delete the entry: progress is not a result.
        this.pending.get(message.id)?.onProgress?.(message.done, message.total);
        return;
      }
      case "result": {
        const call = this.pending.get(message.id);
        // No entry means the call was already settled by a cancellation. Ids
        // are never reused, so dropping the reply is the whole handling.
        if (call === undefined) return;
        this.pending.delete(message.id);
        if (message.ok) call.resolve(message.value);
        else call.reject(reviveKernelError(message.error));
        return;
      }
    }
  }

  private call(
    build: (id: number) => KernelCall,
    transfer: Transferable[],
    onProgress?: KernelProgressListener,
  ): Promise<string | null> {
    if (this.failure !== null) return Promise.reject(this.failure);

    const id = this.nextID;
    this.nextID += 1;

    return new Promise<string | null>((resolve, reject) => {
      this.pending.set(id, {
        resolve,
        reject,
        // Conditional spread because `exactOptionalPropertyTypes` is on: an
        // explicit `undefined` is not the same as an absent property.
        ...(onProgress === undefined ? {} : { onProgress }),
      });
      this.port.postMessage(build(id), transfer);
    });
  }

  /**
   * The JSON a call answered with, refusing the `null` the void methods send.
   *
   * `null` here would mean the worker replied to the wrong method, which is a
   * bug in this directory rather than anything a user did — so it says so
   * instead of reaching `JSON.parse` as the string "null".
   */
  private static json(value: string | null, method: string): string {
    if (value === null) {
      throw new Error(`the kernel worker answered ${method} with no payload`);
    }
    return value;
  }

  async rls19Road(
    req: AnyComputeRequest,
    onProgress?: KernelProgressListener,
  ): Promise<ReceiverOutput[]> {
    // Zero of n, before the call is even dispatched. The kernel cannot report
    // this: it reports between chunks, and everything ahead of the first one
    // — JSON.stringify of a grid-sized request, the structured clone across
    // to the worker, `road.PrepareScene` — happens before it has a chunk to
    // report. On a scene with buildings in it that stretch is tens of
    // seconds, and a reader watching an indeterminate "starting the run"
    // through it has no way to tell a slow model from a hung one. A
    // determinate bar at 0 of 13,000 says which.
    onProgress?.(0, requestReceiverCount(req));

    const value = await this.call(
      (id) => ({
        id,
        method: "rls19Road",
        json: JSON.stringify(req),
        progress: onProgress !== undefined,
      }),
      [],
      onProgress,
    );
    return JSON.parse(
      KernelClient.json(value, "rls19Road"),
    ) as ReceiverOutput[];
  }

  /**
   * One shard of a run.
   *
   * `req` is the whole run's request, not this shard's slice of it. That is
   * the contract `wasmkernel.ComputeRLS19RoadShard` documents and depends on:
   * the grid's single terrain elevation is derived from the centroid of the
   * receiver list the kernel is handed, so a shard sent only its own
   * receivers would sample the DTM somewhere else and produce different
   * levels across its whole share, silently.
   *
   * No `onProgress?.(0, n)` here, unlike {@link rls19Road}. The pool reports
   * the run's own zero once, before it dispatches to anybody; each shard
   * reporting its own zero would make the bar jump backwards as the others
   * checked in.
   */
  async rls19RoadShard(
    req: AnyComputeRequest,
    shard: Shard,
    onProgress?: KernelProgressListener,
  ): Promise<ChunkOutput[]> {
    const value = await this.call(
      (id) => ({
        id,
        method: "rls19RoadShard",
        json: JSON.stringify({ ...req, shard }),
        progress: onProgress !== undefined,
      }),
      [],
      onProgress,
    );

    return JSON.parse(
      KernelClient.json(value, "rls19RoadShard"),
    ) as ChunkOutput[];
  }

  /**
   * A grid run, or one shard of it, answered with indicators only.
   *
   * The request is six numbers whatever the grid's size, so every shard of a
   * pool is sent the whole run's descriptor at no cost — the property
   * {@link rls19RoadShard} pays a full receiver list per Worker for. Without a
   * shard this is the whole run, and reports its own zero of n first, for the
   * reason {@link rls19Road} does.
   */
  /** {@link rls19RoadGridChunks} for the whole run, merged into receiver order. */
  async rls19RoadGrid(
    req: GridComputeRequest,
    onProgress?: KernelProgressListener,
  ): Promise<ReceiverIndicators[]> {
    return mergeChunks(
      await this.rls19RoadGridChunks(req, undefined, onProgress),
      req.grid.width * req.grid.height,
    );
  }

  async rls19RoadGridChunks(
    req: GridComputeRequest,
    shard: Shard | undefined,
    onProgress?: KernelProgressListener,
  ): Promise<ChunkOutput<ReceiverIndicators>[]> {
    if (shard === undefined) {
      onProgress?.(0, req.grid.width * req.grid.height);
    }

    const value = await this.call(
      (id) => ({
        id,
        method: "rls19RoadGrid",
        json: JSON.stringify(shard === undefined ? req : { ...req, shard }),
        progress: onProgress !== undefined,
      }),
      [],
      onProgress,
    );

    return JSON.parse(
      KernelClient.json(value, "rls19RoadGrid"),
    ) as ChunkOutput<ReceiverIndicators>[];
  }

  /**
   * What a run of `req` would cost on `options.workers` shards, from the
   * kernel's own probe. It occupies this worker for the probe's budget —
   * `wasmkernel.EstimateBudget` unless `options.budgetMs` says otherwise.
   */
  async estimate(
    req: AnyComputeRequest,
    options: EstimateOptions = {},
  ): Promise<RunEstimate> {
    // The Worker runs one call at a time, and a probe cannot be stopped once
    // it runs; one nobody wants any more is not posted at all.
    if (options.signal?.aborted === true) {
      const stale = new Error("The estimate was cancelled before it was sent");
      stale.name = CancelledErrorName;
      throw stale;
    }
    const value = await this.call(
      (id) => ({
        id,
        method: "estimate",
        json: JSON.stringify({
          ...req,
          workers: options.workers ?? 1,
          budget_ms: options.budgetMs ?? 0,
        }),
      }),
      [],
    );
    return JSON.parse(KernelClient.json(value, "estimate")) as RunEstimate;
  }

  async transform(req: TransformRequest): Promise<TransformResponse> {
    const value = await this.call(
      (id) => ({ id, method: "transform", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "transform"),
    ) as TransformResponse;
  }

  async maskFootprints(
    req: FootprintMaskRequest,
  ): Promise<FootprintMaskResponse> {
    const value = await this.call(
      (id) => ({ id, method: "maskFootprints", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "maskFootprints"),
    ) as FootprintMaskResponse;
  }

  async facadeReceivers(
    req: FacadeReceiversRequest,
  ): Promise<FacadeReceiversResponse> {
    const value = await this.call(
      (id) => ({ id, method: "facadeReceivers", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "facadeReceivers"),
    ) as FacadeReceiversResponse;
  }

  async customReceivers(
    req: CustomReceiversRequest,
  ): Promise<CustomReceiversResponse> {
    const value = await this.call(
      (id) => ({ id, method: "customReceivers", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "customReceivers"),
    ) as CustomReceiversResponse;
  }

  async rls19RoadScene(req: RoadSceneRequest): Promise<RoadScene> {
    const value = await this.call(
      (id) => ({ id, method: "rls19RoadScene", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(KernelClient.json(value, "rls19RoadScene")) as RoadScene;
  }

  async rls19SourceExtent(
    req: SourceExtentRequest,
  ): Promise<SourceExtentResponse> {
    const value = await this.call(
      (id) => ({ id, method: "rls19SourceExtent", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "rls19SourceExtent"),
    ) as SourceExtentResponse;
  }

  async receiverGround(req: AnyComputeRequest): Promise<ReceiverGround> {
    const value = await this.call(
      (id) => ({ id, method: "receiverGround", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "receiverGround"),
    ) as ReceiverGround;
  }

  async reviewSources(
    req: ReviewSourcesRequest,
  ): Promise<ReviewSourcesResponse> {
    const value = await this.call(
      (id) => ({ id, method: "reviewSources", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "reviewSources"),
    ) as ReviewSourcesResponse;
  }

  async facadeElevation(
    req: FacadeElevationRequest,
  ): Promise<FacadeElevationResponse> {
    const value = await this.call(
      (id) => ({ id, method: "facadeElevation", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "facadeElevation"),
    ) as FacadeElevationResponse;
  }

  async placeWindow(req: PlaceWindowRequest): Promise<PlaceWindowResponse> {
    const value = await this.call(
      (id) => ({ id, method: "placeWindow", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "placeWindow"),
    ) as PlaceWindowResponse;
  }

  async splitRoad(req: SplitRoadRequest): Promise<SplitRoadResponse> {
    const value = await this.call(
      (id) => ({ id, method: "splitRoad", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "splitRoad"),
    ) as SplitRoadResponse;
  }

  async rectifyFacade(req: PhotoTransform): Promise<Rectification> {
    const value = await this.call(
      (id) => ({ id, method: "rectifyFacade", json: JSON.stringify(req) }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "rectifyFacade"),
    ) as Rectification;
  }

  async validateModel(
    model: GeoJSONFeatureCollection,
    crs: string,
  ): Promise<ValidateModelResponse> {
    const value = await this.call(
      (id) => ({
        id,
        method: "validateModel",
        json: JSON.stringify(model),
        crs,
      }),
      [],
    );
    return JSON.parse(
      KernelClient.json(value, "validateModel"),
    ) as ValidateModelResponse;
  }

  async terrainCRS(data: Uint8Array): Promise<TerrainCRS> {
    const buffer = bufferOf(data);
    const value = await this.call(
      (id) => ({ id, method: "terrainCRS", payload: buffer }),
      [buffer],
    );
    return JSON.parse(KernelClient.json(value, "terrainCRS")) as TerrainCRS;
  }

  async contours(
    payload: Uint8Array,
    req: ContourRequest,
  ): Promise<ContourResult> {
    // Transferred, not copied: the caller reads these bytes fresh out of
    // IndexedDB for this one call, and four megabytes of float64 is exactly
    // the thing structured clone should not be duplicating.
    const buffer = bufferOf(payload);
    const value = await this.call(
      (id) => ({
        id,
        method: "contours",
        json: JSON.stringify(req),
        payload: buffer,
      }),
      [buffer],
    );
    return JSON.parse(KernelClient.json(value, "contours")) as ContourResult;
  }

  standards(): Promise<StandardDescriptor[]> {
    return Promise.resolve(this.standardsCache);
  }

  defaultConfig(): Promise<PropagationConfig> {
    if (this.defaultConfigCache === null) {
      return Promise.reject(
        new Error("the Aconiq kernel worker published no default config"),
      );
    }
    return Promise.resolve(this.defaultConfigCache);
  }

  async loadTerrain(data: Uint8Array, crs: string): Promise<TerrainInfo> {
    // The caller's bytes are copied, because `kernel.ts` retains them to
    // replay the DTM into a respawned worker and a transfer would detach what
    // it is holding. The copy is then transferred rather than passed along:
    // it is private to this call, so leaving it off the transfer list only
    // bought structured clone a second full pass over a DTM that can be tens
    // of megabytes.
    const buffer = data.slice().buffer;
    const value = await this.call(
      (id) => ({ id, method: "loadTerrain", crs, payload: buffer }),
      [buffer],
    );
    return JSON.parse(KernelClient.json(value, "loadTerrain")) as TerrainInfo;
  }

  async clearTerrain(): Promise<void> {
    await this.call((id) => ({ id, method: "clearTerrain" }), []);
  }
}

/**
 * Attach a client to a worker and wait for its handshake.
 *
 * Rejects rather than resolving a half-built kernel: a caller that holds a
 * `KernelClient` can call `standards()` without awaiting a round trip, and
 * that is only true once the handshake has landed.
 */
export async function connectKernel(
  port: KernelWorkerPort,
): Promise<KernelClient> {
  const client = new KernelClient(port);
  await client.ready();
  return client;
}
