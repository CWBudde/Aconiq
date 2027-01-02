import { expect, test } from "@playwright/test";
import { appPath, message, navLink, useLocale, waitForPage } from "./app";
import { answerAPI, serveHTTPMode } from "./http-mode";

/**
 * What the map says when a drag could not be projected into a metric model.
 *
 * Which drags it names is `src/map/use-geometry-edit.test.tsx`'s to show. Here it
 * is that the words can be read: a drag fails while the editor is open, which
 * lay over the place of the notice, and a drawn shape can have failed before it.
 * So can those in the header of another page, which has little room for them.
 */

const CRS = "EPSG:25832";
const ID = "osm-way-123";
/** Any place will do: the projection below is made up around it. */
const [LON, LAT, E, N] = [9.7, 52.3, 547000, 5795000];
const RING = [
  [E, N],
  [E + 40, N],
  [E + 40, N + 40],
  [E, N + 40],
  [E, N],
];

interface TransformBody {
  source_crs: string;
  target_crs: string;
  coordinates: number[];
}

test("the notices of a failed drag and a failed shape lie clear of the editor, of each other and of the header's buttons", async ({
  page,
}) => {
  const served = await serveHTTPMode(page);
  const model = {
    type: "FeatureCollection",
    features: [
      {
        type: "Feature",
        id: ID,
        properties: { kind: "building", height_m: 9 },
        geometry: { type: "Polygon", coordinates: [RING] },
      },
    ],
  };
  await answerAPI(
    page,
    { "GET /model": { json: { model, hash: "h", crs: CRS } } },
    { crs: CRS, model: { hash: "h", feature_count: 1 } },
  );
  // Shows the model, and refuses every way back into it.
  await page.route(/\/api\/v1\/transform$/, async (route) => {
    const body = route.request().postDataJSON() as TransformBody;
    if (body.target_crs === CRS) {
      await route.abort();
      return;
    }
    const coordinates = body.coordinates.map((value, i) =>
      i % 2 === 0 ? LON + (value - E) / 68000 : LAT + (value - N) / 111000,
    );
    await route.fulfill({ json: { ...body, applied: true, coordinates } });
  });
  await useLocale(page, "en");
  await page.goto(appPath("/model"));
  await waitForPage(page);
  expect(served()).toBe(true);

  const button = (key: string) =>
    page.getByRole("button", { name: message("en", key) });
  const notice = (key: string) =>
    page.getByRole("status", { name: message("en", key) });
  const canvas = page.locator("canvas.maplibregl-canvas");
  const list = page.getByRole("button", {
    name: new RegExp(`^${message("en", "label_feature_list")}`),
  });
  await expect(list).toContainText("1");

  const drawn = notice("label_draw_projection");
  await button("tool_draw_point").click();
  await expect(async () => {
    await canvas.click({ timeout: 1000 });
    await expect(drawn).toBeVisible({ timeout: 500 });
  }).toPass({ timeout: 30_000 });

  await button("tool_select_edit").click();
  await list.click();
  await page.getByRole("button", { name: ID }).click();
  await list.click();
  const editor = page.getByRole("dialog");
  await expect(editor).toBeVisible();

  const box = await canvas.boundingBox();
  if (box === null) throw new Error("the map has no canvas");
  const [x, y] = [box.x + box.width / 2 + 10, box.y + box.height / 2 + 10];
  const failed = notice("label_reshape_failures");
  await expect(async () => {
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x + 40, y + 30, { steps: 8 });
    await page.mouse.up();
    await expect(failed).toBeVisible({ timeout: 500 });
  }).toPass({ timeout: 30_000 });
  await expect(failed).toContainText(ID);

  const boxes = await Promise.all(
    [drawn, failed, editor].map((panel) => panel.boundingBox()),
  );
  const [first, second, third] = boxes;
  if (!first || !second || !third) throw new Error("a panel has no box");
  expect(second.y).toBeGreaterThanOrEqual(first.y + first.height);
  expect(third.y).toBeGreaterThanOrEqual(second.y + second.height);

  // In a small window they are within the map, and the editor keeps its part.
  await page.setViewportSize({ width: 320, height: 480 });
  await expect(async () => {
    const map = await canvas.boundingBox();
    const [narrow, low] = await Promise.all(
      [failed, editor].map((panel) => panel.boundingBox()),
    );
    if (!map || !narrow || !low) throw new Error("a panel has no box");
    expect(narrow.x + narrow.width).toBeLessThanOrEqual(map.x + map.width);
    expect(low.x + low.width).toBeLessThanOrEqual(map.x + map.width);
    expect(low.y + low.height).toBeLessThanOrEqual(map.y + map.height);
    expect(low.height).toBeGreaterThanOrEqual(150);
  }).toPass({ timeout: 5000 });

  // A click would fail on a button that lies under something.
  const close = { name: message("en", "action_close") };
  await drawn.getByRole("button", close).click({ timeout: 2000 });
  await expect(drawn).toBeHidden();

  // On another page the header says it: in its one row where that is wide, and
  // in a row of its own where it is narrow.
  await page.setViewportSize({ width: 1280, height: 720 });
  await navLink(page, message("en", "nav_run")).click();
  const header = page.locator("header");
  const toMap = header.getByRole("link", {
    name: message("en", "action_go_to_map"),
  });
  const lastButton = header.getByRole("button").last();
  await expect(
    header.getByText(message("en", "msg_reshape_lost")),
  ).toBeVisible();
  expect((await header.boundingBox())?.height).toBe(48);

  await page.setViewportSize({ width: 360, height: 720 });
  await expect(async () => {
    const [link, button] = await Promise.all(
      [toMap, lastButton].map((item) => item.boundingBox()),
    );
    if (!link || !button) throw new Error("the header lacks an item");
    expect(link.y).toBeGreaterThanOrEqual(button.y + button.height);
    expect(link.x + link.width).toBeLessThanOrEqual(360);
    expect(button.x + button.width).toBeLessThanOrEqual(360);
  }).toPass({ timeout: 5000 });

  await toMap.click({ timeout: 2000 });
  await expect(header).not.toContainText(message("en", "msg_reshape_lost"));
  await failed.getByRole("button", close).click({ timeout: 2000 });
  await expect(failed).toBeHidden();
});
