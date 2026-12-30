import { useEffect, useState } from "react";
import { checkModel, type CheckOutcome } from "@/model/model-check";
import type { ModelPayload } from "@/model/to-geojson";

/**
 * What is known about an import's findings: nothing to check, the question is
 * out, or what became of it.
 */
export type PreviewCheck =
  | { status: "none" }
  | { status: "checking" }
  | CheckOutcome;

/**
 * The findings of a model that is not in the workspace yet, in the CRS it
 * would be stored in. `null` for either asks nothing.
 *
 * An answer belongs to the question it was asked for: one about another file,
 * another CRS or an earlier attempt reads as still checking.
 */
export function usePreviewCheck(
  model: ModelPayload | null,
  crs: string | null,
  attempt: number,
): PreviewCheck {
  const [answer, setAnswer] = useState<{
    model: ModelPayload;
    crs: string;
    attempt: number;
    outcome: CheckOutcome;
  } | null>(null);

  useEffect(() => {
    if (model === null || crs === null) return;
    let current = true;
    void checkModel({ ...model, crs }).then((outcome) => {
      if (current) setAnswer({ model, crs, attempt, outcome });
    });
    return () => {
      current = false;
    };
  }, [model, crs, attempt]);

  if (model === null || crs === null) return { status: "none" };
  return answer !== null &&
    answer.model === model &&
    answer.crs === crs &&
    answer.attempt === attempt
    ? answer.outcome
    : { status: "checking" };
}
