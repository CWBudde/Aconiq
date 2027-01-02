import { afterEach, describe, expect, it, vi } from "vitest";
import {
  APIRequestError,
  ERROR_CODE_EXPORT_INSIDE_RUN,
  ERROR_CODE_NOT_FOUND,
  asAPIRequestError,
  isServerUnreachable,
  isSourceReviewRefusal,
  isTransformRefusal,
} from "./api-error";
import type {
  ModelResponse,
  ModelSaveRequest,
  ModelSaveResponse,
} from "./client";
import { CLIENT_HEADER_NAME } from "./client";
import { httpBackend, parseProjectStatusEvent } from "./http-backend";
import { apiURL } from "./mode";

/**
 * Every refusal the local API sends is an envelope, and the envelope is what a
 * page needs to explain the refusal. These pin that the HTTP backend never
 * collapses one into a bare message — for the reads and the writes alike —
 * and that a non-envelope failure still surfaces as a status error rather
 * than a fabricated code.
 */

type FetchMock = ReturnType<typeof vi.fn<typeof fetch>>;

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function envelope(code: string, message: string, hint?: string): unknown {
  return { error: { code, message, ...(hint === undefined ? {} : { hint }) } };
}

function stubFetch(response: Response): FetchMock {
  const mock = vi.fn<typeof fetch>().mockResolvedValue(response);
  vi.stubGlobal("fetch", mock);
  return mock;
}

/** The request `fetch` was called with, as `[url, init]`. */
function requestOf(mock: FetchMock): [string, RequestInit] {
  const call = mock.mock.calls[0];
  if (call === undefined) throw new Error("fetch was not called");
  const [input, init] = call;
  const url =
    typeof input === "string"
      ? input
      : input instanceof URL
        ? input.href
        : input.url;
  return [url, init ?? {}];
}

function headersOf(init: RequestInit): Record<string, string> {
  const headers = init.headers;
  if (headers === undefined || Array.isArray(headers)) {
    throw new Error("expected a headers record");
  }
  if (headers instanceof Headers) {
    return Object.fromEntries(headers.entries());
  }
  return headers;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("httpBackend capabilities", () => {
  it("cannot export from the UI and runs against the saved model", () => {
    expect(httpBackend.capabilities).toEqual({
      kind: "http",
      canExport: false,
      runsAgainstSavedModel: true,
      runsChangeExternally: true,
      exportsOutliveRunDelete: true,
      // `POST /api/v1/transform` projects server-side, so the map can draw a
      // model stored in a projected CRS without the 4 MB kernel.
      canReprojectForDisplay: true,
      projectionLimitMs: 30_000,
      // `startRun` resolves on the 202, so the dialog has nothing in flight
      // to stop; the run it started is stopped from its panel instead.
      runsAreCancellable: false,
      canCancelRunningRun: true,
      // The server downloads, parses and caches the LoD2 tiles.
      canImportLGLN: true,
      canImportTerrain: false,
      // `GET /api/v1/events`, read with fetch so the token header goes too.
      streamsProjectEvents: true,
    });
  });
});

describe("httpBackend.subscribeProjectEvents", () => {
  it("reads /api/v1/events with the headers every request carries, and passes on project_status only", async () => {
    const encoder = new TextEncoder();
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(
          encoder.encode(
            "retry: 3000\n\n" +
              'event: heartbeat\ndata: {"time":"2026-01-01T00:00:00Z"}\n\n' +
              "event: project_status\ndata: not json\n\n" +
              'event: project_status\ndata: {"time":"t","project_available":false,"error":{"code":"not_found","message":"no project"}}\n\n',
          ),
        );
      },
    });
    const fetchMock = stubFetch(
      new Response(body, {
        status: 200,
        headers: { "Content-Type": "text/event-stream" },
      }),
    );

    const statuses: unknown[] = [];
    const connection: boolean[] = [];
    const close = httpBackend.subscribeProjectEvents({
      onProjectStatus: (event) => statuses.push(event),
      onConnectionChange: (connected) => connection.push(connected),
    });
    await vi.waitFor(() => {
      expect(statuses).toHaveLength(1);
    });
    close();

    const [url, init] = requestOf(fetchMock);
    // The token, when there is one, travels in a header like everywhere
    // else — never in the URL, where logs and history would keep it.
    expect(url).toBe(apiURL("/api/v1/events"));
    expect(headersOf(init)[CLIENT_HEADER_NAME]).toBe("aconiq-web");
    expect(headersOf(init).Accept).toBe("text/event-stream");
    expect(statuses).toEqual([
      {
        time: "t",
        project_available: false,
        error: { code: "not_found", message: "no project" },
      },
    ]);
    expect(connection[0]).toBe(true);
  });
});

