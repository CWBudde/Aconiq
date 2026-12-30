import type { Page } from "@playwright/test";

/**
 * The HTTP build of the app, for a suite whose one server runs in WASM mode.
 *
 * `src/api/mode.ts` is the one module that reads the build flag, and the copy
 * of it the page receives says `false`. A second dev server in HTTP mode would
 * share Vite's dependency cache and the generated `src/i18n/` with the first,
 * and each start rewrites both under the other.
 */

/** Serves the page as the HTTP build, and says whether it was asked to. */
export async function serveHTTPMode(page: Page): Promise<() => boolean> {
  let served = false;
  await page.route(/\/src\/api\/mode\.ts(\?|$)/, async (route) => {
    const response = await route.fetch();
    const source = await response.text();
    const http = source.replace(
      /(["']VITE_WASM_MODE["']\s*:\s*)["']true["']/,
      '$1"false"',
    );
    served = http !== source;
    await route.fulfill({ response, body: http });
  });
  return () => served;
}

export interface Answer {
  status?: number;
  json: unknown;
}

const PROJECT = {
  project_id: "p1",
  name: "E2E",
  project_path: "/e2e",
  manifest_version: 1,
  crs: "EPSG:4326",
  scenario_count: 1,
  run_count: 0,
};

/** What the local API answers unless a spec says otherwise. */
const DEFAULTS: Record<string, Answer> = {
  "GET /health": { json: { status: "ok" } },
  "GET /project/status": { json: PROJECT },
  "GET /runs": { json: [] },
  "GET /standards": { json: [] },
};

export interface APIRequest {
  /** Method and path below `/api/v1`, e.g. `POST /model`. */
  call: string;
  body: unknown;
}

/**
 * Answers the local API, by method and path. `project` is merged into the
 * project status. The returned list grows with every request the page makes.
 */
export async function answerAPI(
  page: Page,
  answers: Record<string, Answer> = {},
  project: Record<string, unknown> = {},
): Promise<APIRequest[]> {
  const known: Record<string, Answer> = {
    ...DEFAULTS,
    "GET /project/status": { json: { ...PROJECT, ...project } },
    ...answers,
  };
  const requests: APIRequest[] = [];
  await page.route(/\/api\/v1\//, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace(/^.*\/api\/v1/, "");
    const call = `${request.method()} ${path}`;
    requests.push({
      call,
      body: request.method() === "POST" ? request.postDataJSON() : null,
    });
    const answer = known[call] ?? {
      status: 404,
      json: { error: { code: "not_found", message: `no answer for ${call}` } },
    };
    await route.fulfill({ status: answer.status ?? 200, json: answer.json });
  });
  return requests;
}
