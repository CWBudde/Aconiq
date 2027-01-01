import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { test, expect } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";
import { appPath, message, navLink, useLocale, waitForPage } from "./app";

/**
 * Smoke E2E test: verifies the app shell loads and the primary navigation works.
 * Run with: just fe-e2e
 *
 * The dev server runs in WASM mode (see playwright.config.ts), so the browser
 * backend always reports a project and the full workspace rail is present.
 */

const WORKSPACE_NAV = [
  "nav_model",
  "nav_import",
  "nav_run",
  "nav_results",
  "nav_export",
] as const;

test.describe("App shell", () => {
  test("serves the project page at / under the base path", async ({ page }) => {
    await page.goto(appPath("/"));
    // Asserting the URL did *not* move is the guard: `/` used to redirect to
    // `/welcome`, and without this the redirect could creep back unnoticed.
    await expect(page).toHaveURL(/\/Aconiq\/$/);
    await waitForPage(page);
    await expect(page.getByText("AconiQ", { exact: true })).toBeVisible();
  });

  test("workspace navigation items are present", async ({ page }) => {
    await useLocale(page, "en");
    await page.goto(appPath("/model"));
    await waitForPage(page);
    for (const key of WORKSPACE_NAV) {
      await expect(navLink(page, message("en", key))).toBeVisible();
    }
  });

  test("navigates to Import page", async ({ page }) => {
    await useLocale(page, "en");
    await page.goto(appPath("/model"));
    await waitForPage(page);
    await navLink(page, message("en", "nav_import")).click();
    await expect(page).toHaveURL(/\/Aconiq\/import$/);
    await expect(
      page.getByRole("heading", {
        name: message("en", "heading_import_geojson"),
      }),
    ).toBeVisible();
  });
});

test.describe("Language switch", () => {
  test("changes the UI language without navigating", async ({ page }) => {
    // The one assertion jsdom cannot make. `src/locale.test.tsx` proves the
    // argument — `setLocale(next, { reload: false })` — while only a real
    // browser can show that no navigation followed it. A marker on `window`
    // that a reload would wipe is the evidence; `page.on("framenavigated")`
    // would not fire for a same-document re-render either way, so it cannot
    // tell a reload apart from a switch that did nothing.
    await useLocale(page, "en");
    await page.goto(appPath("/settings"));
    await waitForPage(page);
    await page.evaluate("window.__aconiqNotReloaded = true;");

    await page
      .getByRole("button", { name: message("en", "language_de"), exact: true })
      .click();

    await expect(
      page.getByRole("heading", {
        name: message("de", "settings_category_app"),
      }),
    ).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "de");
    expect(await page.evaluate("window.__aconiqNotReloaded")).toBe(true);
  });
});

test.describe("Map canvas", () => {
  test("the MapLibre container fills the map area", async ({ page }) => {
    // The one assertion jsdom cannot make, and the bug it exists to catch is
    // invisible to every other check in the suite.
    //
    // `map-view.tsx` mounts MapLibre into a `absolute inset-0` div inside a
    // flex parent. MapLibre's own stylesheet declares
    // `.maplibregl-map { position: relative }`, and Tailwind v4 puts every
    // utility inside `@layer utilities` — so while that stylesheet was
    // imported *unlayered* (from the component), it beat `.absolute`
    // outright: unlayered rules win over layered ones whatever their
    // specificity or order. The container then stopped being positioned,
    // became an ordinary `flex: 0 1 auto` item and collapsed to zero width.
    //
    // Nothing failed. MapLibre initialised, fired `load`, took its layers and
    // its `fitBounds` — into a viewport 0 px across. No error, no console
    // output, no failing unit test: just a blank page where the basemap and
    // the model should be. `globals.css` imports the stylesheet into a
    // `vendor` layer to fix it, and only a real layout engine can tell.
    await page.goto(appPath("/model"));
    await waitForPage(page);

    const container = page.locator(".maplibregl-map");
    await expect(container).toBeVisible();

    const box = await container.boundingBox();
    // Against the parent rather than an absolute number, so the assertion
    // holds at whatever viewport the run uses.
    const parent = await container.locator("xpath=..").boundingBox();
    if (box === null || parent === null) {
      throw new Error("the map container has no layout box at all");
    }
    expect(box.width).toBeGreaterThan(parent.width - 1);
    expect(box.height).toBeGreaterThan(parent.height - 1);
  });
});