describe("parseProjectStatusEvent", () => {
  it("accepts both shapes the server sends and drops anything else", () => {
    expect(
      parseProjectStatusEvent(
        '{"time":"t","project_available":true,"project":{"project_id":"p"}}',
      ),
    ).toEqual({
      time: "t",
      project_available: true,
      project: { project_id: "p" },
    });
    expect(parseProjectStatusEvent("not json")).toBeNull();
    expect(parseProjectStatusEvent("null")).toBeNull();
    expect(parseProjectStatusEvent('{"project_available":true}')).toBeNull();
    expect(parseProjectStatusEvent('{"project_available":false}')).toBeNull();
    expect(parseProjectStatusEvent('{"time":"t"}')).toBeNull();
  });
});

describe("httpBackend.importFromLGLN", () => {
  it("posts the flat box the OSM import posts, and nothing else", async () => {
    const answer = {
      type: "FeatureCollection",
      features: [],
      tiles: [{ id: "32_550_5803", date: "2024-05-01" }],
      attribution: "© LGLN",
      skipped: {},
    };
    const mock = stubFetch(jsonResponse(answer));

    // An OSM request is assignable to the LGLN one; its endpoint must not
    // travel.
    const osmShaped = {
      south: 52.37,
      west: 9.73,
      north: 52.38,
      east: 9.74,
      overpass_endpoint: "https://overpass.example/api",
    };
    const result = await httpBackend.importFromLGLN(osmShaped);

    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/import/lgln"));
    expect(init.method).toBe("POST");
    const headers = headersOf(init);
    expect(headers["Content-Type"]).toBe("application/json");
    expect(headers[CLIENT_HEADER_NAME]).toBeDefined();
    expect(JSON.parse(init.body as string)).toEqual({
      south: 52.37,
      west: 9.73,
      north: 52.38,
      east: 9.74,
    });
    expect(result).toEqual(answer);
  });

  it("keeps the envelope of a refusal", async () => {
    stubFetch(
      jsonResponse(
        envelope("lgln_too_many_tiles", "bbox covers 12 tiles, limit is 9"),
        400,
      ),
    );

    const error = await httpBackend
      .importFromLGLN({ south: 52, west: 9, north: 52.1, east: 9.2 })
      .catch((e: unknown) => e);

    expect(asAPIRequestError(error)?.code).toBe("lgln_too_many_tiles");
  });
});

describe("httpBackend.facadeElevation", () => {
  it("posts the model to the elevation endpoint and returns what it answers", async () => {
    const answer = {
      building_ref: "house",
      height_m: 9,
      slab_heights_m: [3, 6, 9],
      slab_height_source: "assumed",
      facades: [],
      detached: [],
      findings: [],
    };
    const mock = stubFetch(jsonResponse(answer));
    const req = {
      crs: "EPSG:25832",
      model: { type: "FeatureCollection", features: [] },
      building: "house",
    };

    const result = await httpBackend.facadeElevation(req);

    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/facades/elevation"));
    expect(init.method).toBe("POST");
    expect(headersOf(init)[CLIENT_HEADER_NAME]).toBeDefined();
    expect(init.body).toBe(JSON.stringify(req));
    expect(result).toEqual(answer);
  });

  it("surfaces a refusal in the server's words", async () => {
    stubFetch(
      jsonResponse(
        envelope("bad_request", 'building "shed" is not in the model'),
        400,
      ),
    );

    const error = await httpBackend
      .facadeElevation({ crs: "EPSG:25832", model: {}, building: "shed" })
      .then(
        () => undefined,
        (caught: unknown) => caught,
      );

    expect(asAPIRequestError(error)?.message).toContain("not in the model");
  });
});

