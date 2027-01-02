// The Aconiq WASM computation kernel, as the app sees it.
//
// Usage:
//   const kernel = await getKernel();
//   const outputs = await kernel.rls19Road({ receivers, sources, barriers });
//
// The kernel runs in a Web Worker (`kernel.worker.ts`), and there is exactly
// one production path into it. There is deliberately no main-thread fallback:
// `cmd/wasm/main.go` computes inside a Promise executor, which runs
// synchronously, so a main-thread kernel does not yield for the length of a
// run and freezes the tab — the defect this file exists to have fixed. A
// second implementation kept "for tests" would be a third reading of what the
// kernel does, exercised by nothing, and no test needs one: every suite either
// mocks this module or imports `kernel-node.ts` directly.

import type { RunEstimate } from "@/model/run-estimate";
import type { GeoJSONFeatureCollection } from "@/model/types";
import type { StandardDescriptor } from "@/standards/descriptor";
import {
  KernelLoadErrorName,
  connectKernel,
  namedError,
  type KernelClient,
} from "./kernel-client";
import { RunDiagnostics, describeRun } from "./kernel-diagnostics";
import { serializeKernelError } from "./kernel-error";
import {
  ShardProgress,
  mergeChunks,
  poolSize,
  type ChunkOutput,
  type Shard,
} from "./kernel-pool";
import type { KernelProgressListener } from "./protocol";
import { spawnKernelWorker } from "./spawn-worker";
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

export type { KernelProgressListener } from "./protocol";

/** How an {@link AconiqKernel.estimate} is to be taken. */
export interface EstimateOptions {
  /** The Worker pool the run would be sharded over. */
  workers?: number;
  /** The probe's wall-clock budget; the kernel's default when absent. */
  budgetMs?: number;
  /** Aborted before the call is posted, the call is never sent. */
  signal?: AbortSignal;
}

