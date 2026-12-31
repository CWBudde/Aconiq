import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { test, expect } from "@playwright/test";
import type { Page } from "@playwright/test";
import { namingCRS } from "../src/model/terrain-testing";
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

/** Runs the site over a grid large enough for a pool; answers its output hash. */
async function run(page: Page): Promise<string> {
  await page.goto(appPath("/import"));
  await waitForPage(page);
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
  await page.locator('[id$="grid_resolution_m"]').fill("1.5");
  await page.locator('[id$="segment_length_m"]').fill("30");
  const start = page.getByRole("button", { name: t("action_start_run") });
  await expect(start).toBeEnabled({ timeout: 15_000 });
  await start.click();
  await expect(page.getByRole("dialog")).toBeHidden({ timeout: 60_000 });
  await expect(
    page.getByText(/terrain loaded from road_terrain\.tif/),
  ).toBeVisible();
  const line = await page.getByText(/output_hash=[0-9a-f]{64}/).innerText();
  return /output_hash=([0-9a-f]{64})/.exec(line)?.[1] ?? "";
}

test("a terrain imported in the browser is under every Worker of a run", async ({
  page,
}) => {
  await useLocale(page, "en");
  await openTerrainTab(page);
  await page
    .getByLabel(t("label_terrain_file"))
    .setInputFiles(`${FIXTURE}.tif`);
  await page.getByLabel(t("label_terrain_crs")).click();
  await page.getByRole("option", { name: /EPSG:31467/ }).click();
  await page.getByRole("button", { name: t("action_import_terrain") }).click();
  await expect(page.getByText("60 × 60")).toBeVisible();

  // Each run starts on a new page with a new kernel, so the terrain comes out of
  // the store. The pool leaves one core free: two make one Worker, four three.
  const cores = (count: number) =>
    page.addInitScript(
      `Object.defineProperty(navigator, "hardwareConcurrency", { value: ${String(count)}, configurable: true })`,
    );
  await cores(2);
  const alone = await run(page);

  await cores(4);
  let workers = 0;
  page.on("worker", () => {
    workers += 1;
  });
  const pooled = await run(page);

  // The map's Workers aside, the kernel, the validator and two more.
  expect(workers).toBeGreaterThanOrEqual(4);
  expect(alone).not.toBe("");
  expect(pooled).toBe(alone);
});

test("the import form selects the CRS the file names, and warns about another", async ({
  page,
}) => {
  await useLocale(page, "en");
  await openTerrainTab(page);
  const crs = page.getByLabel(t("label_terrain_crs"));
  const pick = async (name: RegExp) => {
    await crs.click();
    await page.getByRole("option", { name }).click();
  };
  const mismatch = t("msg_terrain_crs_mismatch")
    .replace("{named}", "EPSG:31467")
    .replace("{crs}", "EPSG:25832");

  await page.getByLabel(t("label_terrain_file")).setInputFiles({
    name: "hill.tif",
    mimeType: "image/tiff",
    buffer: Buffer.from(namingCRS(readFileSync(`${FIXTURE}.tif`), 31467)),
  });
  await expect(crs).toContainText("EPSG:31467");

  await pick(/EPSG:25832/);
  await expect(page.getByText(mismatch)).toBeVisible();
  const start = page.getByRole("button", { name: t("action_import_terrain") });
  await expect(start).toBeEnabled();

  await pick(/EPSG:31467/);
  await expect(page.getByText(mismatch)).toBeHidden();
  await start.click();
  await expect(page.getByText("60 × 60")).toBeVisible();
  await expect(page.getByText("EPSG:31467", { exact: true })).toBeVisible();
});