describe("httpBackend.placeWindow", () => {
  it("posts the placement to the window endpoint and returns the feature", async () => {
    const answer = {
      feature: {
        type: "Feature",
        id: "w1",
        properties: { kind: "window" },
        geometry: { type: "Point", coordinates: [1, 2] },
      },
    };
    const mock = stubFetch(jsonResponse(answer));
    const req = {
      crs: "EPSG:25832",
      model: { type: "FeatureCollection", features: [] },
      window: {
        id: "w1",
        building_ref: "house",
        part: 0,
        ring: 0,
        edge: 0,
        window: { u_m: 1, sill_z_m: 1, width_m: 1, height_m: 1 },
        sensitive: false,
      },
    };

    const result = await httpBackend.placeWindow(req);

    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/facades/window"));
    expect(init.method).toBe("POST");
    expect(init.body).toBe(JSON.stringify(req));
    expect(result).toEqual(answer);
  });
});

describe("httpBackend.splitRoad", () => {
  it("posts the road to the split endpoint and returns both halves", async () => {
    const answer = {
      features: [
        {
          type: "Feature",
          id: "road-1-forward",
          properties: { kind: "source", lane_count: 2 },
          geometry: {
            type: "LineString",
            coordinates: [
              [0, -1.75],
              [10, -1.75],
            ],
          },
        },
        {
          type: "Feature",
          id: "road-1-backward",
          properties: { kind: "source", lane_count: 1 },
          geometry: {
            type: "LineString",
            coordinates: [
              [10, 1.75],
              [0, 1.75],
            ],
          },
        },
      ],
    };
    const mock = stubFetch(jsonResponse(answer));
    const req = {
      crs: "EPSG:25832",
      feature: { type: "Feature", id: "road-1" },
      forward_lanes: 2,
      backward_lanes: 1,
      forward_share: 0.6,
    };

    const result = await httpBackend.splitRoad(req);

    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/sources/split-road"));
    expect(init.method).toBe("POST");
    expect(init.body).toBe(JSON.stringify(req));
    expect(result).toEqual(answer);
  });
});

describe("httpBackend.reviewSources", () => {
  it("posts the sources to the review endpoint and returns its answer", async () => {
    const answer = {
      excluded_ids: [],
      left_out_ids: ["traced-road"],
      proposed_count: 0,
      left_out_proposed_count: 1,
      rejected_count: 0,
      metadata: {},
    };
    const mock = stubFetch(jsonResponse(answer));
    const req = {
      crs: "EPSG:4326",
      model: { type: "FeatureCollection", features: [] },
      standard_id: "schall03",
      params: { schall03_engine: "auto" },
      allow_unconfirmed: true,
    };

    const result = await httpBackend.reviewSources(req);

    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/sources/review"));
    expect(init.method).toBe("POST");
    expect(init.body).toBe(JSON.stringify(req));
    expect(result).toEqual(answer);
  });

  const reviewRequest = {
    crs: "EPSG:4326",
    model: { type: "FeatureCollection", features: [] },
    standard_id: "rls19-road",
    allow_unconfirmed: true,
  };

  it("rejects with the run's refusal on a 400 bad_request, in its words", async () => {
    const refusal =
      'sources: run.sources: source feature "tram-street" carries road data ("highway") and rail data ("railway")';
    stubFetch(jsonResponse(envelope("bad_request", refusal), 400));

    const error: unknown = await httpBackend
      .reviewSources(reviewRequest)
      .catch((cause: unknown) => cause);

    expect(isSourceReviewRefusal(error)).toBe(true);
    expect((error as Error).message).toBe(refusal);
  });

  it("does not read a server or network failure as the run's refusal", async () => {
    stubFetch(
      jsonResponse(
        envelope("standards_unavailable", "standards registry not configured"),
        503,
      ),
    );
    const unavailable: unknown = await httpBackend
      .reviewSources(reviewRequest)
      .catch((cause: unknown) => cause);
    expect(unavailable).toBeInstanceOf(Error);
    expect(isSourceReviewRefusal(unavailable)).toBe(false);

    vi.stubGlobal(
      "fetch",
      vi.fn<typeof fetch>().mockRejectedValue(new TypeError("Failed to fetch")),
    );
    const offline: unknown = await httpBackend
      .reviewSources(reviewRequest)
      .catch((cause: unknown) => cause);
    expect(offline).toBeInstanceOf(Error);
    expect(isSourceReviewRefusal(offline)).toBe(false);
  });
});

