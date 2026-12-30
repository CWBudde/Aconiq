// Asks the Go validator about a model, and keeps the workspace's answer.
//
// No rule lives in the frontend. `modelgeojson.Validate` and the RLS-19 checks
// of `modelcheck` run in the WASM kernel, so an answer arrives a moment after
// the question, and this module keeps which model an answer is about.
//
// Measured through the real kernel, JSON on both ends included (M5 Pro, best of
// several runs): 1 ms for 30 objects, 0.13 s for the 3 000 of an OpenStreetMap
// extract of a quarter, 0.25 s for a 7 600-object district, and four times that
// on a machine with every core taken. That is too long to ask on every pointer
// move of a drag, hence MODEL_CHECK_DEBOUNCE_MS.

import { create } from "zustand";
import { validateWithKernel } from "@/wasm/validation-kernel";
import type { KernelValidationReport } from "@/wasm/types";
import { modelToGeoJSON, type ModelPayload } from "./to-geojson";
import type { ValidationIssue, ValidationReport } from "./types";

/** How long the workspace has to sit still before a change to it is checked. */
export const MODEL_CHECK_DEBOUNCE_MS = 250;

/** A model as it is checked: what a save sends, and the CRS it is in. */
export interface CheckedModel extends ModelPayload {
  crs: string;
}

/**
 * What became of one check.
 *
 * `unreadable` and `failed` are apart because only the second is worth asking
 * again: an unreadable model is one the Go code answered about, in the English
 * words a save would refuse it with. Neither says anything about the findings,
 * so neither may read as a valid model.
 */
export type CheckOutcome =
  | { status: "checked"; report: ValidationReport }
  | { status: "unreadable"; reason: string }
  | { status: "failed" };

function readReport(report: KernelValidationReport): ValidationReport {
  const issues = (list: KernelValidationReport["errors"]): ValidationIssue[] =>
    list.map(({ level, code, feature_id, params, message }) => ({
      level,
      code,
      featureId: feature_id ?? "",
      ...(params === undefined ? {} : { params }),
      message,
    }));
  return {
    valid: report.valid,
    errors: issues(report.errors),
    warnings: issues(report.warnings),
    checkedAt: report.checked_at,
  };
}

/** Checks one model. It never rejects: a kernel without an answer is `failed`. */
export async function checkModel(model: CheckedModel): Promise<CheckOutcome> {
  try {
    const answer = await validateWithKernel(modelToGeoJSON(model), model.crs);
    return answer.report === undefined
      ? { status: "unreadable", reason: answer.unreadable }
      : { status: "checked", report: readReport(answer.report) };
  } catch (cause) {
    console.error("[aconiq] the model could not be checked:", cause);
    return { status: "failed" };
  }
}

/**
 * Whether two are the same model. By reference, which is exact: every setter
 * of `model-store.ts` replaces the array it changes and mutates none.
 */
export function isSameModel(a: CheckedModel, b: CheckedModel): boolean {
  return (
    a.features === b.features &&
    a.receivers === b.receivers &&
    a.calcArea === b.calcArea &&
    a.crs === b.crs
  );
}

/** The newest answer about the workspace, and the model it is about. */
export interface SettledCheck {
  model: CheckedModel;
  outcome: CheckOutcome;
}

export const useSettledCheck = create<{ settled: SettledCheck | null }>(() => ({
  settled: null,
}));

/** The newest model anybody asked about, or null when there is none. */
let wanted: CheckedModel | null = null;
/** The model in the kernel. One at a time; `wanted` is what follows it. */
let running: CheckedModel | null = null;
let timer: ReturnType<typeof setTimeout> | null = null;
/** Moves when the workspace is emptied: an answer from before is about nothing. */
let epoch = 0;

function stopTimer(): void {
  if (timer !== null) clearTimeout(timer);
  timer = null;
}

/** Checks the wanted model now, or as soon as the check in flight is answered. */
function checkWanted(): void {
  stopTimer();
  if (wanted === null || running !== null) return;

  const { settled } = useSettledCheck.getState();
  if (settled !== null && isSameModel(settled.model, wanted)) return;

  const model = wanted;
  const startedIn = epoch;
  running = model;
  void checkModel(model).then((outcome) => {
    running = null;
    if (epoch === startedIn) {
      const { settled: known } = useSettledCheck.getState();
      const isWanted = (m: CheckedModel) =>
        wanted !== null && isSameModel(m, wanted);
      // Only one check runs at a time, so an answer is never older than the
      // one it replaces. One about a model that has since changed still brings
      // newer findings to show meanwhile, unless it brings none, or an undo
      // brought back the model whose answer is known.
      if (
        isWanted(model) ||
        (outcome.status === "checked" &&
          (known === null || !isWanted(known.model)))
      ) {
        useSettledCheck.setState({ settled: { model, outcome } });
      }
    }
    // While the timer runs the model is still being changed, and the timer
    // starts the next check.
    if (timer === null) checkWanted();
  });
}

/**
 * Asks for the findings of the workspace. Calls about the same model are one
 * request, so every component that shows findings may make it.
 *
 * The first check starts at once, since there is nothing to show until it is
 * answered; later ones wait for the model to sit still.
 */
export function requestModelCheck(model: CheckedModel): void {
  if (wanted !== null && isSameModel(wanted, model)) return;

  const first = wanted === null;
  wanted = model;
  stopTimer();
  if (first) checkWanted();
  else timer = setTimeout(checkWanted, MODEL_CHECK_DEBOUNCE_MS);
}

/** Forgets the workspace's findings: it is empty, and nothing is checked. */
export function clearModelCheck(): void {
  if (wanted === null && useSettledCheck.getState().settled === null) return;
  stopTimer();
  wanted = null;
  epoch += 1;
  useSettledCheck.setState({ settled: null });
}

/** Checks the workspace again after a check that failed. */
export function retryModelCheck(): void {
  useSettledCheck.setState({ settled: null });
  checkWanted();
}
