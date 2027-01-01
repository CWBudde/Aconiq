import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";
import { appPath, message, navLink, useLocale, waitForPage } from "./app";
import { answerAPI, serveHTTPMode } from "./http-mode";

/**
 * The run dialog's receiver count for roads that their lanes move.
 *
 * Where such a road lies is the kernel's answer, from the validation Worker in
 * both modes. jsdom has no Worker, so only a browser shows that the question
 * reaches it; which grid is right is `src/api/browser-parity.test.ts`'s to say.
 */

const estimate = (count: string, grid: string) =>
  `Receivers in the grid: ${count} (${grid})`;

async function openRunDialog(page: Page): Promise<void> {
  await navLink(page, message("en", "nav_run")).click();
  await waitForPage(page);
  await page
    .getByRole("button", { name: message("en", "action_new_run") })
    .click();
}

/** A two-lane road between two points of a metric project. */
function twoLanes(id: string, from: number[], to: number[]) {
  return {
    type: "Feature",
    id,
    properties: { id, kind: "source", source_type: "line", lane_count: 2 },
    geometry: { type: "LineString", coordinates: [from, to] },
  };
}

test.describe("Grid preview over roads with lanes", () => {
  test("browser mode counts the grid the run lays", async ({ page }) => {
    await useLocale(page, "en");
    await page.goto(appPath("/import"));
    await waitForPage(page);
    await page.setInputFiles('input[type="file"]', {
      name: "road_lanes.geojson",
      mimeType: "application/geo+json",
      buffer: readFileSync(
        fileURLToPath(
          new URL(
            "../../backend/internal/standards/modules/testdata/parity/road_lanes.geojson",
            import.meta.url,
          ),
        ),
      ),
    });
    await page.getByRole("button", { name: /^Import \d+ /i }).click();
    await openRunDialog(page);

    // 44 × 34 over the lines as drawn.
    await expect(page.getByTestId("grid-estimate")).toHaveText(
      estimate("1,575", "45 × 35"),
      { timeout: 30_000 },
    );
  });

  test("HTTP mode counts it too, without asking the server", async ({
    page,
  }) => {
    await useLocale(page, "en");
    const servedHTTP = await serveHTTPMode(page);
    const features = [
      twoLanes("south", [550000, 5800000], [550103, 5800000]),
      twoLanes("north", [550103, 5800058], [550000, 5800058]),
    ];
    const hash = "a".repeat(64);
    const requests = await answerAPI(
      page,
      {
        "GET /standards": {
          json: [
            {
              id: "rls19-road",
              description: "RLS-19",
              evidence_tier: "normative",
              default_version: "2019",
              versions: [
                {
                  name: "2019",
                  default_profile: "default",
                  profiles: [
                    {
                      name: "default",
                      supported_source_types: ["line"],
                      supported_indicators: ["LrDay"],
                      parameters: [
                        {
                          name: "grid_resolution_m",
                          kind: "float",
                          required: false,
                          default_value: "10",
                        },
                      ],
                    },
                  ],
                },
              ],
            },
          ],
        },
        "GET /model": {
          json: {
            crs: "EPSG:25832",
            project_crs: "EPSG:25832",
            hash,
            feature_count: features.length,
            model: { type: "FeatureCollection", features },
          },
        },
        "POST /sources/review": {
          json: {
            excluded_ids: [],
            left_out_ids: [],
            proposed_count: 0,
            left_out_proposed_count: 0,
            rejected_count: 0,
            metadata: {},
          },
        },
        // The project is metric, so the server moves nothing.
        "POST /transform": {
          json: {
            source_crs: "EPSG:25832",
            target_crs: "EPSG:25832",
            applied: false,
            coordinates: [],
          },
        },
      },
      { crs: "EPSG:25832", model: { hash, feature_count: features.length } },
    );
    await page.goto(appPath("/model"));
    await waitForPage(page);
    expect(servedHTTP()).toBe(true);
    await openRunDialog(page);

    // 103 m by 58 m as drawn, which is 15 × 10; the lanes make it 61.5 m.
    await expect(page.getByTestId("grid-estimate")).toHaveText(
      estimate("165", "15 × 11"),
      { timeout: 30_000 },
    );
    expect(
      requests
        .map(({ call }) => call)
        .filter((call) => call.includes("extent")),
    ).toEqual([]);
  });
});