describe("httpBackend.rectifyFacade", () => {
  it("posts the point pairs, and nothing else, to the rectify endpoint", async () => {
    const answer = {
      matrix: [1, 0, 0, 0, 1, 0, 0, 0, 1],
      inverse: [1, 0, 0, 0, 1, 0, 0, 0, 1],
    };
    const mock = stubFetch(jsonResponse(answer));
    const req = {
      image_points: [
        [0, 10],
        [10, 10],
        [10, 0],
        [0, 0],
      ] as [number, number][],
      facade_points: [
        [0, 0],
        [10, 0],
        [10, 10],
        [0, 10],
      ] as [number, number][],
    };

    const result = await httpBackend.rectifyFacade(req);

    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/facades/rectify"));
    expect(init.method).toBe("POST");
    expect(init.body).toBe(JSON.stringify(req));
    expect(result).toEqual(answer);
  });
});

describe("httpBackend.transformCoordinates", () => {
  it("posts the flat batch to the transform endpoint and returns what it answers", async () => {
    const mock = stubFetch(
      jsonResponse({
        source_crs: "EPSG:25832",
        target_crs: "EPSG:4326",
        applied: true,
        coordinates: [10.0, 50.9],
      }),
    );

    const result = await httpBackend.transformCoordinates({
      source_crs: "EPSG:25832",
      target_crs: "EPSG:4326",
      coordinates: [667000, 5644000],
    });

    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/transform"));
    expect(init.method).toBe("POST");

    const headers = headersOf(init);
    expect(headers["Content-Type"]).toBe("application/json");
    // POST is state-changing to the server's middleware even though this
    // endpoint writes nothing, so the preflight proof still has to travel.
    expect(headers[CLIENT_HEADER_NAME]).toBeDefined();

    // The batch goes over flat and interleaved, as the kernel takes it.
    expect(init.body).toBe(
      JSON.stringify({
        source_crs: "EPSG:25832",
        target_crs: "EPSG:4326",
        coordinates: [667000, 5644000],
      }),
    );

    expect(result).toEqual({
      source_crs: "EPSG:25832",
      target_crs: "EPSG:4326",
      applied: true,
      coordinates: [10.0, 50.9],
    });
  });

  it("surfaces a refused projection as an envelope rather than a bare message", async () => {
    stubFetch(
      jsonResponse(
        envelope(
          "crs_not_projectable",
          "project CRS EPSG:4326 is geographic, so the model has to be projected before levels can be computed: longitude -120.000000 falls outside ETRS89 / UTM zones 31 to 34",
          "only ETRS89 / UTM zones 31 to 34 are supported",
        ),
        400,
      ),
    );

    const error = await httpBackend
      .transformCoordinates({
        source_crs: "EPSG:4326",
        target_crs: "auto",
        coordinates: [-120.0, 37.0],
      })
      .then(
        () => undefined,
        (caught: unknown) => caught,
      );

    const apiError = asAPIRequestError(error);
    expect(apiError?.code).toBe("crs_not_projectable");
    // The projector's own wording reaches the page: the same sentence
    // `aconiq run` prints for the same site.
    expect(apiError?.message).toContain("is geographic");
    expect(apiError?.hint).toContain("zones 31 to 34");
    expect(isTransformRefusal(error)).toBe(true);
  });

  it("does not read a failure to ask as a refused projection", async () => {
    const ask = () =>
      httpBackend
        .transformCoordinates({
          source_crs: "EPSG:25832",
          target_crs: "EPSG:4326",
          coordinates: [550000, 5800000],
        })
        .then(
          () => undefined,
          (caught: unknown) => caught,
        );

    stubFetch(jsonResponse(envelope("internal_error", "restarting"), 500));
    expect(isTransformRefusal(await ask())).toBe(false);

    vi.stubGlobal("fetch", () =>
      Promise.reject(new TypeError("Failed to fetch")),
    );
    expect(isTransformRefusal(await ask())).toBe(false);
  });
});