export interface AconiqKernel {
  /**
   * Compute RLS-19 road traffic noise levels for all receivers.
   *
   * `onProgress` is called with how many receivers are done out of how many
   * there are, throttled by the worker. It is optional and ignored by the
   * kernels that cannot report — including today's WASM build, whose Go
   * export still takes exactly one argument.
   */
  rls19Road(
    req: AnyComputeRequest,
    onProgress?: KernelProgressListener,
  ): Promise<ReceiverOutput[]>;
  /**
   * {@link rls19Road} for a run whose receivers are an automatic grid, sent
   * as six numbers instead of one object per receiver, and answered with the
   * indicators alone, in receiver order — the caller names every receiver
   * from the same descriptor (`@/model/receiver-grid`), so the kernel echoes
   * none back. Same pool, same walk, same numbers.
   */
  rls19RoadGrid(
    req: GridComputeRequest,
    onProgress?: KernelProgressListener,
  ): Promise<ReceiverIndicators[]>;
  /**
   * What an {@link rls19Road} run of `req` would cost in time, before it is
   * started: the kernel prepares the scene the run would prepare and times a
   * stratified sample of its (source, Teilstück) pairs. The answer is the
   * JSON `aconiq run --estimate --json` prints, from the same Go code.
   *
   * `options.workers` defaults to the pool the run itself would be spread
   * over, so the wall time is the one the run would take here.
   */
  estimate(
    req: AnyComputeRequest,
    options?: EstimateOptions,
  ): Promise<RunEstimate>;
  /**
   * Project a batch of coordinates between two CRS.
   *
   * This is the frontend's only way into a map projection, and deliberately
   * so: the kernel already links `internal/geo` in, and a second
   * transverse-Mercator implementation in TypeScript would be a second answer
   * to where a model sits. See `@/model/compute-crs`, which is the only caller.
   */
  transform(req: TransformRequest): Promise<TransformResponse>;
  /**
   * Which of a batch of points stand strictly inside a building footprint.
   *
   * The frontend's only point-in-polygon for this question, for the reason
   * `transform` is its only projection: `aconiq run` answers it with
   * `geo.MaskPointsInFootprints`, and so does this. A second implementation
   * would be a second rule for the facade — where a point on the edge is
   * *not* masked — and the two targets would blank different cells.
   */
  maskFootprints(req: FootprintMaskRequest): Promise<FootprintMaskResponse>;
  /**
   * The receivers of a facade run, placed by `internal/facadeset` — the
   * package `aconiq run --receiver-mode facade` calls — with the attributes
   * their table rows carry. It rejects what that run refuses, in its words:
   * an unconfirmed normative run without `allow_unconfirmed`, an address two
   * buildings share. The frontend places no facade point of its own.
   */
  facadeReceivers(
    req: FacadeReceiversRequest,
  ): Promise<FacadeReceiversResponse>;
  /**
   * Which of a custom run's receivers a run keeps, decided by
   * `facadeset.Custom` and `facadeset.Gate` — the calls `aconiq run
   * --receiver-mode custom` makes. A `rejected` point is dropped; a normative
   * run over unconfirmed points, a broken facade link or another standard's
   * placement rule is rejected in that run's words. Kept receivers carry the
   * facade attributes their table rows take.
   */
  customReceivers(
    req: CustomReceiversRequest,
  ): Promise<CustomReceiversResponse>;
  /**
   * Which of a run's sources it computes, by `sourcereview.Review` — the call
   * `aconiq run` makes on the model it loads (P18 E2). A `rejected` source is
   * named in `excluded_ids` for the caller to leave out; a normative run over
   * a `proposed` one is rejected in that run's words unless it opted in. An
   * `rls19-road` run's rail sources are named apart, in `left_out_ids`, and a
   * source marked as both road and rail is rejected (`roadrail`).
   */
  reviewSources(req: ReviewSourcesRequest): Promise<ReviewSourcesResponse>;
  /**
   * The scene a run computes, read out of the model by
   * `modules.ExtractRLS19RoadScene` — the call `aconiq run` makes: the roads
   * and Parkplätze with their defaults, the barriers, the buildings and the
   * propagation parameters. It rejects what that run refuses, in its words.
   * The answer goes into a compute request as it comes; the frontend reads no
   * acoustic property of a run itself.
   */
  rls19RoadScene(req: RoadSceneRequest): Promise<RoadScene>;
  /**
   * The ground a request's receivers stand on over the loaded terrain, and what
   * the run's log has to say about it (`modules.RLS19ReceiverGround`). Refuses a
   * terrain that covers none of them, as the compute would.
   */
  receiverGround(req: AnyComputeRequest): Promise<ReceiverGround>;
  /**
   * One building unfolded into its facades, storeys and windows, by
   * `facadeset.Elevation` — the code `POST /api/v1/facades/elevation`
   * answers from — for the elevation view (P18 C2). The facades are the
   * canonical edges facade keys are numbered on, their lengths and the slab
   * heights are measured by the code that places facade receivers, so the
   * frontend measures no facade of its own.
   */
  facadeElevation(
    req: FacadeElevationRequest,
  ): Promise<FacadeElevationResponse>;
  /**
   * The window feature a window drawn or moved in the elevation view
   * becomes, by `facadeset.PlaceWindow` — the placer `aconiq import
   * --windows` uses, and the code `POST /api/v1/facades/window` answers
   * from. It rejects what that import refuses, in its words: an edge the
   * building does not have, a window its edge has no room for.
   */
  placeWindow(req: PlaceWindowRequest): Promise<PlaceWindowResponse>;
  /**
   * One line road split into its forward and backward direction groups by
   * `roadsplit.Split` — the code `POST /api/v1/sources/split-road` answers
   * from. It refuses a geographic CRS: send the feature in the compute CRS.
   */
  splitRoad(req: SplitRoadRequest): Promise<SplitRoadResponse>;
  /**
   * The homography that draws a facade photo onto the elevation view, by
   * `facadeset.Rectify` — the code `POST /api/v1/facades/rectify` answers
   * from, and the solve window validation checks photo evidence with. It
   * rejects corners that are not a convex quadrilateral in the order given,
   * and a mirrored photo. It takes the point pairs only, never the photo.
   */
  rectifyFacade(req: PhotoTransform): Promise<Rectification>;
  /**
   * Trace ISO-band contour lines over a run's raster.
   *
   * `payload` is the raw `.bin` the run wrote — band-major, row-major within a
   * band, little-endian float64 — and `req.raster` is the `.json` sidecar that
   * says how to read it. The values stay out of the JSON deliberately: a
   * 500x500 two-band grid is four megabytes of float64, and rendering those as
   * JSON numbers and parsing them back would cost more than the marching
   * squares does. Nothing here decodes the bytes; Go does, through the one
   * decoder `aconiq export` uses, so the browser never carries a second reading
   * of the byte contract.
   *
   * Those same four megabytes are *transferred* to the worker rather than
   * copied, so `payload`'s buffer is detached when this returns. The one
   * caller reads it fresh out of IndexedDB for this call and never looks at it
   * again; a caller that needs to keep its bytes must pass a copy.
   *
   * Every band is traced in one call and told apart by
   * {@link ContourLine.band_name}; a caller showing one band filters rather
   * than asking again.
   *
   * The tracing itself is `internal/report/contour`, which
   * `GET /api/v1/runs/{id}/contours` and `aconiq export --format
   * contour-geojson` also call — where a 55 dB line falls is read as an
   * assessment, so the three must not be able to disagree.
   */
  contours(payload: Uint8Array, req: ContourRequest): Promise<ContourResult>;
  /**
   * The standards this kernel can actually run, in the same shape `GET
   * /api/v1/standards` answers with.
   *
   * It comes from the kernel rather than from a hardcoded list so that the
   * evidence tier, the parameter defaults and the surface enum are declared
   * once, by the Go module. The hardcoded copy this replaced had drifted twice.
   *
   * A Promise despite answering from a cache: the worker ships the list with
   * its handshake, so this costs no round trip, but one calling convention for
   * the whole interface is worth more than saving an `await` at two call
   * sites that are already inside `await getKernel()`.
   */
  standards(): Promise<StandardDescriptor[]>;
  /**
   * Load a GeoTIFF DTM into the kernel, replacing whatever was loaded before.
   *
   * `crs` names the CRS the raster's own coordinates are in, and it is
   * required. The file may name none, or a wrong one, so the user decides
   * ({@link ValidationKernel.terrainCRS} answers what it names); and a
   * {@link ComputeRequest} carries bare numbers, so the request does not say
   * either. Without it every
   * elevation query would be a query into an unknown CRS — which is how a DTM
   * in degrees comes to be asked about metres, miss on every lookup, and be
   * read as sea level.
   *
   * A run over a loaded terrain must therefore also send
   * {@link ComputeRequest.projection}; the kernel refuses it otherwise.
   *
   * The bytes are retained, not consumed: a worker that is terminated and
   * respawned is reloaded with the last DTM, so a cancelled run does not
   * silently drop the terrain out from under the next one.
   */
  loadTerrain(data: Uint8Array, crs: string): Promise<TerrainInfo>;
  /** Drop the loaded terrain. Runs afterwards compute without one. */
  clearTerrain(): Promise<void>;
  /** Return the default PropagationConfig. */
  defaultConfig(): Promise<PropagationConfig>;
}

