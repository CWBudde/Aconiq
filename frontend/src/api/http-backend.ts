import {
  ERROR_CODE_BAD_REQUEST,
  ERROR_CODE_MODEL_NOT_FOUND,
  ERROR_CODE_NOT_FOUND,
  ServerUnreachableErrorName,
  SourceReviewRefusal,
  asAPIRequestError,
  errorFromResponse,
  parseErrorEnvelope,
} from "./api-error";
import type {
  Backend,
  OsmImportRequest,
  RunContours,
  RunSpec,
} from "./backend";
import { apiHeaders } from "./client";
import type {
  CreateRunRequest,
  DeleteRunResponse,
  HealthResponse,
  LglnImportRequest,
  LglnImportResponse,
  ModelResponse,
  ModelSaveResponse,
  ProjectStatusEvent,
  ProjectStatusResponse,
  RunLog,
  RunSummary,
  StandardDescriptor,
} from "./client";
import { openEventStream } from "./event-stream";
import { apiURL } from "./mode";
import type { GeoJSONFeatureCollection } from "@/model/types";
import type {
  FacadeElevationResponse,
  PlaceWindowResponse,
  ReviewSourcesResponse,
  SplitRoadResponse,
  Rectification,
  TransformResponse,
} from "@/wasm/types";
import type { RunEstimate } from "@/model/run-estimate";

interface RequestOptions {
  method?: "GET" | "POST" | "DELETE";
  headers?: Readonly<Record<string, string>>;
  body?: string;
  signal?: AbortSignal;
}

/** Send one request to the local API with the headers every request carries. */
async function send(
  path: string,
  options: RequestOptions = {},
): Promise<Response> {
  const url = apiURL(path);
  const init = {
    ...(options.method === undefined ? {} : { method: options.method }),
    ...(options.body === undefined ? {} : { body: options.body }),
    ...(options.signal === undefined ? {} : { signal: options.signal }),
    headers: apiHeaders(options.headers),
  };
  try {
    return await fetch(url, init);
  } catch (error) {
    // `fetch` rejects with a `TypeError` when no answer came, worded by each
    // browser in its own way, and with a `DOMException` when it was aborted.
    if (error instanceof TypeError) error.name = ServerUnreachableErrorName;
    throw error;
  }
}

/**
 * Send a request and parse the JSON body. Every non-OK response is thrown
 * whole through `errorFromResponse`: an envelope surfaces as
 * `APIRequestError` with its `code`, `hint` and `details`, and anything else
 * as a plain status error — never a fabricated code.
 */
async function request<T>(
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  const response = await send(path, options);
  if (!response.ok) {
    throw await errorFromResponse(response);
  }
  return (await response.json()) as T;
}

