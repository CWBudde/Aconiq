import { m } from "@/i18n/messages";

/**
 * What a report shown as a page of its own is parsed behind.
 *
 * A blob URL carries this app's origin, so a script in the report would reach
 * the app's storage and its API token. A frame with a sandbox would stop that,
 * but a frame prints as one clipped page, and a `sandbox` directive is ignored
 * in a `<meta>`. So the report is the page, and no script runs in it at all:
 * `default-src 'none'` covers script elements, event handler attributes,
 * `javascript:` URLs, frames, plugins and everything the page would load. It
 * does not stop the tab from being navigated away, by a link or a meta refresh.
 * The report template needs its inline styles and nothing else.
 *
 * A `<meta>` policy holds only for what is parsed after it. That is why this
 * is put in front of the report's first byte rather than into its `<head>`: a
 * handler on the report's own `<html>` tag would come before the latter.
 */
const REPORT_PROLOGUE =
  '<!doctype html><html><head><meta http-equiv="Content-Security-Policy" ' +
  "content=\"default-src 'none'; style-src 'unsafe-inline'; " +
  "base-uri 'none'; form-action 'none'\">";

/**
 * The open report tabs and the object URL each one shows. A URL is kept while
 * its tab is open, so that the tab can be reloaded; those of closed tabs are
 * revoked when the next report is opened.
 */
const openTabs = new Map<Window, string>();

function revokeClosedTabs() {
  for (const [tab, url] of openTabs) {
    if (!tab.closed) continue;
    URL.revokeObjectURL(url);
    openTabs.delete(tab);
  }
}

/**
 * Open a report in a tab of its own.
 *
 * The API's address cannot be opened directly — a navigation carries no
 * `Authorization` header — so the report is fetched and shown from a blob URL.
 *
 * The tab is opened before the first `await`, while the click still counts as
 * the user's; opened after the fetch, the popup blocker would stop it.
 */
export async function openReportTab(
  title: string,
  fetchReport: () => Promise<Blob>,
): Promise<void> {
  revokeClosedTabs();

  // Not `noopener`: that returns null, and the tab has to be navigated later.
  const tab = window.open("", "_blank");
  if (tab === null) throw new Error(m.msg_report_tab_blocked());
  tab.opener = null;
  tab.document.title = title;
  tab.document.body.textContent = m.status_loading_report();

  let report: Blob;
  try {
    report = await fetchReport();
  } catch (error) {
    tab.close();
    throw error;
  }
  if (tab.closed) return;

  // The type is stated here rather than taken from the response: the policy
  // is markup, and holds only if the page is read as HTML.
  const url = URL.createObjectURL(
    new Blob([REPORT_PROLOGUE, report], { type: "text/html;charset=utf-8" }),
  );
  openTabs.set(tab, url);
  tab.location.replace(url);
}