test.describe("Keyboard navigation", () => {
  test("the skip link is the first Tab stop and moves focus to the content", async ({
    page,
  }) => {
    await useLocale(page, "en");
    await page.goto(appPath("/model"));
    await waitForPage(page);
    await page.keyboard.press("Tab");
    const skip = page.getByRole("link", {
      name: message("en", "action_skip_to_content"),
    });
    await expect(skip).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page.locator("#main-content")).toBeFocused();
  });

  /**
   * Presses Tab until `focused` matches something, then asserts it does. The
   * counting pattern is the one the sidebar test below uses: a `:focus`
   * locator and a bounded loop, rather than `evaluate` against
   * `document.activeElement`, because the E2E tsconfig has no DOM lib.
   */
  async function tabUntil(page: Page, focused: Locator, limit = 60) {
    for (let i = 0; i < limit && (await focused.count()) === 0; i++) {
      await page.keyboard.press("Tab");
    }
    await expect(focused).toHaveCount(1);
  }

  test("places a feature by typing coordinates, and selects it from the list", async ({
    page,
  }) => {
    // The map is a canvas: its selection is a hit-tested click, which no
    // keyboard produces. This is the whole keyboard path end to end — reach
    // the coordinate-entry control by Tab, type a position, and then find the
    // feature again in the list and open its editor without a pointer.
    //
    // The coordinates are typed in the CRS the model is stored in and go into
    // the store untouched; nothing on this path is projected, which is why it
    // is not a second coordinate writer beside `use-draw-projection.ts`.
    await useLocale(page, "en");
    await page.goto(appPath("/model"));
    await waitForPage(page);

    const entryLabel = message("en", "action_enter_coordinates");
    await tabUntil(
      page,
      page.locator(`button[aria-label="${entryLabel}"]:focus`),
      40,
    );
    await page.keyboard.press("Enter");

    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();

    // EPSG:4326 is the store's default, and the field labels say so.
    await dialog.getByLabel("X (EPSG:4326)").fill("10.5");
    await dialog.getByLabel("Y (EPSG:4326)").fill("51.5");

    const addLabel = message("en", "action_add_feature");
    await tabUntil(
      page,
      page.locator("button:focus").filter({ hasText: addLabel }),
    );
    await page.keyboard.press("Enter");
    await expect(dialog).toBeHidden();

    // The list counts what the dialog added, and Enter on its entry opens the
    // docked editor — the same thing a click on the canvas does.
    const listLabel = message("en", "label_feature_list");
    await tabUntil(
      page,
      page.locator("button:focus").filter({ hasText: listLabel }),
    );
    await page.keyboard.press("Enter");

    const list = page.getByRole("region", { name: listLabel });
    await expect(list.getByRole("button")).toHaveCount(1);
    await tabUntil(
      page,
      list.locator("button:focus").filter({
        hasText: message("en", "option_source"),
      }),
    );
    await page.keyboard.press("Enter");

    await expect(page.getByRole("dialog")).toBeVisible();
  });

  test("sidebar links are reachable by Tab", async ({ page }) => {
    await page.goto(appPath("/model"));
    await waitForPage(page);
    // Tab through the first few focusable elements until a sidebar link has focus.
    const focusedLink = page.locator('[data-sidebar="sidebar"] a[href]:focus');
    for (let i = 0; i < 5 && (await focusedLink.count()) === 0; i++) {
      await page.keyboard.press("Tab");
    }
    await expect(focusedLink).toBeVisible();
  });
});