/**
 * The calls that are not the compute kernel's. They are the same WASM module's,
 * but `validation-kernel.ts` makes them in a Worker of its own: the compute one
 * is busy for as long as a run computes and is terminated when one is cancelled.
 */
export interface ValidationKernel {
  /**
   * The findings of a model, by `modelcheck.Report`: what `modelgeojson.Validate`
   * finds, which decides what a save and `aconiq validate` accept, and the
   * RLS-19 input checks only the editor shows. `model` is the payload a save
   * sends (`modelToGeoJSON`), `crs` the CRS its coordinates are in.
   */
  validateModel(
    model: GeoJSONFeatureCollection,
    crs: string,
  ): Promise<ValidateModelResponse>;
  /**
   * Which CRS a GeoTIFF names, from its tags alone. It loads nothing, and a file
   * that is no GeoTIFF names none; {@link AconiqKernel.loadTerrain} refuses it.
   *
   * `data` is **transferred**, so the caller must own the bytes and must not
   * read them again.
   */
  terrainCRS(data: Uint8Array): Promise<TerrainCRS>;
  /**
   * The extent an automatic RLS-19 grid is padded from, by
   * `modules.RLS19DraftSourceExtent`: the roads where their lanes put them, and
   * the Parkplätze. It is the `source_extent` {@link AconiqKernel.rls19RoadScene}
   * answers, and answers for a model that run would still refuse, too. Send the
   * sources the run computes, in its compute CRS.
   */
  rls19SourceExtent(req: SourceExtentRequest): Promise<SourceExtentResponse>;
}

