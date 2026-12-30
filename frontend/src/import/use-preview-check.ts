import { useEffect, useState } from "react";
import {
  checkModel,
  type CheckedModel,
  type CheckOutcome,
} from "@/model/model-check";

/**
 * What is known about an import's findings: nothing to check, the question is
 * out, or what became of it.
 */
export type PreviewCheck =
  | { status: "none" }
  | { status: "checking" }
  | CheckOutcome;

/**
 * The findings of a model that is not in the workspace yet. `null` asks
 * nothing, and neither does a model with nothing a run could compute.
 *
 * An answer belongs to the question it was asked for: one about another model
 * object or an earlier attempt reads as still checking.
 */
export function usePreviewCheck(
  model: CheckedModel | null,
  attempt: number,
): PreviewCheck {
  const [answer, setAnswer] = useState<{
    model: CheckedModel;
    attempt: number;
    outcome: CheckOutcome;
  } | null>(null);
  const asked =
    model !== null && model.features.length + model.receivers.length > 0
      ? model
      : null;

  useEffect(() => {
    if (asked === null) return;
    let current = true;
    void checkModel(asked).then((outcome) => {
      if (current) setAnswer({ model: asked, attempt, outcome });
    });
    return () => {
      current = false;
    };
  }, [asked, attempt]);

  if (asked === null) return { status: "none" };
  return answer?.model === asked && answer.attempt === attempt
    ? answer.outcome
    : { status: "checking" };
}