test.describe("Locale", () => {
  test("PARAGLIDE_LOCALE=de renders the German navigation labels", async ({
    page,
  }) => {
    await useLocale(page, "de");
    await page.goto(appPath("/model"));
    await waitForPage(page);
    // `nav_import` reads "Import" in both locales, so on its own it proves
    // nothing; the whole rail includes labels that differ (Karte, Berechnung,
    // Ergebnisse), and only the German set is expected to be present.
    for (const key of WORKSPACE_NAV) {
      await expect(navLink(page, message("de", key))).toBeVisible();
    }
    await expect(navLink(page, message("en", "nav_model"))).toHaveCount(0);
  });

  test("puts the selected run in the URL, and Back returns to no selection", async ({
    page,
  }) => {
    // The history behaviour the parameterised routes exist for. Asserted from
    // an id that cannot exist, because the WASM dev server starts with no runs
    // and there is nothing in the list to click.
    await useLocale(page, "en");
    await page.goto(appPath("/results"));
    await waitForPage(page);

    await page.goto(appPath("/results/does-not-exist"));
    await waitForPage(page);
    await expect(page.getByRole("alert")).toContainText("does-not-exist");

    await page.goBack();
    await expect(page).toHaveURL(/\/Aconiq\/results$/);
  });
});

test("a road with directional sources runs over their grid", async ({
  page,
}) => {
  // The grid `aconiq run` lays over this model, which the Go tests write.
  const fixture = fileURLToPath(
    new URL(
      "../../backend/internal/standards/modules/testdata/parity/road_directional",
      import.meta.url,
    ),
  );
  const grid = JSON.parse(
    readFileSync(`${fixture}.grid.golden.json`, "utf8"),
  ) as { compute_crs: string; width: number; height: number };

  await useLocale(page, "en");
  await page.goto(appPath("/import"));
  await waitForPage(page);
  await page.setInputFiles('input[type="file"]', `${fixture}.geojson`);
  await page.getByRole("button", { name: /^Import \d+ /i }).click();
  await navLink(page, message("en", "nav_run")).click();
  await waitForPage(page);
  await page
    .getByRole("button", { name: message("en", "action_new_run") })
    .click();
  await page.locator('[id$="grid_padding_m"]').fill("50");
  await expect(
    page.getByText(`${String(grid.width)} × ${String(grid.height)}`),
  ).toBeVisible({ timeout: 15_000 });

  const start = page.getByRole("button", {
    name: message("en", "action_start_run"),
  });
  await expect(start).toBeEnabled({ timeout: 15_000 });
  await start.click();
  await expect(page.getByRole("dialog")).toBeHidden({ timeout: 60_000 });
  await expect(page.getByText(`compute_crs=${grid.compute_crs}`)).toBeVisible();
  await expect(page.getByText(/ output_hash=[0-9a-f]{64}/)).toBeVisible();
});