describe("a server that cannot be reached", () => {
  const caught = (work: Promise<unknown>) =>
    work.then(
      () => undefined,
      (error: unknown) => error,
    );

  it("is named as such, and keeps the browser's own error", async () => {
    const error = new TypeError("NetworkError when attempting to fetch");
    vi.stubGlobal("fetch", () => Promise.reject(error));
    const seen = await caught(httpBackend.getHealth());
    expect(seen).toBe(error);
    expect(isServerUnreachable(seen)).toBe(true);
    expect(error.message).toBe("NetworkError when attempting to fetch");
  });

  it("is not one whose request was aborted", async () => {
    vi.stubGlobal("fetch", (_: string, { signal }: RequestInit) =>
      Promise.reject(signal?.reason as Error),
    );
    const controller = new AbortController();
    controller.abort();
    const seen = await caught(
      httpBackend.estimateRun(
        {
          standardId: "rls19-road",
          version: "2019",
          profile: "default",
          receiverMode: "auto-grid",
          params: {},
        },
        controller.signal,
      ),
    );
    expect(seen).toMatchObject({ name: "AbortError" });
    expect(isServerUnreachable(seen)).toBe(false);
  });

  it("is not one that answered, nor a mistake in the app", async () => {
    stubFetch(jsonResponse(envelope("internal_error", "restarting"), 500));
    expect(isServerUnreachable(await caught(httpBackend.getHealth()))).toBe(
      false,
    );
    vi.stubGlobal("fetch", () => Promise.resolve(undefined));
    const mistake = await caught(httpBackend.getHealth());
    expect(mistake).toBeInstanceOf(TypeError);
    expect(isServerUnreachable(mistake)).toBe(false);
  });
});

describe("httpBackend.startRun", () => {
  it("resolves on the 202 with the run still running, progress and all", async () => {
    // The server answers as soon as the run's row exists; the computation is
    // its own business from there, and a reload no longer reaches it.
    const accepted = {
      id: "run-abc",
      scenario_id: "default",
      standard_id: "rls19-road",
      version: "2019",
      status: "running",
      started_at: "2026-10-13T12:00:00Z",
      finished_at: "2026-10-13T12:00:00Z",
      log_path: ".noise/runs/run-abc/run.log",
      artifacts: [],
      progress: {
        done: 0,
        total: 130,
        started_at: "2026-10-13T12:00:01Z",
        updated_at: "2026-10-13T12:00:01Z",
      },
    };
    const mock = stubFetch(jsonResponse(accepted, 202));

    const run = await httpBackend.startRun({
      standardId: "rls19-road",
      version: "2019",
      profile: "default",
      params: {},
      receiverMode: "auto-grid",
    });

    expect(run.status).toBe("running");
    expect(run.progress?.total).toBe(130);
    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/runs"));
    expect(init.method).toBe("POST");
  });
});

describe("httpBackend.estimateRun", () => {
  it("posts the run's own body to the estimate route, with the signal", async () => {
    const estimate = {
      available: true,
      standard_id: "rls19-road",
      wall_s: { low: 360, estimate: 420, high: 540 },
    };
    const mock = stubFetch(jsonResponse(estimate, 200));
    const controller = new AbortController();

    const got = await httpBackend.estimateRun(
      {
        standardId: "rls19-road",
        version: "2019",
        profile: "default",
        params: { grid_resolution_m: "20" },
        receiverMode: "auto-grid",
      },
      controller.signal,
    );

    expect(got.wall_s?.estimate).toBe(420);
    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/runs/estimate"));
    expect(init.method).toBe("POST");
    expect(init.signal).toBe(controller.signal);
    expect(JSON.parse(init.body as string)).toEqual({
      standard_id: "rls19-road",
      standard_version: "2019",
      standard_profile: "default",
      receiver_mode: "auto-grid",
      params: { grid_resolution_m: "20" },
    });
  });
});

describe("httpBackend.cancelRun", () => {
  it("posts to the run's cancel route with the client header and no body", async () => {
    const mock = stubFetch(
      jsonResponse({ id: "run/1", status: "running", artifacts: [] }, 202),
    );

    const run = await httpBackend.cancelRun("run/1");

    expect(run.status).toBe("running");
    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/runs/run%2F1/cancel"));
    expect(init.method).toBe("POST");
    expect(init.body).toBeUndefined();
    expect(headersOf(init)[CLIENT_HEADER_NAME]).toBeTruthy();
  });

  it("keeps the envelope of a refusal", async () => {
    stubFetch(
      jsonResponse(
        envelope(
          "run_not_owned",
          'run "run-1" was not started by this server',
          "Stop it where it was started.",
        ),
        409,
      ),
    );

    const error = await httpBackend.cancelRun("run-1").catch((e: unknown) => e);

    expect(asAPIRequestError(error)?.code).toBe("run_not_owned");
    expect(asAPIRequestError(error)?.hint).toBe(
      "Stop it where it was started.",
    );
  });
});

