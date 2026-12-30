import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { test, expect } from "@playwright/test";
import type { Page } from "@playwright/test";
import { appPath, message, useLocale, waitForPage } from "./app";

/**
 * A save the project refuses, read by a German user.
 *
 * The suite's server runs in WASM mode, where the workspace is its own project
 * and nothing is saved, so this spec turns the page it loads into the HTTP
 * build: `src/api/mode.ts` is the one module that reads the build flag, and
 * the copy of it the page receives says `false`. A second dev server in HTTP
 * mode would share Vite's dependency cache and the generated `src/i18n/` with
 * the first, and each start rewrites both under the other.
 *
 * The local API is answered here. The refusal is not written here: it is the
 * body the Go handler answers for the model imported below, recorded by
 * `TestRefusedModelSaveNamesEachFindingWithItsParams`.
 */

const RECORDED = "../../backend/internal/api/httpv1/testdata/refused-save/";

function recorded(name: string): string {
  return readFileSync(
    fileURLToPath(new URL(RECORDED + name, import.meta.url)),
    "utf8",
  );
}

const MODEL = recorded("model.geojson");
const REFUSAL = recorded("response.golden.json");

const PROJECT = {
  project_id: "p1",
  name: "E2E",
  project_path: "/e2e",
  manifest_version: 1,
  crs: "EPSG:4326",
  scenario_count: 1,
  run_count: 0,
};

/** Serves the page as the HTTP build, and says whether it was asked to. */
async function serveHTTPMode(page: Page): Promise<() => boolean> {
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

/** Answers the local API; returns the bodies the browser tried to save. */
async function answerAPI(page: Page): Promise<unknown[]> {
  const saves: unknown[] = [];
  await page.route(/\/api\/v1\//, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace(/^.*\/api\/v1/, "");
    if (path === "/model" && request.method() === "POST") {
      saves.push(request.postDataJSON());
      await route.fulfill({
        status: 400,
        contentType: "application/json",
        body: REFUSAL,
      });
      return;
    }
    const answers: Record<string, unknown> = {
      "/health": { status: "ok" },
      "/project/status": PROJECT,
      "/runs": [],
      "/standards": [],
    };
    const known = Object.hasOwn(answers, path);
    await route.fulfill({
      status: known ? 200 : 404,
      json: known
        ? answers[path]
        : { error: { code: "not_found", message: `no answer for ${path}` } },
    });
  });
  return saves;
}

test("a refused save says in German what is wrong", async ({ page }) => {
  await useLocale(page, "de");
  const servedHTTP = await serveHTTPMode(page);
  const saves = await answerAPI(page);

  await page.goto(appPath("/import"));
  await waitForPage(page);
  // Without this the page would be the browser build and offer no save.
  expect(servedHTTP()).toBe(true);

  await page.setInputFiles('input[type="file"]', {
    name: "scene.geojson",
    mimeType: "application/geo+json",
    buffer: Buffer.from(MODEL),
  });
  await page.getByRole("button", { name: /^2 Objekte importieren/i }).click();

  await page
    .getByRole("button", { name: message("de", "action_save_to_project") })
    .click();
  await page
    .getByRole("button", { name: message("de", "action_show_details") })
    .click();

  const dialog = page.getByRole("dialog", {
    name: message("de", "dialog_title_model_invalid"),
  });
  await expect(dialog).toContainText(
    "Prüfangabe evidence der Schallquelle ist fehlerhaft",
  );
  await expect(dialog).toContainText(
    "Die Koordinaten der Geometrie Polygon sind fehlerhaft",
  );

  // The Go code's own words are the detail, and marked as English.
  await expect(
    dialog.locator('[lang="en"]', { hasText: "ring 0 is not closed" }),
  ).toBeVisible();
  // The message the sentences replaced is not on screen.
  await expect(dialog).not.toContainText('source "road-1"');

  // What the browser sent is the model the recorded answer is about.
  expect(saves).toHaveLength(1);
  const sent = saves[0] as { model: { features: { id: string }[] } };
  expect(sent.model.features.map((f) => f.id).sort()).toEqual([
    "house-1",
    "road-1",
  ]);
});