test.describe("The result raster and its contours", () => {
  test("a completed run paints a raster and contours the map accepts", async ({
    page,
  }) => {
    // The one thing jsdom cannot answer. `raster-canvas.ts` is mocked in every
    // unit test because `HTMLCanvasElement.prototype.getContext` throws there,
    // so until here nothing had run a real `getContext("2d")`, a real
    // `toDataURL`, or handed MapLibre an `image` source to upload as a texture.
    //
    // Asserted through the console rather than through a map handle. Every
    // failure on that path is reported by `ResultLayers` or `useResultRaster`
    // with `console.error` — a refused source, an encoder that returned null, a
    // georeference the mirror would not place — so watching for those covers
    // the whole path without exposing the map on `window` for a test's
    // convenience. No pixels are asserted: a WebGL screenshot varies by GPU and
    // driver and would fail for reasons unrelated to this.
    const problems: string[] = [];
    page.on("console", (entry) => {
      if (entry.type() === "error") problems.push(entry.text());
    });
    page.on("pageerror", (error) => problems.push(error.message));

    await useLocale(page, "en");
    await page.goto(appPath("/import"));
    await waitForPage(page);

    // A road, imported rather than drawn. RLS-19 refuses a model with no line
    // source, and the map is a canvas whose clicks are hit-tested — which is
    // why the keyboard spec above types a *point*. A file is the deterministic
    // way to a completed run, and this test is about what happens after one.
    await page.setInputFiles('input[type="file"]', {
      name: "road.geojson",
      mimeType: "application/geo+json",
      buffer: Buffer.from(
        JSON.stringify({
          type: "FeatureCollection",
          features: [
            {
              type: "Feature",
              properties: { kind: "source", source_type: "line" },
              geometry: {
                type: "LineString",
                coordinates: [
                  [10.5, 51.5],
                  [10.503, 51.5],
                ],
              },
            },
          ],
        }),
      ),
    });

    // The label counts objects, not features, and is built from a message
    // with a `{count}` — matched by prefix so the count does not pin the test.
    await page.getByRole("button", { name: /^Import \d+ /i }).click();

    // In-app navigation from here on. A `page.goto` is a full load, and the
    // imported model lives in the store with an IndexedDB draft behind it —
    // the run dialog would open on an empty model before the draft had been
    // rehydrated.
    await navLink(page, message("en", "nav_run")).click();
    await waitForPage(page);
    await page
      .getByRole("button", { name: message("en", "action_new_run") })
      .click();
    // No Save step: an import through this page reaches the project itself, so
    // the dialog's unsaved-changes gate does not fire here. That is an
    // assertion and not an omission — if the gate ever did fire, this is where
    // the test would stop, on a Start Run that never enabled.
    const start = page.getByRole("button", {
      name: message("en", "action_start_run"),
    });
    await expect(start).toBeEnabled({ timeout: 15_000 });
    await start.click();

    // The dialog is modal, so the sidebar is unreachable until it closes.
    await expect(page.getByRole("dialog")).toBeHidden({ timeout: 30_000 });

    await navLink(page, message("en", "nav_model")).click();
    await waitForPage(page);

    // The panel is only rendered once a completed run has been resolved, so
    // waiting for the legend is waiting for the whole result path.
    await expect(
      page.getByText(message("en", "label_result_legend"), { exact: false }),
    ).toBeVisible({ timeout: 30_000 });

    // No refusal reached the panel either: those are the states that mean the
    // raster was not drawn, and this run is an ordinary auto-grid.
    await expect(
      page.getByText(message("en", "msg_result_raster_failed")),
    ).toHaveCount(0);
    await expect(
      page.getByText(message("en", "msg_result_raster_not_grid")),
    ).toHaveCount(0);

    // And the contours, off the same run and the same raster. The toggle being
    // *present and on* is the assertion that matters: the group spent a
    // release out of the control because `aconiq export` was the only producer
    // of a contour, and browser mode — which is what this suite runs — wrote
    // none at all. It is here now because the tracing moved behind the kernel,
    // so this is the check that the kernel export is reachable end to end.
    await expect(
      page
        .getByRole("group", { name: message("en", "label_layers") })
        .getByText(message("en", "label_result_contours")),
    ).toBeVisible({ timeout: 30_000 });
    await expect(
      page.getByText(message("en", "msg_result_contours_failed")),
    ).toHaveCount(0);

    expect(
      problems.filter((text) => /raster|contour/i.test(text)),
      `console errors mentioning the raster or the contours:\n${problems.join("\n")}`,
    ).toEqual([]);
  });
});

