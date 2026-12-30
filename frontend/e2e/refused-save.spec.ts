import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { test, expect } from "@playwright/test";
import { appPath, message, useLocale, waitForPage } from "./app";
import { answerAPI, serveHTTPMode } from "./http-mode";

/**
 * A save the project refuses, read by a German user.
 *
 * The suite's server runs in WASM mode, where the workspace is its own project
 * and nothing is saved, so the page is turned into the HTTP build
 * (`http-mode.ts`).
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

test("a refused save says in German what is wrong", async ({ page }) => {
  await useLocale(page, "de");
  const servedHTTP = await serveHTTPMode(page);
  const requests = await answerAPI(page, {
    "POST /model": { status: 400, json: JSON.parse(REFUSAL) },
  });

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
  const saves = requests.filter(({ call }) => call === "POST /model");
  expect(saves).toHaveLength(1);
  const sent = saves[0]?.body as { model: { features: { id: string }[] } };
  expect(sent.model.features.map((f) => f.id).sort()).toEqual([
    "house-1",
    "road-1",
  ]);
});
