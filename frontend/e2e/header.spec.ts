import { expect, test } from "@playwright/test";
import { appPath, LOCALES, message, useLocale, waitForPage } from "./app";
import { answerAPI, serveHTTPMode } from "./http-mode";

/**
 * The header makes more rows where its content is wider than the window, and
 * stays one row where it is not. jsdom has no layout, so only a browser can say.
 */

const MODEL = {
  type: "FeatureCollection",
  features: [
    {
      type: "Feature",
      properties: { kind: "building", height_m: 9 },
      geometry: {
        type: "Polygon",
        coordinates: [
          [
            [9.7, 52.3],
            [9.701, 52.3],
            [9.701, 52.301],
            [9.7, 52.3],
          ],
        ],
      },
    },
  ],
};

for (const locale of LOCALES) {
  test(`the header fits into a narrow window with unsaved changes and after a failed save (${locale})`, async ({
    page,
  }) => {
    const text = (key: string) => message(locale, key);
    await useLocale(page, locale);
    const served = await serveHTTPMode(page);
    // A refusal that names a finding adds a button for the details.
    await answerAPI(page, {
      "POST /model": {
        status: 400,
        json: {
          error: {
            code: "model_invalid",
            message: "refused",
            details: {
              errors: [
                { level: "error", code: "feature.id.missing", message: "x" },
              ],
            },
          },
        },
      },
    });
    await page.goto(appPath("/import"));
    await waitForPage(page);
    expect(served()).toBe(true);
    await page.setInputFiles('input[type="file"]', {
      name: "scene.geojson",
      mimeType: "application/geo+json",
      buffer: Buffer.from(JSON.stringify(MODEL)),
    });
    await page
      .getByRole("button", {
        name: locale === "de" ? /^1 .*importieren/i : /^Import 1 /i,
      })
      .click();

    const header = page.locator("header");
    const save = header.getByRole("button", {
      name: text("action_save_to_project"),
    });
    const expectFit = async () => {
      await page.setViewportSize({ width: 360, height: 720 });
      await expect(async () => {
        expect(
          await page.evaluate("document.documentElement.scrollWidth"),
        ).toBe(360);
        const buttons = await header.getByRole("button").all();
        const [frame, ...boxes] = await Promise.all(
          [header, ...buttons].map((item) => item.boundingBox()),
        );
        expect(boxes.length).toBeGreaterThanOrEqual(4);
        for (const box of boxes) {
          if (!frame || !box) throw new Error("the header lacks an item");
          expect(box.x).toBeGreaterThanOrEqual(0);
          expect(box.x + box.width).toBeLessThanOrEqual(360);
          // Nor over the page below.
          expect(box.y).toBeGreaterThanOrEqual(frame.y);
          expect(box.y + box.height).toBeLessThanOrEqual(
            frame.y + frame.height,
          );
        }
      }).toPass({ timeout: 5000 });
      // A click would fail on a button that lies under something.
      await save.click({ trial: true, timeout: 2000 });
      await page.setViewportSize({ width: 1280, height: 720 });
      await expect
        .poll(async () => (await header.boundingBox())?.height)
        .toBe(48);
    };

    await expect(save).toBeVisible();
    await expectFit();
    await save.click();
    await expect(header.getByText(text("msg_save_failed"))).toBeVisible();
    await expect(
      header.getByRole("button", { name: text("action_show_details") }),
    ).toBeVisible();
    await expectFit();
  });
}
