import { useEffect, useMemo } from "react";
import {
  clearModelCheck,
  isSameModel,
  requestModelCheck,
  useSettledCheck,
  type CheckedModel,
  type SettledCheck,
} from "./model-check";
import { useModelStore } from "./model-store";
import type { ValidationReport } from "./types";

/**
 * - `empty`: nothing to check. Answered above the validator, whose
 *   `model.empty` error would greet a fresh install with "1 error".
 * - `checking`: the answer about this model is not in. `report` holds the
 *   findings from before the last change, or null when there are none yet.
 * - `valid`, `issues`: the answer about this very model.
 * - `unchecked`: there is no answer. Never a valid model.
 */
export type ModelValidationState =
  | "empty"
  | "checking"
  | "valid"
  | "issues"
  | "unchecked";

export interface ModelValidationSummary {
  state: ModelValidationState;
  /** Counted from `report`, so from before the last change while checking. */
  errorCount: number;
  warningCount: number;
  report: ValidationReport | null;
  /**
   * Why the model is unchecked, when the Go code said why: it cannot read the
   * model, in its own English. Null when the kernel gave no answer, which is
   * worth another try (`retryModelCheck`).
   */
  unreadable: string | null;
}

/**
 * The workspace's findings, for every component that shows or gates on them.
 *
 * It checks what a save sends: features, receivers and the calculation area,
 * in the store's CRS. The components that call it share one answer, and
 * `report` is the same object for all of them until the next one.
 */
export function useModelValidation(): ModelValidationSummary {
  const features = useModelStore((s) => s.features);
  const receivers = useModelStore((s) => s.receivers);
  const calcArea = useModelStore((s) => s.calcArea);
  const crs = useModelStore((s) => s.crs);
  const settled = useSettledCheck((s) => s.settled);

  const model = useMemo(
    () => ({ features, receivers, calcArea, crs }),
    [features, receivers, calcArea, crs],
  );

  useEffect(() => {
    if (isEmpty(model)) clearModelCheck();
    else requestModelCheck(model);
  }, [model]);

  return useMemo(() => summarise(model, settled), [model, settled]);
}

/** A model holding only a calculation area has nothing a run could compute. */
function isEmpty({ features, receivers }: CheckedModel): boolean {
  return features.length === 0 && receivers.length === 0;
}

function summarise(
  model: CheckedModel,
  settled: SettledCheck | null,
): ModelValidationSummary {
  if (isEmpty(model)) return summary("empty", null);
  if (settled === null) return summary("checking", null);

  const { outcome } = settled;
  const report = outcome.status === "checked" ? outcome.report : null;
  if (!isSameModel(settled.model, model)) return summary("checking", report);
  if (report === null) {
    return summary(
      "unchecked",
      null,
      outcome.status === "unreadable" ? outcome.reason : null,
    );
  }
  return summary(
    report.errors.length + report.warnings.length === 0 ? "valid" : "issues",
    report,
  );
}

function summary(
  state: ModelValidationState,
  report: ValidationReport | null,
  unreadable: string | null = null,
): ModelValidationSummary {
  return {
    state,
    errorCount: report?.errors.length ?? 0,
    warningCount: report?.warnings.length ?? 0,
    report,
    unreadable,
  };
}