// Singleton promise — the kernel is only loaded once.
let kernelPromise: Promise<AconiqKernel> | null = null;

/**
 * The live client, when there is one. Held beside {@link kernelPromise}
 * because cancelling has to reach the worker *now*, not after whatever
 * `kernelPromise` is still waiting for.
 */
let activeClient: KernelClient | null = null;

/**
 * The extra workers a run is currently spread across, beside
 * {@link activeClient}.
 *
 * They live for one run: spawned when a run turns out to be big enough to be
 * worth splitting, terminated in the `finally` after it. Holding four
 * instantiated Go heaps open between runs would cost tens of megabytes each
 * for a user who may never start another, and the browser's compiled-module
 * cache makes the respawn cheap -- it is Go runtime init, not a 4.6 MB fetch.
 *
 * They are tracked at module scope rather than inside the run so that
 * {@link cancelKernel} can reach them: terminating is the only way to stop a
 * WASM computation, and a cancel that stopped only the primary would leave
 * three workers burning a core each until they finished work nobody wants.
 */
let poolExtras: KernelClient[] = [];

/**
 * The last DTM handed to {@link AconiqKernel.loadTerrain}, kept so a respawned
 * worker can be given it again.
 *
 * A terrain is not part of a request — it is state inside the WASM module —
 * so terminating the worker would otherwise lose it, and the next run would
 * quietly compute over sea level. That is precisely the "miss every lookup and
 * read as flat ground" failure `loadTerrain`'s CRS argument exists to prevent,
 * arriving by another route.
 */
let retainedTerrain: { data: Uint8Array; crs: string } | null = null;

export function getKernel(): Promise<AconiqKernel> {
  if (kernelPromise === null) {
    const loading = loadKernel();
    kernelPromise = loading;
    // A kernel that failed to load must not be the answer for the rest of the
    // session. `kernelPromise` is the *promise*, so without this a rejected
    // load stays cached and every later getKernel() re-reads the same
    // rejection: one blip fetching four megabytes of WASM and browser mode
    // never recovers. Clearing it lets the next caller try again.
    void loading.catch(() => {
      if (kernelPromise === loading) kernelPromise = null;
    });
  }

  return kernelPromise;
}

/**
 * Drop a kernel that died on its own, so the next {@link getKernel} builds a
 * new one.
 *
 * A `KernelClient` that has failed rejects every later call with the reason it
 * failed for, so holding on to one is holding on to a broken browser mode.
 * Unlike {@link cancelKernel} this does not pre-warm a replacement: nobody
 * asked for the teardown, so there is no reason to think a run is coming, and
 * a worker that died once may well die again on sight.
 */
