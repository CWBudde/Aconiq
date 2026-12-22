import { test, expect } from "@playwright/test";
import type { Page } from "@playwright/test";
import { appPath, waitForPage } from "./app";

/**
 * A report opened in a tab of its own is a page of this app's origin, and a
 * policy in front of it is all that keeps a script in it from the app's storage
 * and API token (`src/pages/report-tab.ts`). jsdom enforces no such policy, so
 * only a browser can say whether it holds.
 *
 * The module is loaded from the dev server and called directly: the report the
 * app itself writes holds no script to try.
 */

/** Each way in leaves its own mark in the storage the app shares. */
function mark(name: string): string {
  return `localStorage.setItem('ran-${name}','1')`;
}

const HOSTILE_REPORT = `<script>${mark("before-doctype")}</script>
<!doctype html>
<html onclick="${mark("html-handler")}">
<script>${mark("before-head")}</script>
<head>
  <meta charset="utf-8">
  <title>Lärmbericht</title>
  <meta http-equiv="Content-Security-Policy" content="default-src * data: 'unsafe-inline'">
  <meta http-equiv="refresh" content="0;url=javascript:${mark("refresh")}">
  <style>h1 { color: rgb(1, 2, 3); }</style>
  <script>${mark("head")}</script>
  <script src="data:text/javascript,${mark("data-script")}"></script>
</head>
<body onload="${mark("body-onload")}">
  <h1>Lärmbericht</h1>
  <img src="missing.png" onerror="${mark("img-onerror")}">
  <svg onload="${mark("svg-onload")}"><script>${mark("svg-script")}</script></svg>
  <iframe srcdoc="<script>${mark("srcdoc")}</script>"></iframe>
  <iframe src="javascript:${mark("frame-url")}"></iframe>
  <a id="link" href="javascript:${mark("link")}">link</a>
  <p>last line</p>
</body>
</html>`;

async function openReport(page: Page, html: string): Promise<Page> {
  await page.goto(appPath("/export"));
  await waitForPage(page);
  const popup = page.waitForEvent("popup");
  await page.evaluate(`(async () => {
    const { openReportTab } = await import("/Aconiq/src/pages/report-tab.ts");
    const html = ${JSON.stringify(html).replaceAll("</", "<\\/")};
    await openReportTab("Report", () => Promise.resolve(new Blob([html])));
  })()`);
  const tab = await popup;
  await tab.waitForURL(/^blob:/);
  await expect(tab.getByText("last line")).toBeVisible();
  return tab;
}

function marks(page: Page): Promise<unknown> {
  return page.evaluate(
    "Object.keys(localStorage).filter((key) => key.startsWith('ran-')).sort()",
  );
}

test("no script in a report opened in its own tab runs", async ({ page }) => {
  // The control: without the policy the same markup does reach the storage, so
  // an empty list below means blocked rather than never tried.
  await page.goto(appPath("/export"));
  await waitForPage(page);
  const popup = page.waitForEvent("popup");
  await page.evaluate(`(() => {
    const html = ${JSON.stringify(HOSTILE_REPORT).replaceAll("</", "<\\/")};
    window.open(URL.createObjectURL(new Blob([html], { type: "text/html" })));
  })()`);
  const unguarded = await popup;
  await unguarded.locator("#link").click();
  await expect
    .poll(() => marks(page))
    .toEqual([
      "ran-before-doctype",
      "ran-before-head",
      "ran-body-onload",
      "ran-data-script",
      "ran-frame-url",
      "ran-head",
      "ran-html-handler",
      "ran-img-onerror",
      "ran-link",
      "ran-srcdoc",
      "ran-svg-onload",
      "ran-svg-script",
    ]);
  await unguarded.close();
  await page.evaluate("localStorage.clear()");

  const tab = await openReport(page, HOSTILE_REPORT);
  await tab.locator("#link").click();
  await tab.waitForTimeout(500);

  expect(await marks(page)).toEqual([]);
  // The report itself is shown as it was written, styles included.
  await expect(tab).toHaveTitle("Lärmbericht");
  await expect(tab.locator("h1")).toHaveText("Lärmbericht");
  await expect(tab.locator("h1")).toHaveCSS("color", "rgb(1, 2, 3)");
});

test("a report tab reloads and prints in full", async ({ page }) => {
  const rows = Array.from(
    { length: 400 },
    (_, index) => `<p>Receiver ${String(index)}</p>`,
  ).join("");
  const tab = await openReport(page, `<h1>Long</h1>${rows}<p>last line</p>`);

  await tab.reload();
  await expect(tab.getByText("last line")).toBeVisible();

  const pdf = (await tab.pdf()).toString("latin1");
  expect(pdf.match(/\/Type\s*\/Page\b/g)?.length ?? 0).toBeGreaterThan(5);
});
