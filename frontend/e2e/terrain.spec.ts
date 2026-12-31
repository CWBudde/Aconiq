import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { test, expect } from "@playwright/test";
import type { Page } from "@playwright/test";
import { appPath, message, navLink, useLocale, waitForPage } from "./app";

/**
 * A terrain through the real Workers. The unit tests hold the levels to the
 * CLI's over a kernel in process; only here does the file cross into a Worker,
 * into each member of the pool, and through a reload.
 */

const FIXTURE = fileURLToPath(
  new URL(
    "../../backend/internal/standards/modules/testdata/parity/road_terrain",
    import.meta.url,
  ),
);

const t = (key: string) => message("en", key);

async function openTerrainTab(page: Page): Promise<void> {
  await page.goto(appPath("/import"));
  await waitForPage(page);
  await page.getByRole("tab", { name: t("label_terrain_current") }).click();
}

test("a terrain imported in the browser is what a run computes over", async ({
  page,
}) => {
  await useLocale(page, "en");
  // The pool leaves one core free, and a CI machine may have two.
  await page.addInitScript(
    'Object.defineProperty(navigator, "hardwareConcurrency", { value: 4 })',
  );
  await openTerrainTab(page);
  await page
    .getByLabel(t("label_terrain_file"))
    .setInputFiles(`${FIXTURE}.tif`);
  await page.getByLabel(t("label_terrain_crs")).click();
  await page.getByRole("option", { name: /EPSG:31467/ }).click();
  await page.getByRole("button", { name: t("action_import_terrain") }).click();
  await expect(page.getByText("60 × 60")).toBeVisible();

  // Stored, not only loaded: this is a new page and a new kernel.
  await openTerrainTab(page);
  await expect(page.getByText("road_terrain.tif")).toBeVisible();

  await page.getByRole("tab", { name: t("action_import_from_file") }).click();
  await page.locator('input[type="file"]').setInputFiles({
    name: "site.geojson",
    mimeType: "application/geo+json",
    buffer: readFileSync(`${FIXTURE}.geojson`),
  });
  await page.getByRole("button", { name: /^Import \d+ /i }).click();

  await navLink(page, t("nav_run")).click();
  await waitForPage(page);
  await page.getByRole("button", { name: t("action_new_run") }).click();
  await expect(page.getByTestId("terrain")).toContainText("EPSG:31467");
  await expect(page.getByTestId("heights-without-terrain")).toBeHidden();
  // Enough receivers for a pool of Workers, each of which loads the file itself.
  await page.locator('[id$="grid_resolution_m"]').fill("1.5");
  await page.locator('[id$="segment_length_m"]').fill("30");
  const start = page.getByRole("button", { name: t("action_start_run") });
  await expect(start).toBeEnabled({ timeout: 15_000 });
  let workers = 0;
  page.on("worker", () => {
    workers += 1;
  });
  await start.click();
  await expect(page.getByRole("dialog")).toBeHidden({ timeout: 60_000 });
  expect(workers).toBeGreaterThan(0);
  await expect(
    page.getByText(/terrain loaded from road_terrain\.tif/),
  ).toBeVisible();
});
