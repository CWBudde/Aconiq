import { calcAreaID, type ModelPayload } from "@/model/to-geojson";
import type { ValidationIssue, ValidationReport } from "@/model/types";

/** What an import brings into the workspace, to tell its findings from others. */
export interface Landed {
  /** The features and receivers that land; a skipped one does not. */
  ids: ReadonlySet<string>;
  /** Whether the calculation area is the imported one. */
  area: boolean;
  /**
   * The findings about the model as a whole that the workspace had before, by
   * code: they are not the import's, though its coordinates may have moved the
   * bounds one names.
   */
  priorCodes: ReadonlySet<string>;
}

/** The codes of a report's findings that name no feature. */
export function modelWideCodes(
  report: ValidationReport | null,
): ReadonlySet<string> {
  return new Set(
    [...(report?.errors ?? []), ...(report?.warnings ?? [])]
      .filter(({ featureId }) => featureId === "")
      .map(({ code }) => code),
  );
}

/**
 * The findings of `model` that are the import's: those about what landed, and
 * those about the whole model that it caused.
 */
export function landedFindings(
  report: ValidationReport,
  model: ModelPayload,
  { ids, area, priorCodes }: Landed,
): ValidationReport {
  const areaId = area ? calcAreaID(model) : null;
  const keep = ({ featureId, code }: ValidationIssue) =>
    featureId === ""
      ? !priorCodes.has(code)
      : ids.has(featureId) || featureId === areaId;
  return {
    ...report,
    errors: report.errors.filter(keep),
    warnings: report.warnings.filter(keep),
  };
}