function releaseLostKernel(lost: KernelClient): void {
  if (activeClient !== lost) return;

  activeClient = null;
  kernelPromise = null;
}

/**
 * Tear the kernel down, failing everything in flight, and start a fresh one.
 *
 * Terminating the worker is the only way to stop a WASM computation: the
 * module has one stack and no cancellation point, so a run ends when its
 * thread does. Every pending call rejects with an `Error` named
 * `KernelCancelled`.
 *
 * A replacement is started immediately rather than on the next `getKernel()`,
 * because instantiating the module takes long enough to be felt and the user
 * who just cancelled a run is the user most likely to start another.
 */
export function cancelKernel(): void {
  const client = activeClient;
  const wasLoaded = kernelPromise !== null;

  activeClient = null;
  kernelPromise = null;
  client?.cancel();
  releasePoolExtras();

  if (!wasLoaded) return;

  // Pre-warm, by the call everybody else makes: one that fails is no answer to
  // the next, and no unhandled rejection where nobody has asked for it yet.
  void getKernel();
}

async function startWorker(): Promise<KernelClient> {
  if (typeof Worker === "undefined") {
    throw new Error(
      "The Aconiq kernel runs in a Web Worker, and this environment has none. Browser mode needs a browser; a test wanting the real kernel loads it with getNodeKernel() from src/wasm/kernel-node.ts.",
    );
  }

  return connectKernel(spawnKernelWorker());
}

async function loadKernel(): Promise<AconiqKernel> {
  // Nothing can cancel the client before it is `activeClient`, so whatever ends
  // the start is a failed load.
  const client = await startWorker().catch((cause: unknown) => {
    throw namedError(KernelLoadErrorName, serializeKernelError(cause));
  });
  activeClient = client;
  client.onLost(() => {
    releaseLostKernel(client);
  });

  // Replay whatever terrain the previous worker held. Done before the kernel
  // is handed out so that no run can observe the gap.
  if (retainedTerrain !== null) {
    const { data, crs } = retainedTerrain;
    await client.loadTerrain(data, crs).catch((cause: unknown) => {
      // Nobody gets this kernel, so its Worker would run on for nothing.
      client.cancel();
      throw cause;
    });
  }

  return retainingTerrain(client);
}

/**
 * The client, with the terrain bookkeeping {@link retainedTerrain} needs.
 *
 * A wrapper rather than state inside `KernelClient`, because the retention has
 * to outlive the client it was recorded against — that is the whole point of
 * it.
 */
function retainingTerrain(client: KernelClient): AconiqKernel {
  return {
    rls19Road: (req, onProgress) =>
      runOverPool(client, req, listedRun(req), onProgress),
    rls19RoadGrid: (req, onProgress) =>
      runOverPool(client, req, gridRun(req), onProgress),
    estimate: (req, options) =>
      client.estimate(req, {
        ...options,
        workers:
          options?.workers ??
          poolSize(navigator.hardwareConcurrency, requestReceiverCount(req)),
      }),
    transform: (req) => client.transform(req),
    maskFootprints: (req) => client.maskFootprints(req),
    facadeReceivers: (req) => client.facadeReceivers(req),
    customReceivers: (req) => client.customReceivers(req),
    rls19RoadScene: (req) => client.rls19RoadScene(req),
    receiverGround: (req) => client.receiverGround(req),
    reviewSources: (req) => client.reviewSources(req),
    facadeElevation: (req) => client.facadeElevation(req),
    placeWindow: (req) => client.placeWindow(req),
    splitRoad: (req) => client.splitRoad(req),
    rectifyFacade: (req) => client.rectifyFacade(req),
    contours: (payload, req) => client.contours(payload, req),
    standards: () => client.standards(),
    defaultConfig: () => client.defaultConfig(),
    async loadTerrain(data, crs) {
      const info = await client.loadTerrain(data, crs);
      retainedTerrain = { data, crs };
      return info;
    },
    async clearTerrain() {
      await client.clearTerrain();
      retainedTerrain = null;
    },
  };
}