describe("httpBackend.deleteRun", () => {
  it("sends DELETE to the run resource and reports what was kept", async () => {
    const mock = stubFetch(
      jsonResponse({
        run_id: "run-0007",
        removed_paths: [".noise/runs/run-0007"],
        retained_paths: [".noise/exports/run-0007-bundle.json"],
      }),
    );

    const result = await httpBackend.deleteRun("run-0007");

    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/runs/run-0007"));
    expect(init.method).toBe("DELETE");
    // The guard on state-changing methods
    // (backend/internal/api/httpv1/security.go) rejects a request without it.
    expect(headersOf(init)).toHaveProperty(CLIENT_HEADER_NAME);
    // `removed_paths` is deliberately not carried into the UI: it has no
    // meaning in browser mode, and a `[]` there would be a small lie.
    expect(result).toEqual({
      runId: "run-0007",
      retainedPaths: [".noise/exports/run-0007-bundle.json"],
    });
  });

  it("escapes an id that would otherwise change the path", async () => {
    const mock = stubFetch(
      jsonResponse({ run_id: "a/b", removed_paths: [], retained_paths: [] }),
    );

    await httpBackend.deleteRun("a/b");

    expect(requestOf(mock)[0]).toBe(apiURL("/api/v1/runs/a%2Fb"));
  });

  it("keeps the envelope of a refusal", async () => {
    stubFetch(
      jsonResponse(
        envelope(
          ERROR_CODE_EXPORT_INSIDE_RUN,
          "export bundle lives inside the run directory",
          "Move the export bundle out of .noise/runs/, then delete the run.",
        ),
        409,
      ),
    );

    const error = await httpBackend
      .deleteRun("run-0007")
      .catch((e: unknown) => e);
    const apiError = asAPIRequestError(error);

    expect(apiError?.code).toBe(ERROR_CODE_EXPORT_INSIDE_RUN);
    expect(apiError?.hint).toContain("Move the export bundle out");
  });
});

describe("httpBackend error handling", () => {
  it("keeps the envelope of a refused read", async () => {
    stubFetch(
      jsonResponse(
        envelope(ERROR_CODE_NOT_FOUND, "no project here", "Run aconiq init."),
        404,
      ),
    );

    const error = await httpBackend.getRuns().catch((e: unknown) => e);
    const apiError = asAPIRequestError(error);

    expect(apiError).toBeInstanceOf(APIRequestError);
    expect(apiError?.code).toBe(ERROR_CODE_NOT_FOUND);
    expect(apiError?.hint).toBe("Run aconiq init.");
    expect(apiError?.message).toBe("no project here");
  });

  it("keeps the envelope of a refused OSM import", async () => {
    stubFetch(
      jsonResponse(
        envelope("bbox_too_large", "bounding box exceeds the limit"),
        400,
      ),
    );

    const error = await httpBackend
      .importFromOSM({ south: 1, west: 2, north: 3, east: 4 })
      .catch((e: unknown) => e);
    const apiError = asAPIRequestError(error);

    expect(apiError).toBeInstanceOf(APIRequestError);
    expect(apiError?.code).toBe("bbox_too_large");
    expect(apiError?.message).toBe("bounding box exceeds the limit");
  });

  it("reports the status for a failure that is not an envelope", async () => {
    stubFetch(new Response("<html>gateway</html>", { status: 500 }));

    const error = await httpBackend.getRuns().catch((e: unknown) => e);

    expect(error).toBeInstanceOf(Error);
    expect(asAPIRequestError(error)).toBeNull();
    expect((error as Error).message).toBe("Request failed: 500");
  });
});