test.describe("Directional lines on the map", () => {
  // jsdom draws nothing: that MapLibre takes the lines, brings them into view
  // and names their road in a click, for an id that is no number, shows here.
  test("a click on one opens its road", async ({ page }) => {
    await useLocale(page, "en");
    await page.goto(appPath("/import"));
    await waitForPage(page);

    // The one drawn in the middle of all three is a directional line, its
    // coordinates are text, and the road itself lies 60 m south of it.
    const line = (y: number) => [
      [10.5, y],
      [10.503, y],
    ];
    await page.setInputFiles('input[type="file"]', {
      name: "directional.geojson",
      mimeType: "application/geo+json",
      buffer: Buffer.from(
        JSON.stringify({
          type: "FeatureCollection",
          features: [
            {
              type: "Feature",
              id: "ring-road",
              properties: {
                kind: "source",
                source_type: "line",
                rls19_directional_sources: [
                  { centerline: line(51.5).map((p) => p.map(String)) },
                  "no entry",
                  { centerline: line(51.5006) },
                ],
              },
              geometry: { type: "LineString", coordinates: line(51.4994) },
            },
          ],
        }),
      ),
    });
    await page.getByRole("button", { name: /^Import \d+ /i }).click();
    await navLink(page, message("en", "nav_model")).click();
    await waitForPage(page);

    const canvas = page.locator("canvas.maplibregl-canvas");
    const editor = page.getByRole("dialog");
    await expect(async () => {
      await canvas.click({ timeout: 1000 });
      await expect(editor).toBeVisible({ timeout: 500 });
    }).toPass({ timeout: 30_000 });

    await expect(editor.getByText("ring-road")).toBeVisible();
    await expect(
      editor.getByText(message("en", "msg_directional_lines_note")),
    ).toBeVisible();
  });
});

test("an imported building is reshaped on the map, and undone", async ({
  page,
}) => {
  // The real map, the real terra-draw and an id the app did not make: the unit
  // tests have no canvas to grab a handle on.
  await useLocale(page, "en");
  await page.goto(appPath("/import"));
  await waitForPage(page);

  // A square on the map, which the view is fitted to with 48 px around it.
  const [lon, lat, half] = [10.5, 51.5, 0.001];
  const up = half * Math.cos((lat * Math.PI) / 180);
  const ring = [
    [lon - half, lat - up],
    [lon + half, lat - up],
    [lon + half, lat + up],
    [lon - half, lat + up],
    [lon - half, lat - up],
  ];
  await page.setInputFiles('input[type="file"]', {
    name: "building.geojson",
    mimeType: "application/geo+json",
    buffer: Buffer.from(
      JSON.stringify({
        type: "FeatureCollection",
        features: [
          {
            type: "Feature",
            id: "osm-way-123",
            properties: { kind: "building", height_m: 9 },
            geometry: { type: "Polygon", coordinates: [ring] },
          },
        ],
      }),
    ),
  });
  await page.getByRole("button", { name: /^Import \d+ /i }).click();
  await navLink(page, message("en", "nav_model")).click();
  await waitForPage(page);

  await page
    .getByRole("button", { name: message("en", "tool_select_edit") })
    .click();
  const canvas = page.locator("canvas.maplibregl-canvas");
  const editor = page.getByRole("dialog");
  await expect(async () => {
    await canvas.click({ timeout: 1000 });
    await expect(editor).toBeVisible({ timeout: 500 });
  }).toPass({ timeout: 30_000 });
  await expect(editor.getByText("osm-way-123")).toBeVisible();

  const redo = page.getByRole("button", {
    name: message("en", "tooltip_redo"),
  });
  await expect(redo).toBeDisabled();
  const box = await canvas.boundingBox();
  if (box === null) throw new Error("the map has no canvas");
  const reach = Math.min(box.width, box.height) / 2 - 48;
  const [x, y] = [box.x + box.width / 2, box.y + box.height / 2];
  // The south-east corner; the editor lies over the western ones.
  await page.mouse.move(x + reach, y + reach);
  await page.mouse.down();
  await page.mouse.move(x + reach - 60, y + reach - 60, { steps: 8 });
  await page.mouse.up();

  // The one step undone is the drag and not the import under it, which would
  // take the building and its editor with it.
  await page
    .getByRole("button", { name: message("en", "tooltip_undo") })
    .click();
  await expect(redo).toBeEnabled();
  await expect(editor.getByText("osm-way-123")).toBeVisible();
});
