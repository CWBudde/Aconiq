import { XCircle } from "lucide-react";
import { Link } from "react-router";
import { SELECT_PARAM } from "@/map/map-params";
import { useModelStore } from "@/model/model-store";
import { calcAreaID } from "@/model/to-geojson";
import { useModelValidation } from "@/model/use-model-validation";
import { Callout } from "@/ui/callout";
import { Button } from "@/ui/components/button";
import { FindingBody } from "@/ui/finding-reason";
import { LoadingLine } from "@/ui/loading-line";
import { ModelUncheckedCallout } from "@/ui/model-check-status";
import { m } from "@/i18n/messages";

/**
 * The errors left in the workspace after an import, by the workspace's own
 * check: the import is in the store by now, so each one that names a feature
 * links to the editor that can fix it.
 *
 * Only what the import landed is listed, and what is wrong with the model as a
 * whole, such as coordinates its CRS cannot hold. An error of a feature that
 * was there before is not this step's to report. A calculation area has no link:
 * the map has no editor for one.
 */
export function DoneFindings({
  landedIds,
  areaLanded,
}: {
  landedIds: ReadonlySet<string>;
  /** Whether the workspace's calculation area is the imported one. */
  areaLanded: boolean;
}) {
  const { state, report, unreadable } = useModelValidation();
  const areaId = useModelStore(calcAreaID);

  if (state === "checking") {
    return <LoadingLine role="status" text={m.status_model_checking()} />;
  }
  if (state === "unchecked") {
    return <ModelUncheckedCallout unreadable={unreadable} />;
  }

  const errors = (report?.errors ?? []).filter(
    ({ featureId }) =>
      featureId === "" ||
      landedIds.has(featureId) ||
      (areaLanded && featureId === areaId),
  );
  if (errors.length === 0) return null;

  return (
    <Callout
      variant="destructive"
      icon={XCircle}
      className="text-left"
      title={m.status_validation_errors({ count: errors.length })}
    >
      <p>{m.msg_import_errors_remain()}</p>
      <ul className="mt-2 space-y-1">
        {errors.map((issue, i) => (
          <li key={i}>
            <FindingBody finding={issue} />
            {!landedIds.has(issue.featureId) ? null : (
              <Button asChild variant="link" size="sm" className="h-auto p-0">
                <Link
                  to={`/model?${SELECT_PARAM}=${encodeURIComponent(issue.featureId)}`}
                >
                  {m.action_show_feature_on_map({ id: issue.featureId })}
                </Link>
              </Button>
            )}
          </li>
        ))}
      </ul>
    </Callout>
  );
}
