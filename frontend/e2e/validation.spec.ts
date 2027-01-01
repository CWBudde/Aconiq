import { expect, test } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";
import { appPath, message, navLink, useLocale, waitForPage } from "./app";
import { answerAPI, serveHTTPMode } from "./http-mode";

/**
 * The model's findings, from the Go validator in a Worker of its own.
 *
 * jsdom has no Worker, so every unit test puts the answer in place itself. What
 * only a browser can show is that the Worker loads and answers in both modes,
 * that it does so while the compute Worker is busy, and what is on screen when
 * it cannot.
 */

const ROAD = {
  type: "Feature",
  id: "road-1",
  properties: { id: "road-1", kind: "source", source_type: "line" },
  geometry: {
    type: "LineString",
    coordinates: [
      [10.5, 51.5],
      [10.504, 51.5],
    ],
  },
};

/** The outline is not closed, a rule only the Go code ever had. */
const OPEN_HOUSE = {
  type: "Feature",
  id: "house-1",
  properties: { id: "house-1", kind: "building", height_m: 8 },
  geometry: {
    type: "Polygon",
    coordinates: [
      [
        [10.501, 51.501],
        [10.502, 51.501],
        [10.502, 51.502],
        [10.501, 51.502],
      ],
    ],
  },
};

/**
 * About 4 km by 3 km, some 130 000 receivers on the default grid: a run of a
 * few seconds on one core, which reports often on its way, and within the
 * 250 000 receivers a grid may hold.
 */
const WIDE_AREA = {
  type: "Feature",
  properties: { kind: "calc-area" },
  geometry: {
    type: "Polygon",
    coordinates: [
      [
        [10.47, 51.487],
        [10.53, 51.487],
        [10.53, 51.513],
        [10.47, 51.513],
        [10.47, 51.487],
      ],
    ],
  },
};

function collection(...features: unknown[]) {
  return { type: "FeatureCollection", features };
}

/** Opens the import page and previews a file. */
async function preview(page: Page, ...features: unknown[]): Promise<void> {
  await page.goto(appPath("/import"));
  await waitForPage(page);
  await page.setInputFiles('input[type="file"]', {
    name: "scene.geojson",
    mimeType: "application/geo+json",
    buffer: Buffer.from(JSON.stringify(collection(...features))),
  });
}

function validationButton(page: Page, locale: "en" | "de"): Locator {
  return page.getByRole("button", {
    name: new RegExp(message(locale, "label_validation")),
  });
}

const RLS19 = {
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
          parameters: [],
        },
      ],
    },
  ],
};

