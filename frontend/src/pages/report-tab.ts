import { m } from "@/i18n/messages";

/**
 * The one sandbox report HTML is ever shown in, in the page and in a tab of its
 * own. Without `allow-same-origin` the report has an opaque origin, so a script
 * in it reaches neither this app's storage nor its API token. A blob URL needs
 * that more than the API's address did: it carries this app's origin wherever
 * the API is served from.
 */
export const REPORT_SANDBOX = "allow-scripts";

/**
 * Open a report in a tab of its own.
 *
 * The API's address cannot be opened directly — a navigation carries no
 * `Authorization` header — so the report is fetched and shown from a blob URL.
 * Navigating the tab to that blob would run the report as this app. The tab is
 * therefore an empty page the app fills itself, with the report in a sandboxed
 * frame inside it.
 *
 * The tab is opened before the first `await`, while the click still counts as
 * the user's; opened after the fetch, the popup blocker would stop it.
 */
export async function openReportTab(
  title: string,
  fetchReport: () => Promise<Blob>,
): Promise<void> {
  // Not `noopener`: that returns null, and the tab has to be filled from here.
  const tab = window.open("", "_blank");
  if (tab === null) throw new Error(m.msg_report_tab_blocked());
  tab.opener = null;

  const page = tab.document;
  page.title = title;
  page.body.textContent = m.status_loading_report();

  let report: Blob;
  try {
    report = await fetchReport();
  } catch (error) {
    tab.close();
    throw error;
  }
  if (tab.closed) return;

  const url = URL.createObjectURL(report);
  const frame = page.createElement("iframe");
  frame.setAttribute("sandbox", REPORT_SANDBOX);
  frame.title = title;
  frame.style.cssText =
    "position:fixed;inset:0;width:100%;height:100%;border:0";
  // Revoked once the frame holds the report, not when the page unmounts: the
  // tab outlives the page that opened it.
  frame.addEventListener(
    "load",
    () => {
      URL.revokeObjectURL(url);
    },
    { once: true },
  );
  frame.src = url;
  page.body.replaceChildren(frame);
}