describe("httpBackend.getProjectStatus", () => {
  it("reads a not_found envelope as no project", async () => {
    stubFetch(
      jsonResponse(envelope(ERROR_CODE_NOT_FOUND, "no project here"), 404),
    );

    await expect(httpBackend.getProjectStatus()).resolves.toBeNull();
  });

  it("throws for a 404 that is not the API's envelope", async () => {
    // A wrong base-URL override or an older server without the route answers
    // 404 too; neither means "no project yet".
    stubFetch(new Response("<html>not found</html>", { status: 404 }));

    await expect(httpBackend.getProjectStatus()).rejects.toThrow(
      "Request failed: 404",
    );
  });

  it("throws for a 404 envelope with another code", async () => {
    stubFetch(jsonResponse(envelope("route_missing", "no such route"), 404));

    const error = await httpBackend.getProjectStatus().catch((e: unknown) => e);

    expect(asAPIRequestError(error)?.code).toBe("route_missing");
  });

  it("throws for any other failure", async () => {
    stubFetch(new Response("boom", { status: 500 }));

    await expect(httpBackend.getProjectStatus()).rejects.toThrow(
      "Request failed: 500",
    );
  });
});

describe("httpBackend.saveModel", () => {
  const request: ModelSaveRequest = {
    crs: "EPSG:4326",
    model: { type: "FeatureCollection", features: [] },
  };
  const saved: ModelSaveResponse = {
    normalized_path: ".noise/model/normalized.geojson",
    dump_path: ".noise/model/dump.json",
    validation_report_path: ".noise/model/validation-report.json",
    feature_count: 3,
    // The receipt the server returns for what it just wrote. It is stored
    // beside the draft, so a restored draft can prove it equals the project
    // by comparing strings rather than fetching the model.
    hash: "78179c43f885b7df906afef9613af46caa688bc66f4af97633f62ea4299a688e",
    warnings: [{ code: "short_segment", message: "segment under 1 m" }],
  };

  it("posts the model as JSON with the client header and maps the response", async () => {
    const fetchMock = stubFetch(jsonResponse(saved, 201));

    const response = await httpBackend.saveModel(request);

    const [url, init] = requestOf(fetchMock);
    expect(url).toBe(apiURL("/api/v1/model"));
    expect(init.method).toBe("POST");
    expect(init.body).toBe(JSON.stringify(request));
    const headers = headersOf(init);
    expect(headers["Content-Type"]).toBe("application/json");
    expect(headers[CLIENT_HEADER_NAME]).toBe("aconiq-web");
    expect(response).toEqual({
      featureCount: 3,
      warnings: [{ code: "short_segment", message: "segment under 1 m" }],
      hash: saved.hash,
    });
  });

  it("keeps the validation findings of a refused model", async () => {
    stubFetch(
      jsonResponse(
        {
          error: {
            code: "model_invalid",
            message: "model failed validation",
            details: {
              errors: [
                {
                  code: "missing_height",
                  message: "height_m is required",
                  feature_id: "b1",
                },
              ],
            },
          },
        },
        400,
      ),
    );

    const error = await httpBackend.saveModel(request).catch((e: unknown) => e);
    const apiError = asAPIRequestError(error);

    expect(apiError?.code).toBe("model_invalid");
    expect(apiError?.details).toEqual({
      errors: [
        {
          code: "missing_height",
          message: "height_m is required",
          feature_id: "b1",
        },
      ],
    });
  });
});

describe("httpBackend.getModel", () => {
  const stored: ModelResponse = {
    crs: "EPSG:4326",
    project_crs: "EPSG:25832",
    hash: "78179c43f885b7df906afef9613af46caa688bc66f4af97633f62ea4299a688e",
    feature_count: 1,
    model: { type: "FeatureCollection", features: [] },
  };

  it("asks for the CRS it was given", async () => {
    const fetchMock = stubFetch(jsonResponse(stored, 200));

    const response = await httpBackend.getModel("EPSG:4326");

    // Without the query the API answers in the project CRS — metres, for a
    // typical German project — and the map would draw the model in the
    // Atlantic. The parameter is required for exactly that reason.
    const [url] = requestOf(fetchMock);
    expect(url).toBe(apiURL("/api/v1/model?crs=EPSG%3A4326"));
    expect(response).toEqual(stored);
  });

  it("answers null for a project that holds no model yet", async () => {
    stubFetch(
      jsonResponse(
        envelope("model_not_found", "the project has no model yet"),
        404,
      ),
    );

    await expect(httpBackend.getModel("EPSG:4326")).resolves.toBeNull();
  });

  it("throws for a missing project, which is a different refusal", async () => {
    // `not_found` means the project itself is gone. Folding it into the same
    // `null` would show an empty map where the welcome page belongs.
    stubFetch(
      jsonResponse(envelope(ERROR_CODE_NOT_FOUND, "no project here"), 404),
    );

    const error = await httpBackend
      .getModel("EPSG:4326")
      .catch((e: unknown) => e);

    expect(asAPIRequestError(error)?.code).toBe(ERROR_CODE_NOT_FOUND);
  });

  it("throws for any other failure", async () => {
    stubFetch(new Response("boom", { status: 500 }));

    await expect(httpBackend.getModel("EPSG:4326")).rejects.toThrow(
      "Request failed: 500",
    );
  });
});

