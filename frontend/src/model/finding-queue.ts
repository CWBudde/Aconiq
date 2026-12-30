import { getAcousticsReviewed } from "./source-acoustics";
import { idsOf, type ModelPayload } from "./to-geojson";
import type { ValidationReport } from "./types";

/** The one finding a reader retires by accepting it rather than by editing. */
export const REVIEW_CODE = "source.rls19.review_required";

/**
 * Where the reader stands in the queue.
 *
 * It carries the index as well as the id because the queue changes underneath
 * it: the reader's whole purpose is to *fix* the finding they are standing on,
 * and a fixed finding leaves the queue. See {@link stepFinding}.
 */
export interface FindingCursor {
  featureId: string;
  index: number;
}

/**
 * The features a reader has to visit, in the order the report lists them.
 *
 * Distinct feature ids, not one entry per finding. A feature carrying three
 * findings is one stop on the walk — the docked editor shows all three at once
 * when the reader lands on it — and one entry per finding would make "next"
 * appear to do nothing twice in a row, which reads as a broken button.
 *
 * Findings with no `featureId` are dropped, which is the rule the validation
 * panel's "go to" already applies: a mismatched CRS names nothing to travel to.
 *
 * The same goes for one that names something the map cannot open: a calculation
 * area, which has no editor, or a feature deleted since the report.
 *
 * The model is the one as it is now, and the report may be about the one before
 * the last edit. A source signed off since has left the queue already:
 * the sign-off retires that finding by definition, and a reader accepting
 * sources one after another must not be sent back to the last one while the
 * next check runs.
 */
export function findingQueue(
  report: ValidationReport | null,
  model: Pick<ModelPayload, "features" | "receivers">,
): string[] {
  if (report === null) return [];

  const reviewed = new Set(
    model.features.filter(getAcousticsReviewed).map((feature) => feature.id),
  );
  const reachable = idsOf(model);
  const seen = new Set<string>();
  const queue: string[] = [];
  for (const issue of [...report.errors, ...report.warnings]) {
    if (!reachable.has(issue.featureId)) continue;
    if (issue.code === REVIEW_CODE && reviewed.has(issue.featureId)) continue;
    if (seen.has(issue.featureId)) continue;
    seen.add(issue.featureId);
    queue.push(issue.featureId);
  }
  return queue;
}

/** Where the cursor lands after a step, or `null` once the queue is empty. */
export function stepFinding(
  queue: string[],
  cursor: FindingCursor | null,
  direction: 1 | -1,
): FindingCursor | null {
  if (queue.length === 0) return null;

  const at = cursor ? queue.indexOf(cursor.featureId) : -1;

  let index: number;
  if (at >= 0) {
    // The ordinary case: the finding the reader is on is still open. Wrapping
    // is deliberate — at 608 findings someone reaches the end, and the
    // "12 / 608" readout is what makes the wrap legible rather than confusing.
    index = (at + direction + queue.length) % queue.length;
  } else if (cursor === null) {
    index = direction === 1 ? 0 : queue.length - 1;
  } else {
    // The finding was fixed and has left the queue, which is the *common* case
    // here: the reader corrected the acoustics and pressed "next". Everything
    // after it shifted down one, so the slot the cursor held now contains what
    // used to follow — stepping forward means staying at that index, and
    // stepping back means the one before it. Landing on the next unfixed
    // finding is the whole point; recomputing from the id would find nothing.
    index =
      direction === 1
        ? Math.min(cursor.index, queue.length - 1)
        : Math.max(cursor.index - 1, 0);
  }

  const featureId = queue[index];
  if (featureId === undefined) return null;
  return { featureId, index };
}

/**
 * Where the stepper says the reader is, reconciled against the current queue.
 *
 * The cursor is *stored* state — it is what the reader last navigated to — but
 * the queue moves underneath it, because fixing the finding you are standing on
 * is the entire point of the walk. Rendering `cursor.index` raw is how a reader
 * who corrects the last of 608 sources is shown `608 / 607`, and how fixing an
 * earlier one shifts every later position by one without saying so.
 *
 * It is a display reconciliation and not a write back into the cursor: moving
 * the stored index would change what {@link stepFinding} does next, and the
 * reader pressing "next" after a fix must still land on the finding that took
 * the fixed one's place rather than one past it.
 */
export function cursorPosition(
  queue: string[],
  cursor: FindingCursor | null,
): number | null {
  if (cursor === null || queue.length === 0) return null;

  const at = queue.indexOf(cursor.featureId);
  // Still open — but something before it may have been fixed since.
  if (at >= 0) return at + 1;

  // Fixed and gone: its old slot now holds whatever followed it, which is
  // exactly where `stepFinding` will go next.
  return Math.min(cursor.index, queue.length - 1) + 1;
}

/** The cursor that starts a walk at `featureId`, or `null` if it is not queued. */
export function cursorFor(
  queue: string[],
  featureId: string,
): FindingCursor | null {
  const index = queue.indexOf(featureId);
  if (index < 0) return null;
  return { featureId, index };
}