/** The local API of a project whose saved model holds these features. */
function savedModel(...features: unknown[]) {
  return {
    answers: {
      "GET /standards": { json: [RLS19] },
      "GET /model": {
        json: {
          crs: "EPSG:4326",
          project_crs: "EPSG:4326",
          hash: "a".repeat(64),
          feature_count: features.length,
          model: collection(...features),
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
    },
    project: {
      model: { hash: "a".repeat(64), feature_count: features.length },
    },
  };
}

/** Makes every Worker of this name die on load, until the page says otherwise. */
async function breakWorker(page: Page, name: string): Promise<void> {
  // A source string: the e2e tsconfig has no DOM lib.
  await page.addInitScript(`{
    const Native = window.Worker;
    window.__brokenWorker = ${JSON.stringify(name)};
    window.Worker = class extends Native {
      constructor(url, options) {
        super(
          options?.name === window.__brokenWorker ? "/no-such-worker.js" : url,
          options,
        );
      }
    };
  }`);
}

/**
 * Keeps a run from ending before the test lets it, whatever the speed of the
 * machine.
 *
 * The run is the real one and computes its first half freely. Go reports its
 * progress from inside the computation, on the compute Worker's only thread,
 * and the report at the half does not return: it spins, so that the Worker
 * stays as busy as the rest of the run would keep it and answers nobody. Its
 * only way to hear from the test is a synchronous request, which the route
 * below answers. Once released, the run computes its second half.
 *
 * The hook goes in with `wasm_exec.js`, which the kernel's Worker loads before
 * it takes a call; the validation Worker loads the same file and is left alone.
 */
async function holdRunAtHalf(page: Page): Promise<{
  /** Resolves once the run stands at its half. */
  held: () => Promise<void>;
  release: () => void;
}> {
  let asked = false;
  let released = false;
  await page.route("**/run-released", (route) => {
    asked = true;
    return route.fulfill({ body: String(released) });
  });
  await page.route("**/wasm_exec.js", async (route) => {
    const response = await route.fetch();
    const hook = `
      if (self.name === "aconiq-kernel") {
        const post = self.postMessage.bind(self);
        const released = () => {
          const request = new XMLHttpRequest();
          request.open("GET", "/run-released", false);
          request.send();
          return request.responseText === "true";
        };
        let held = false;
        self.postMessage = (message) => {
          post(message);
          if (held || message.kind !== "progress") return;
          if (message.done < message.total / 2) return;
          held = true;
          while (!released()) {
            const next = Date.now() + 50;
            while (Date.now() < next);
          }
        };
      }`;
    await route.fulfill({
      response,
      body: `${await response.text()}\n${hook}`,
    });
  });
  return {
    held: () => expect.poll(() => asked, { timeout: 30_000 }).toBe(true),
    release: () => {
      released = true;
    },
  };
}

test.describe("Validation findings", () => {
  test("browser mode shows the Go validator's findings in German", async ({
    page,
  }) => {
    await useLocale(page, "de");
    await preview(page, ROAD, OPEN_HOUSE);

    await expect(
      page.getByText("Die Koordinaten der Geometrie Polygon sind fehlerhaft"),
    ).toBeVisible({ timeout: 30_000 });
    await expect(
      page.locator('[lang="en"]', { hasText: "ring 0 is not closed" }),
    ).toBeVisible();

    await page.getByRole("button", { name: /^2 Objekte importieren/i }).click();
    // The done step asks about the workspace, and links to the feature.
    await expect(page.getByRole("link", { name: /house-1/ })).toBeVisible();

    await navLink(page, message("de", "nav_model")).click();
    await waitForPage(page);
    await validationButton(page, "de").click();
    await expect(page.getByText("geometry.polygon.invalid")).toBeVisible();
  });

  test("HTTP mode shows the same findings and asks the server nothing", async ({
    page,
  }) => {
    await useLocale(page, "de");
    const servedHTTP = await serveHTTPMode(page);
    const { answers, project } = savedModel(ROAD, OPEN_HOUSE);
    const requests = await answerAPI(page, answers, project);
    await page.goto(appPath("/model"));
    await waitForPage(page);
    expect(servedHTTP()).toBe(true);

    await validationButton(page, "de").click();
    await expect(page.getByText("geometry.polygon.invalid")).toBeVisible({
      timeout: 30_000,
    });
    expect(requests.filter(({ call }) => call.startsWith("POST"))).toEqual([]);
  });

  test("an edit is checked while a run computes", async ({ page }) => {
    test.setTimeout(90_000);
    const hold = await holdRunAtHalf(page);
    // One core for the run: a single Worker to hold, which leaves the machine
    // to the specs beside this one. What its Worker reports is kept, because no
    // page but the closed dialog shows how far a browser-mode run has got.
    await page.addInitScript(`{
      Object.defineProperty(navigator, "hardwareConcurrency", { value: 1 });
      const Native = window.Worker;
      window.__run = { done: 0, total: 0 };
      window.Worker = class extends Native {
        constructor(url, options) {
          super(url, options);
          this.addEventListener("message", ({ data }) => {
            if (data.kind === "progress") window.__run = data;
          });
        }
      };
    }`);
    const run = () =>
      page.evaluate<{ done: number; total: number }>("window.__run");
    await useLocale(page, "en");
    await preview(
      page,
      {
        ...ROAD,
        properties: {
          ...ROAD.properties,
          source_acoustics_review_required: true,
        },
      },
      WIDE_AREA,
    );
    await page.getByRole("button", { name: /^Import \d+ /i }).click();

    await navLink(page, message("en", "nav_run")).click();
    await waitForPage(page);
    await page
      .getByRole("button", { name: message("en", "action_new_run") })
      .click();
    const start = page.getByRole("button", {
      name: message("en", "action_start_run"),
    });
    await expect(start).toBeEnabled({ timeout: 30_000 });
    await start.click();
    await expect(
      page.getByRole("progressbar", {
        name: message("en", "label_run_progress"),
      }),
    ).toBeVisible({ timeout: 30_000 });
    // Closes the dialog and leaves the run going.
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toBeHidden();

    await navLink(page, message("en", "nav_model")).click();
    await waitForPage(page);
    await validationButton(page, "en").click();
    await expect(page.getByText("source.rls19.review_required")).toBeVisible({
      timeout: 30_000,
    });
    await page
      .getByRole("button", {
        name: new RegExp(message("en", "label_feature_list")),
      })
      .click();
    await page
      .getByRole("region", { name: message("en", "label_feature_list") })
      .getByRole("button")
      .filter({ hasText: "road-1" })
      .first()
      .click();
    await page
      .getByRole("button", {
        name: message("en", "action_mark_acoustics_reviewed"),
      })
      .click();
    // The button's whole name: no count, and neither "checking" nor "could not
    // be checked".
    await expect(validationButton(page, "en")).toHaveAccessibleName(
      message("en", "label_validation"),
      { timeout: 30_000 },
    );

    // And the run was computing all along: it is not past its half now, so it
    // was not at the answer, and it goes on.
    await hold.held();
    const atHalf = await run();
    expect(atHalf.total).toBeGreaterThan(100_000);
    expect(atHalf.done).toBeLessThan(atHalf.total);
    hold.release();
    await expect
      .poll(async () => (await run()).done, { timeout: 30_000 })
      .toBeGreaterThan(atHalf.done);
  });
});

test.describe("A validation kernel that does not load", () => {
  test("browser mode says so, starts no run, and recovers on a retry", async ({
    page,
  }) => {
    await useLocale(page, "de");
    await breakWorker(page, "aconiq-validation");
    await preview(page, ROAD);

    const unchecked = page.getByTestId("model-unchecked-callout");
    await expect(unchecked).toContainText(
      message("de", "msg_model_unchecked"),
      { timeout: 30_000 },
    );
    await page.getByRole("button", { name: /^1 Objekt importieren/i }).click();
    await expect(unchecked).toBeVisible();

    await navLink(page, message("de", "nav_run")).click();
    await waitForPage(page);
    await page
      .getByRole("button", { name: message("de", "action_new_run") })
      .click();
    await expect(unchecked).toContainText(
      message("de", "msg_model_unchecked_browser"),
    );
    const start = page.getByRole("button", {
      name: message("de", "action_start_run"),
    });
    await expect(start).toBeDisabled();

    await page.evaluate("window.__brokenWorker = null");
    await unchecked
      .getByRole("button", { name: message("de", "action_retry") })
      .click();
    await expect(start).toBeEnabled({ timeout: 30_000 });
    await expect(unchecked).toBeHidden();
  });

  test("HTTP mode leaves the check to the server, and never says valid", async ({
    page,
  }) => {
    await useLocale(page, "de");
    await serveHTTPMode(page);
    // The whole kernel is missing, as in a deployment that forgot it.
    await page.route(/aconiq\.wasm/, (route) => route.abort());
    const { answers, project } = savedModel(ROAD);
    await answerAPI(page, answers, project);

    await page.goto(appPath("/"));
    await waitForPage(page);
    const unchecked = page.getByTestId("model-unchecked-callout");
    await expect(unchecked).toContainText(
      message("de", "msg_model_unchecked"),
      { timeout: 30_000 },
    );
    await expect(page.getByText(message("de", "msg_model_valid"))).toHaveCount(
      0,
    );

    await navLink(page, message("de", "nav_run")).click();
    await waitForPage(page);
    await page
      .getByRole("button", { name: message("de", "action_new_run") })
      .click();
    await expect(unchecked).toContainText(
      message("de", "msg_model_unchecked_server"),
    );
    await expect(
      page.getByRole("button", { name: message("de", "action_start_run") }),
    ).toBeEnabled({ timeout: 30_000 });
  });
});