describe("httpBackend.createExport", () => {
  it("rejects: the API has no export endpoint", async () => {
    const fetchMock = stubFetch(jsonResponse({}, 200));

    await expect(httpBackend.createExport("run-0001")).rejects.toThrow(
      /not available in API mode/,
    );
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe("httpBackend.getArtifactBytes", () => {
  it("reads the content endpoint and hands the body back unparsed", async () => {
    // Exactly what `results.SaveRaster` writes: little-endian float64, no
    // header. The shared request helper's unconditional `.json()` throws a
    // SyntaxError on this, which is why a separate method exists at all.
    const levels = new Float64Array([55.5, 61.25, -3]);
    const mock = stubFetch(
      new Response(levels.buffer, {
        headers: { "Content-Type": "application/octet-stream" },
      }),
    );

    const bytes = await httpBackend.getArtifactBytes("artifact-1");

    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/artifacts/artifact-1/content"));
    // Still one of the API's own requests, token header and all — it just
    // does not parse the answer.
    expect(headersOf(init)).toHaveProperty(CLIENT_HEADER_NAME);
    expect(new Float64Array(bytes)).toEqual(levels);
  });

  it("escapes an id that would otherwise change the path", async () => {
    const mock = stubFetch(new Response(new ArrayBuffer(8)));

    await httpBackend.getArtifactBytes("a/b");

    expect(requestOf(mock)[0]).toBe(apiURL("/api/v1/artifacts/a%2Fb/content"));
  });

  it("keeps the envelope of a refusal", async () => {
    stubFetch(
      jsonResponse(envelope(ERROR_CODE_NOT_FOUND, "artifact not found"), 404),
    );

    const error = await httpBackend
      .getArtifactBytes("missing")
      .catch((e: unknown) => e);

    expect(asAPIRequestError(error)?.code).toBe(ERROR_CODE_NOT_FOUND);
  });
});

describe("httpBackend.getArtifactBlob", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.resetModules();
  });

  it("hands back the body with the type the server gave it", async () => {
    const mock = stubFetch(
      new Response("<h1>Bericht</h1>", {
        headers: { "Content-Type": "text/html; charset=utf-8" },
      }),
    );

    const blob = await httpBackend.getArtifactBlob("a/b");

    expect(await blob.text()).toBe("<h1>Bericht</h1>");
    expect(blob.type).toMatch(/^text\/html/);
    const [url, init] = requestOf(mock);
    expect(url).toBe(apiURL("/api/v1/artifacts/a%2Fb/content"));
    expect(headersOf(init).Accept).toBe("*/*");
    // No token configured: no empty `Bearer` either.
    expect(headersOf(init)).not.toHaveProperty("Authorization");
  });

  it("sends the token as a header and never in the URL", async () => {
    // Read once at module load, so the backend has to be loaded again.
    vi.stubEnv("VITE_API_TOKEN", "s3cret");
    vi.resetModules();
    const { httpBackend: withToken } = await import("./http-backend");
    const mock = stubFetch(new Response("<h1>Report</h1>"));

    await withToken.getArtifactBlob("report");

    const [url, init] = requestOf(mock);
    expect(headersOf(init).Authorization).toBe("Bearer s3cret");
    expect(url).not.toContain("s3cret");
  });

  it("keeps the envelope of a refusal", async () => {
    stubFetch(
      jsonResponse(envelope(ERROR_CODE_NOT_FOUND, "artifact not found"), 404),
    );

    const error = await httpBackend
      .getArtifactBlob("missing")
      .catch((e: unknown) => e);

    expect(asAPIRequestError(error)?.code).toBe(ERROR_CODE_NOT_FOUND);
  });
});