function postJSON<T>(path: string, body: unknown): Promise<T> {
  return request<T>(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

/**
 * Translate a run spec into the API request body.
 *
 * `experimental` and `allow_unconfirmed` are omitted unless the spec sets
 * them, so a run that needs no acknowledgement never carries one — matching
 * the `omitempty` on the Go struct rather than sending an explicit `false`.
 * The facade fields go only with the facade mode: the server refuses them
 * with any other, as `aconiq run` refuses `--facade-building` without it.
 */
export function buildCreateRunRequest(spec: RunSpec): CreateRunRequest {
  const facade =
    spec.receiverMode === "facade" && spec.facade !== undefined
      ? {
          facade_buildings: spec.facade.buildings,
          facade_spacing_m: spec.facade.spacingM,
          ...(spec.facade.includeCourtyard
            ? { facade_include_courtyard: true }
            : {}),
        }
      : {};
  return {
    standard_id: spec.standardId,
    standard_version: spec.version,
    standard_profile: spec.profile,
    receiver_mode: spec.receiverMode,
    params: spec.params,
    ...facade,
    ...(spec.allowUnconfirmed === true ? { allow_unconfirmed: true } : {}),
    ...(spec.experimental === true ? { experimental: true } : {}),
  };
}

/**
 * The data of a `project_status` event, or `null` for one that is not JSON or
 * not the shape the server sends. A malformed event is dropped rather than
 * thrown: the stream is an accelerator for what the runs list would poll
 * anyway, and one bad frame must not take it down.
 */
export function parseProjectStatusEvent(
  data: string,
): ProjectStatusEvent | null {
  let value: unknown;
  try {
    value = JSON.parse(data);
  } catch {
    return null;
  }
  if (typeof value !== "object" || value === null) return null;
  const record = value as Record<string, unknown>;
  if (record.project_available === true) {
    return typeof record.project === "object" && record.project !== null
      ? (value as ProjectStatusEvent)
      : null;
  }
  if (record.project_available === false) {
    return typeof record.error === "object" && record.error !== null
      ? (value as ProjectStatusEvent)
      : null;
  }
  return null;
}

function terrainUnavailable(): Error {
  return new Error(
    "The terrain of a project is imported with `aconiq import --terrain`",
  );
}

export const httpBackend: Backend = {
  capabilities: {
    kind: "http",
    canExport: false,
    runsAgainstSavedModel: true,
    runsChangeExternally: true,
    // The API deletes the run directory but keeps export bundles on disk and
    // names them in `retained_paths` — a bundle may already have been
    // delivered.
    exportsOutliveRunDelete: true,
    // `POST /api/v1/transform` projects a batch server-side, so API mode has a
    // projector without loading the 4 MB kernel it never otherwise needs.
    canReprojectForDisplay: true,
    // `startRun` is pending only until the server answers 202, so there is
    // nothing for the dialog's Cancel to stop. The run it started is stopped
    // from its own panel, through `cancelRun`.
    runsAreCancellable: false,
    // `POST /api/v1/runs/{id}/cancel` interrupts the process computing it.
    canCancelRunningRun: true,
    // `POST /api/v1/import/lgln` downloads, parses and caches the tiles.
    canImportLGLN: true,
    // `POST /api/v1/import/terrain` could, and no page asks it yet.
    canImportTerrain: false,
    // `GET /api/v1/events`, read with `fetch` so the token header goes with it.
    streamsProjectEvents: true,
  },

  getHealth() {
    return request<HealthResponse>("/api/v1/health");
  },

  async getProjectStatus() {
    const response = await send("/api/v1/project/status");
    if (response.ok) {
      return (await response.json()) as ProjectStatusResponse;
    }
    // A `not_found` envelope means no project is initialised: a state the
    // welcome page renders, not a failure. Any other 404 — an HTML page from
    // a wrong base URL, an older server without the route — is one.
    if (response.status === 404) {
      const envelope = parseErrorEnvelope(
        await response
          .clone()
          .json()
          .catch(() => null),
      );
      if (envelope?.code === ERROR_CODE_NOT_FOUND) {
        return null;
      }
    }
    throw await errorFromResponse(response);
  },

  getStandards() {
    return request<StandardDescriptor[]>("/api/v1/standards");
  },

  getRuns() {
    return request<RunSummary[]>("/api/v1/runs");
  },

  // Every id in a path is escaped, `deleteRun` included. Ids are server-minted
  // today, so one holding `/`, `?` or `#` is latent rather than live — but
  // three of these five used to interpolate raw, which meant two methods could
  // build different URLs for the same artifact and only one of them would find
  // it.
  getRunLog(runId) {
    return request<RunLog>(`/api/v1/runs/${encodeURIComponent(runId)}/log`);
  },

  getArtifactContent<T>(artifactId: string) {
    return request<T>(
      `/api/v1/artifacts/${encodeURIComponent(artifactId)}/content`,
    );
  },

  async getArtifactBytes(artifactId: string) {
    // Deliberately not `request`: its unconditional `.json()` is the very bug
    // this method exists to avoid, and a raster binary — headerless float64,
    // as `results.SaveRaster` writes it — dies on it with a SyntaxError that
    // names nothing. Routing this through the shared helper again would
    // reintroduce that parse quietly, so the fetch stays here in the open.
    // The refusal path is still `errorFromResponse`, so a 404 surfaces as the
    // same envelope every other call throws.
    const response = await send(
      `/api/v1/artifacts/${encodeURIComponent(artifactId)}/content`,
      // The default Accept says `application/json`, which is the one thing
      // this response is not.
      { headers: { Accept: "application/octet-stream" } },
    );
    if (!response.ok) {
      throw await errorFromResponse(response);
    }
    return await response.arrayBuffer();
  },

  async getRunContours(runId, options) {
    const query = new URLSearchParams({ crs: options.crs });
    if (options.interval !== undefined) {
      // Omitted rather than sent as an empty string: the route reads an empty
      // `interval` as "use the default", but sending one would mean the client
      // had an opinion it does not have.
      query.set("interval", String(options.interval));
    }

    return request<RunContours>(
      `/api/v1/runs/${encodeURIComponent(runId)}/contours?${query.toString()}`,
    );
  },

  async getArtifactBlob(artifactId) {
    const response = await send(
      `/api/v1/artifacts/${encodeURIComponent(artifactId)}/content`,
      // Whatever the artifact is; the default Accept asks for JSON.
      { headers: { Accept: "*/*" } },
    );
    if (!response.ok) {
      throw await errorFromResponse(response);
    }
    return await response.blob();
  },

  importFromOSM(req: OsmImportRequest) {
    return postJSON<GeoJSONFeatureCollection>("/api/v1/import/osm", req);
  },

  getTerrain() {
    return Promise.reject(terrainUnavailable());
  },

  importTerrain() {
    return Promise.reject(terrainUnavailable());
  },

  removeTerrain() {
    return Promise.reject(terrainUnavailable());
  },

  importFromLGLN(req: LglnImportRequest) {
    // The four numbers and nothing else, whatever the caller's object holds —
    // an `OsmImportRequest` is assignable here and would otherwise carry its
    // Overpass endpoint to a route that has no use for it.
    const body: LglnImportRequest = {
      south: req.south,
      west: req.west,
      north: req.north,
      east: req.east,
    };
    return postJSON<LglnImportResponse>("/api/v1/import/lgln", body);
  },

  startRun(spec) {
    // 202 with the run, normally still `running`: the server computes it in
    // the background and the request ends as soon as the run's row exists.
    // So this resolves in milliseconds, a reload no longer kills the run, and
    // the run is followed through `getRuns`, whose summaries carry its
    // `progress`. A refusal the run command makes up front is still a 400.
    return postJSON<RunSummary>("/api/v1/runs", buildCreateRunRequest(spec));
  },

  estimateRun(spec, signal) {
    // The same body a run takes, so the server prices exactly the run this
    // spec would start. Aborting closes the request, and the server
    // interrupts the probe it started for it.
    return request<RunEstimate>("/api/v1/runs/estimate", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(buildCreateRunRequest(spec)),
      ...(signal === undefined ? {} : { signal }),
    });
  },

  cancelRun(runId) {
    // No body: the id is the whole request. `request` still sends the client
    // header every state-changing request needs.
    return request<RunSummary>(
      `/api/v1/runs/${encodeURIComponent(runId)}/cancel`,
      { method: "POST" },
    );
  },

  createExport() {
    // The page never offers the button (`canExport` is false); the method
    // still exists so the interface has no mode-specific hole.
    return Promise.reject(
      new Error(
        "Export generation from the UI is not available in API mode; run `aconiq export` instead",
      ),
    );
  },

  async deleteRun(runId) {
    // 200 with a body rather than 204, so the UI can say the bundle was kept —
    // and because `request` always parses JSON.
    const response = await request<DeleteRunResponse>(
      `/api/v1/runs/${encodeURIComponent(runId)}`,
      { method: "DELETE" },
    );
    return { runId: response.run_id, retainedPaths: response.retained_paths };
  },

  async getModel(crs) {
    const response = await send(`/api/v1/model?crs=${encodeURIComponent(crs)}`);
    if (response.ok) {
      return (await response.json()) as ModelResponse;
    }
    // Only `model_not_found` is an answer rather than a failure: the project
    // loaded and holds no model yet. A `not_found` means the project itself
    // is gone, which is a different thing and is thrown — as is any other
    // 404, such as an older server without the route.
    if (response.status === 404) {
      const envelope = parseErrorEnvelope(
        await response
          .clone()
          .json()
          .catch(() => null),
      );
      if (envelope?.code === ERROR_CODE_MODEL_NOT_FOUND) {
        return null;
      }
    }
    throw await errorFromResponse(response);
  },

  transformCoordinates(req) {
    // The same projection the WASM kernel runs in browser mode and `aconiq run`
    // runs on the CLI — `internal/geo/crstransform`, reached over the wire here
    // rather than in process. The frontend grows no second transverse-Mercator
    // implementation and cannot resolve a zone the CLI would not.
    return postJSON<TransformResponse>("/api/v1/transform", req);
  },

  facadeElevation(req) {
    // A pure function of its body, like the transform: the server unfolds the
    // model the map holds, saved or not, through the code the kernel calls.
    return postJSON<FacadeElevationResponse>("/api/v1/facades/elevation", req);
  },

  placeWindow(req) {
    return postJSON<PlaceWindowResponse>("/api/v1/facades/window", req);
  },

  splitRoad(req) {
    return postJSON<SplitRoadResponse>("/api/v1/sources/split-road", req);
  },

  async reviewSources(req) {
    // A pure function of its body like the split: the server answers from the
    // code the kernel's `reviewSources` calls, with its own registry. Only its
    // 400 is the run's refusal; a 503, another envelope or a network failure
    // is a failure to ask, and is passed on as it came.
    try {
      return await postJSON<ReviewSourcesResponse>(
        "/api/v1/sources/review",
        req,
      );
    } catch (error) {
      if (asAPIRequestError(error)?.code === ERROR_CODE_BAD_REQUEST) {
        throw new SourceReviewRefusal((error as Error).message);
      }
      throw error;
    }
  },

  rectifyFacade(req) {
    return postJSON<Rectification>("/api/v1/facades/rectify", req);
  },

  subscribeProjectEvents(listener) {
    return openEventStream(
      {
        url: apiURL("/api/v1/events"),
        // The headers every request carries — the token among them, which is
        // the reason this is not an `EventSource` (see `event-stream.ts`).
        headers: apiHeaders({ Accept: "text/event-stream" }),
      },
      {
        onEvent(event) {
          if (event.event !== "project_status") return;
          const status = parseProjectStatusEvent(event.data);
          if (status !== null) listener.onProjectStatus(status);
        },
        onConnectionChange: listener.onConnectionChange,
      },
    );
  },

  async saveModel(req) {
    const saved = await postJSON<ModelSaveResponse>("/api/v1/model", req);
    // The hash is the server's receipt for the bytes it just wrote. Kept, not
    // discarded: it is what lets the next startup ask "is my draft still the
    // project's model?" without fetching anything.
    return {
      featureCount: saved.feature_count,
      warnings: saved.warnings,
      hash: saved.hash,
    };
  },
};