/**
 * Compute a run, spread across a Worker pool when it is large enough to pay
 * for one.
 *
 * Below the threshold this is `client.rls19Road(req, onProgress)` and nothing
 * else — byte for byte the path every run took before the pool existed, which
 * is what keeps a small run from paying for machinery it cannot use.
 *
 * Above it, every worker receives the *whole* request plus its
 * `{index, count}` and derives its own receiver window. That is deliberate
 * and not an oversight: `wasmkernel.ComputeRLS19RoadShard` explains why a
 * shard handed only its own slice would compute over different ground.
 *
 * The extras are terminated in the `finally`, including when the run throws,
 * so a failed or cancelled run does not leave workers computing results
 * nobody will read.
 */
async function runOverPool<T>(
  client: KernelClient,
  req: AnyComputeRequest,
  run: PoolRun<T>,
  onProgress?: KernelProgressListener,
): Promise<T[]> {
  const size = poolSize(
    navigator.hardwareConcurrency,
    requestReceiverCount(req),
  );

  // Started before the pool is, so the elapsed time the console reports is
  // the time the user has actually been waiting — worker startup and scene
  // preparation included. Those are invisible to the progress bar, and on a
  // large model they are a noticeable part of the wait.
  const diagnostics = new RunDiagnostics(describeRun(req, size));

  // The kernel is now asked to report progress whether or not the caller
  // wanted a bar, because the diagnostics are a consumer in their own right:
  // a run with no bar is exactly the one where the console is all there is.
  // The cost is bounded by `kernel.worker.ts`'s throttle — about ten messages
  // a second carrying two integers.
  const report: KernelProgressListener = (done, total) => {
    diagnostics.progress(done, total);
    onProgress?.(done, total);
  };

  try {
    const outputs = await computeOverPool(client, req, run, size, report);
    diagnostics.finished();

    return outputs;
  } catch (cause) {
    diagnostics.failed(cause);

    throw cause;
  }
}

/**
 * How one kind of run is asked of a worker: whole, or one shard of it. The
 * pool, its fallback and its merge are the same for a receiver list and for a
 * grid descriptor; only the export each calls, and what its outputs hold,
 * differ.
 */
interface PoolRun<T> {
  whole(client: KernelClient, report: KernelProgressListener): Promise<T[]>;
  shard(
    client: KernelClient,
    shard: Shard,
    report: KernelProgressListener,
  ): Promise<ChunkOutput<T>[]>;
}

/**
 * A run answered with its receivers echoed: `rls19Road`, and `rls19RoadShard`
 * per shard. What a run that lists its receivers takes, and the reference a
 * grid descriptor is held to.
 */
function listedRun(req: AnyComputeRequest): PoolRun<ReceiverOutput> {
  return {
    whole: (client, report) => client.rls19Road(req, report),
    shard: (client, shard, report) => client.rls19RoadShard(req, shard, report),
  };
}

/** A grid run: `rls19RoadGrid`, whole or per shard, indicators only. */
function gridRun(req: GridComputeRequest): PoolRun<ReceiverIndicators> {
  return {
    whole: async (client, report) =>
      mergeChunks(
        await client.rls19RoadGridChunks(req, undefined, report),
        requestReceiverCount(req),
      ),
    shard: (client, shard, report) =>
      client.rls19RoadGridChunks(req, shard, report),
  };
}

/** {@link runOverPool} without the narration: pick a pool, use it, merge. */
async function computeOverPool<T>(
  client: KernelClient,
  req: AnyComputeRequest,
  run: PoolRun<T>,
  size: number,
  report: KernelProgressListener,
): Promise<T[]> {
  const total = requestReceiverCount(req);

  if (size <= 1) {
    return run.whole(client, report);
  }

  // Zero of n once, for the run — not once per shard. Each shard reporting
  // its own zero would make the bar jump as the others checked in. Same
  // reasoning as the single-worker path in `KernelClient.rls19Road`, which is
  // why that one does it and the shard call does not.
  report(0, total);

  const progress = new ShardProgress(total, report);

  let clients: KernelClient[];

  try {
    clients = [client, ...(await growPool(size - 1))];
  } catch {
    // A pool that will not spawn is not a failed run. One worker is already
    // there and can do the whole thing, slower.
    return run.whole(client, report);
  }

  try {
    const settled = await Promise.all(
      clients.map((shardClient, index) =>
        run.shard(
          shardClient,
          { index, count: clients.length },
          progress.forShard(index),
        ),
      ),
    );

    return mergeChunks(settled.flat(), total);
  } finally {
    releasePoolExtras();
  }
}

/**
 * Which generation of the pool is current.
 *
 * {@link releasePoolExtras} bumps it. A {@link growPool} still in flight
 * compares the value it started under against the current one and throws its
 * workers away if they no longer belong to anybody — without it, a
 * `cancelKernel()` during startup clears the list and a late-completing
 * `growPool` then republishes workers the cancellation can no longer reach.
 */
let poolGeneration = 0;

/**
 * Start `count` extra workers, each carrying whatever terrain the primary
 * holds.
 *
 * The terrain replay is not optional. A DTM lives inside a worker's own
 * linear memory, so an extra that skipped it would compute its share over sea
 * level while the primary computed over real ground — and the two halves of
 * the raster would disagree with nothing to say why.
 *
 * # Nothing started here may escape unreferenced
 *
 * `Promise.allSettled` rather than `Promise.all`, and it matters. `all`
 * rejects on the first failure while its siblings keep running, so a worker
 * that connects a moment later lands in no list anybody holds: it cannot be
 * terminated, and its Go heap stays until the tab closes. Repeated partial
 * failures then leak whole WASM instances — and since the likeliest reason a
 * spawn failed in the first place is memory pressure, that is the worst
 * possible thing to respond with. `allSettled` waits for every outcome, so by
 * the time the failure is inspected `started` is complete and every one of
 * them can be cancelled.
 *
 * The same reasoning covers the cancellation window, via
 * {@link poolGeneration}: the workers are published to `poolExtras` only
 * after both checks pass, and thrown away if a cancel arrived meanwhile.
 */
async function growPool(count: number): Promise<KernelClient[]> {
  const generation = poolGeneration;
  const started: KernelClient[] = [];

  const outcomes = await Promise.allSettled(
    Array.from({ length: count }, async () => {
      const extra = await connectKernel(spawnKernelWorker());

      // Recorded before the replay, so a terrain failure still leaves the
      // worker reachable for the cleanup below.
      started.push(extra);

      if (retainedTerrain !== null) {
        await extra.loadTerrain(retainedTerrain.data, retainedTerrain.crs);
      }
    }),
  );

  const failure = outcomes.find((outcome) => outcome.status === "rejected");
  const cancelled = poolGeneration !== generation;

  if (failure !== undefined || cancelled) {
    for (const extra of started) {
      extra.cancel();
    }

    if (failure !== undefined) {
      // A rejection is not guaranteed to be an Error — connectKernel rejects
      // with one, but nothing in the type system says so.
      throw failure.reason instanceof Error
        ? failure.reason
        : new Error(String(failure.reason));
    }

    throw new Error(
      "kernel pool: the run was cancelled while the pool started",
    );
  }

  poolExtras = [...poolExtras, ...started];

  return started;
}

/**
 * Terminate every extra worker and forget them.
 *
 * Bumping the generation is what makes this reach a pool that has not
 * finished starting yet; see {@link poolGeneration}.
 */
function releasePoolExtras(): void {
  const extras = poolExtras;
  poolExtras = [];
  poolGeneration += 1;

  for (const extra of extras) {
    extra.cancel();
  }
}
